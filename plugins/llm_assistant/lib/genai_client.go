package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"google.golang.org/genai"
	"google.golang.org/genai/interactions"
	"google.golang.org/genai/interactions/models/components"
	imodels "google.golang.org/genai/interactions/models/interactions"
	"google.golang.org/genai/interactions/models/operations"
)

// StreamEvent represents one normalized event from an Interactions API stream.
type StreamEvent struct {
	InteractionID string
	TextDelta     string
	ThoughtDelta  string
	FunctionCall  *FunctionCallData
	Usage         *UsageStats
	Completed     bool
	Err           error
}

// FunctionCallData is a function tool invocation emitted by the model.
type FunctionCallData struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// UsageStats captures token counts reported by the Interactions API.
type UsageStats struct {
	InputTokens  int32
	OutputTokens int32
	TotalTokens  int32
}

// CreateInteractionInput configures a model interaction request.
type CreateInteractionInput struct {
	Model                 string
	SystemInstruction     string
	PreviousInteractionID string
	Input                 imodels.InteractionsInput
	Tools                 []imodels.Tool
	MaxOutputTokens       int32
}

// UploadedFile represents a file uploaded to the Gemini Files API.
type UploadedFile struct {
	URI      string
	Name     string
	MimeType string
}

// InteractionsClient abstracts the Gemini Interactions, Files, and Models APIs for testability.
type InteractionsClient interface {
	StreamModelInteraction(ctx context.Context, in CreateInteractionInput) (<-chan StreamEvent, error)
	CreateModelInteractionText(ctx context.Context, model, systemInstruction, prompt string, maxOutputTokens int32) (string, *UsageStats, error)
	UploadFile(ctx context.Context, data []byte, mimeType, displayName string) (UploadedFile, error)
	GetInputTokenLimit(ctx context.Context, model string) (uint32, error)
}

type realInteractionsClient struct {
	sdk    *interactions.GenAI
	legacy *genai.Client // used only for Files.Upload and Models.Get
}

// NewInteractionsClient constructs a Gemini InteractionsClient using apiKey.
func NewInteractionsClient(ctx context.Context, apiKey string) (InteractionsClient, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, errors.New("Gemini API key is not configured (set in Assistant Preferences or GEMINI_API_KEY)")
	}
	sdk := interactions.New(
		interactions.WithAPIVersion("v1beta"),
		interactions.WithSecurity(components.Security{
			APIKey: interactions.String(apiKey),
		}),
	)
	legacy, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, fmt.Errorf("init genai client: %w", err)
	}
	return &realInteractionsClient{sdk: sdk, legacy: legacy}, nil
}

func (c *realInteractionsClient) StreamModelInteraction(ctx context.Context, in CreateInteractionInput) (<-chan StreamEvent, error) {
	reqBody := imodels.CreateModelInteraction{
		Model:  imodels.Model(in.Model),
		Input:  &in.Input,
		Stream: interactions.Bool(true),
		Store:  interactions.Bool(true),
	}
	if in.SystemInstruction != "" {
		reqBody.SystemInstruction = interactions.String(in.SystemInstruction)
	}
	if in.PreviousInteractionID != "" {
		reqBody.PreviousInteractionID = interactions.String(in.PreviousInteractionID)
	}
	if len(in.Tools) > 0 {
		reqBody.Tools = in.Tools
	}
	genCfg := &imodels.GenerationConfig{
		ThinkingSummaries: imodels.ThinkingSummariesAuto.ToPointer(),
	}
	if in.MaxOutputTokens > 0 {
		maxTok := int(in.MaxOutputTokens)
		genCfg.MaxOutputTokens = &maxTok
	}
	reqBody.GenerationConfig = genCfg

	req := operations.CreateInteractionRequest{
		Body: operations.NewCreateInteractionRequestBody(reqBody),
	}
	resp, err := c.sdk.Interactions.Create(ctx, req)
	if err != nil {
		return nil, err
	}
	evStream := resp.GetInteractionSSEStreamEvent()
	if evStream == nil {
		// Fallback if non-streaming response returned unexpectedly
		out := make(chan StreamEvent, 2)
		if ix := resp.GetInteraction(); ix != nil {
			out <- interactionToCompletedEvent(ix)
		}
		close(out)
		return out, nil
	}

	out := make(chan StreamEvent, 32)
	go func() {
		defer close(out)
		defer evStream.Close()

		// Track in-progress function call steps by index so arguments deltas can accumulate.
		type pendingCall struct {
			id   string
			name string
			args strings.Builder
		}
		pendingCalls := map[int]*pendingCall{}

		for evStream.Next() {
			ev := evStream.Value()
			if errEv := ev.GetDataError(); errEv != nil {
				msg := "interaction error"
				if errEv.Error != nil && errEv.Error.Message != nil {
					msg = *errEv.Error.Message
				}
				out <- StreamEvent{Err: errors.New(msg)}
				return
			}
			if created := ev.GetDataInteractionCreated(); created != nil {
				if created.Interaction.ID != "" {
					out <- StreamEvent{InteractionID: created.Interaction.ID}
				}
				continue
			}
			if start := ev.GetDataStepStart(); start != nil {
				if fc := start.Step.FunctionCallStep; fc != nil {
					pendingCalls[start.Index] = &pendingCall{
						id:   fc.ID,
						name: fc.Name,
					}
					if len(fc.Arguments) > 0 {
						out <- StreamEvent{
							FunctionCall: &FunctionCallData{
								ID:        fc.ID,
								Name:      fc.Name,
								Arguments: fc.Arguments,
							},
						}
						delete(pendingCalls, start.Index)
					}
				}
				continue
			}
			if delta := ev.GetDataStepDelta(); delta != nil {
				d := delta.GetDelta()
				if d.TextDelta != nil && d.TextDelta.Text != "" {
					out <- StreamEvent{TextDelta: d.TextDelta.Text}
				}
				if d.ThoughtSummaryDelta != nil && d.ThoughtSummaryDelta.Content != nil {
					if d.ThoughtSummaryDelta.Content.TextContent != nil {
						out <- StreamEvent{ThoughtDelta: d.ThoughtSummaryDelta.Content.TextContent.Text}
					}
				}
				if d.ArgumentsDelta != nil && d.ArgumentsDelta.Arguments != nil {
					if pc, ok := pendingCalls[delta.Index]; ok {
						pc.args.WriteString(*d.ArgumentsDelta.Arguments)
					}
				}
				continue
			}
			if stop := ev.GetDataStepStop(); stop != nil {
				if pc, ok := pendingCalls[stop.Index]; ok {
					args := map[string]any{}
					if pc.args.Len() > 0 {
						_ = json.Unmarshal([]byte(pc.args.String()), &args)
					}
					out <- StreamEvent{
						FunctionCall: &FunctionCallData{
							ID:        pc.id,
							Name:      pc.name,
							Arguments: args,
						},
					}
					delete(pendingCalls, stop.Index)
				}
				continue
			}
			if completed := ev.GetDataInteractionCompleted(); completed != nil {
				ix := completed.Interaction
				sev := StreamEvent{
					InteractionID: ix.ID,
					Completed:     true,
				}
				if ix.Usage != nil {
					sev.Usage = usageFromModel(ix.Usage)
				}
				// Also extract any function_call steps from completed interaction if not already emitted.
				for _, st := range ix.Steps {
					if st.FunctionCallStep != nil {
						// Emit only if not already sent via step start/stop
						// (callers deduplicate by FunctionCallData.ID).
						sevCopy := StreamEvent{
							FunctionCall: &FunctionCallData{
								ID:        st.FunctionCallStep.ID,
								Name:      st.FunctionCallStep.Name,
								Arguments: st.FunctionCallStep.Arguments,
							},
						}
						out <- sevCopy
					}
				}
				out <- sev
			}
		}
		if err := evStream.Err(); err != nil && !errors.Is(err, io.EOF) {
			out <- StreamEvent{Err: err}
		}
	}()
	return out, nil
}

func interactionToCompletedEvent(ix *imodels.Interaction) StreamEvent {
	ev := StreamEvent{Completed: true}
	if ix.ID != nil {
		ev.InteractionID = *ix.ID
	}
	if ix.OutputText != nil {
		ev.TextDelta = *ix.OutputText
	}
	if ix.Usage != nil {
		ev.Usage = usageFromModel(ix.Usage)
	}
	return ev
}

func usageFromModel(u *imodels.Usage) *UsageStats {
	if u == nil {
		return nil
	}
	var st UsageStats
	if u.TotalInputTokens != nil {
		st.InputTokens = int32(*u.TotalInputTokens)
	}
	if u.TotalOutputTokens != nil {
		st.OutputTokens = int32(*u.TotalOutputTokens)
	}
	if u.TotalTokens != nil {
		st.TotalTokens = int32(*u.TotalTokens)
	}
	return &st
}

func (c *realInteractionsClient) CreateModelInteractionText(ctx context.Context, model, systemInstruction, prompt string, maxOutputTokens int32) (string, *UsageStats, error) {
	input := imodels.NewInteractionsInput(prompt)
	reqBody := imodels.CreateModelInteraction{
		Model:  imodels.Model(model),
		Input:  &input,
		Stream: interactions.Bool(false),
		Store:  interactions.Bool(false),
	}
	if systemInstruction != "" {
		reqBody.SystemInstruction = interactions.String(systemInstruction)
	}
	if maxOutputTokens > 0 {
		maxTok := int(maxOutputTokens)
		reqBody.GenerationConfig = &imodels.GenerationConfig{
			MaxOutputTokens: &maxTok,
		}
	}
	resp, err := c.sdk.Interactions.Create(ctx, operations.CreateInteractionRequest{
		Body: operations.NewCreateInteractionRequestBody(reqBody),
	})
	if err != nil {
		return "", nil, err
	}
	ix := resp.GetInteraction()
	if ix == nil {
		return "", nil, errors.New("empty interaction response")
	}
	var text string
	if ix.OutputText != nil {
		text = *ix.OutputText
	} else {
		for _, st := range ix.Steps {
			if st.ModelOutputStep != nil {
				for _, ct := range st.ModelOutputStep.Content {
					if ct.TextContent != nil {
						text += ct.TextContent.Text
					}
				}
			}
		}
	}
	return text, usageFromModel(ix.Usage), nil
}

func (c *realInteractionsClient) UploadFile(ctx context.Context, data []byte, mimeType, displayName string) (UploadedFile, error) {
	f, err := c.legacy.Files.Upload(ctx, bytes.NewReader(data), &genai.UploadFileConfig{
		MIMEType:    mimeType,
		DisplayName: displayName,
	})
	if err != nil {
		return UploadedFile{}, err
	}
	return UploadedFile{
		URI:      f.URI,
		Name:     f.Name,
		MimeType: f.MIMEType,
	}, nil
}

func (c *realInteractionsClient) GetInputTokenLimit(ctx context.Context, model string) (uint32, error) {
	m, err := c.legacy.Models.Get(ctx, model, nil)
	if err != nil {
		return DefaultInputTokenLimit, err
	}
	if m != nil && m.InputTokenLimit > 0 {
		return uint32(m.InputTokenLimit), nil
	}
	return DefaultInputTokenLimit, nil
}

// ModelOption describes an available Gemini chat model for UI selectors.
type ModelOption struct {
	ID          string
	DisplayName string
	Description string
}

// ListGeminiModels fetches the available Gemini chat models using apiKey.
// Callers should pass ResolveDummyAPIKey so LLM inference keys are not required.
func ListGeminiModels(ctx context.Context, apiKey string) ([]ModelOption, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, errors.New("Gemini API key is not configured for listing models")
	}
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, fmt.Errorf("init genai client: %w", err)
	}
	page, err := client.Models.List(ctx, nil)
	if err != nil {
		return nil, err
	}
	var models []ModelOption
	for {
		for _, m := range page.Items {
			if m == nil || m.Name == "" {
				continue
			}
			if len(m.SupportedActions) > 0 && !slices.Contains(m.SupportedActions, "generateContent") {
				continue
			}
			id := strings.TrimPrefix(m.Name, "models/")
			label := strings.TrimSpace(m.DisplayName)
			if label == "" {
				label = id
			}
			descParts := []string{id}
			if m.InputTokenLimit > 0 || m.OutputTokenLimit > 0 {
				descParts = append(descParts, fmt.Sprintf("in: %s / out: %s",
					FormatTokenCount(uint32(max(0, m.InputTokenLimit))),
					FormatTokenCount(uint32(max(0, m.OutputTokenLimit))),
				))
			}
			if d := strings.TrimSpace(m.Description); d != "" {
				descParts = append(descParts, d)
			}
			models = append(models, ModelOption{
				ID:          id,
				DisplayName: label,
				Description: strings.Join(descParts, " · "),
			})
		}
		if page.NextPageToken == "" {
			break
		}
		page, err = page.Next(ctx)
		if err != nil {
			return nil, err
		}
	}
	return models, nil
}
