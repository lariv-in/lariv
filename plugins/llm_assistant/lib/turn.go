package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	imodels "google.golang.org/genai/interactions/models/interactions"
)

const assistantSystemPrompt = `You are the Lariv Assistant. Help the user concisely and accurately.
When you need to compute, transform data, or access deployment-specific helpers, use run_script (Lua) after checking available bindings with list_script_env.
When modifying an existing file in the virtual filesystem, call read_vnode first, then edit_vnode.
Your responses are rendered as sanitized Markdown with client-side KaTeX for LaTeX math (raw HTML/SVG/scripts are stripped).
For math: use $...$ (no spaces just inside the delimiters) or \(...\) for inline equations, and $$...$$, \[...\], or standard AMS environments (equation, align, alignat, gather, CD, with optional *) for display equations. Do not put math in code blocks unless showing literal LaTeX source. Escape literal dollar signs as \$ when ambiguous; currency like $5 and $10 or $5-$10 is kept as plain text.`

// TurnRequest starts one interactive user turn on a session.
type TurnRequest struct {
	SessionID int64
	UserID    int64
	Role      string
	Superuser bool
	Message   string
	FileIDs   []int64
}

// RunTurn executes a streaming Gemini Interactions API turn with multi-round tool calls,
// persistence, token usage tracking, and context compaction.
func RunTurn(ctx context.Context, app *core.App, pool *pgxpool.Pool, client InteractionsClient, req TurnRequest) error {
	ctx = usersLib.WithActor(ctx, usersLib.Actor{
		UserID:    req.UserID,
		Role:      req.Role,
		Superuser: req.Superuser,
	})
	hub := GetTurnHub(app)
	turnCtx, cancel := context.WithCancel(ctx)
	if hub != nil {
		hub.RegisterCancel(req.SessionID, cancel)
		defer hub.ClearCancel(req.SessionID)
	}
	defer cancel()

	prefs, err := hub.GetPreferences(turnCtx, pool)
	if err != nil {
		return err
	}
	model := ResolveChatModel(app, prefs)
	if client == nil {
		client, err = hub.GetClient(turnCtx, ResolveAPIKey(prefs))
		if err != nil {
			return err
		}
	}

	// Build user message parts (text + attached VNodes).
	var userParts []SessionMessagePart
	var inputContents []imodels.Content
	if strings.TrimSpace(req.Message) != "" {
		userParts = append(userParts, SessionMessagePart{
			Kind: PartKindText,
			Text: &PartText{Text: req.Message},
		})
		inputContents = append(inputContents, imodels.NewContent(imodels.TextContent{Text: req.Message}))
	}
	for _, fid := range req.FileIDs {
		data, info, err := fsOpenNode(turnCtx, app, fid)
		if err != nil {
			log.Printf("llm_assistant: failed to open attached vnode %d: %v", fid, err)
			continue
		}
		vid := info.ID
		if utf8.Valid(data) {
			txt := fmt.Sprintf("Attached file %s (vnode_id=%d):\n```\n%s\n```", info.SlashPath, info.ID, string(data))
			userParts = append(userParts, SessionMessagePart{
				Kind: PartKindInlineData,
				InlineData: &PartInlineData{
					MimeType:    "text/plain",
					Data:        data,
					DisplayName: info.Name,
					VNodeID:     &vid,
				},
			})
			inputContents = append(inputContents, imodels.NewContent(imodels.TextContent{Text: txt}))
		} else {
			mimeType := detectVnodeMimeType(info.Name, data)
			uploaded, err := EnsureGeminiFile(turnCtx, pool, client, info.ID, data, mimeType, info.Name)
			if err != nil {
				log.Printf("llm_assistant: failed to upload attached vnode %d (%s): %v", fid, mimeType, err)
				userParts = append(userParts, SessionMessagePart{
					Kind: PartKindInlineData,
					InlineData: &PartInlineData{
						MimeType:    mimeType,
						Data:        data,
						DisplayName: info.Name,
						VNodeID:     &vid,
					},
				})
				inputContents = append(inputContents, imodels.NewContent(imodels.TextContent{
					Text: fmt.Sprintf("Attached file %s (vnode_id=%d, mime_type=%s)", info.SlashPath, info.ID, mimeType),
				}))
			} else {
				userParts = append(userParts, SessionMessagePart{
					Kind: PartKindFileData,
					FileData: &PartFileData{
						DisplayName: info.Name,
						FileURI:     uploaded.URI,
						MimeType:    uploaded.MimeType,
						VNodeID:     &vid,
					},
				})
				uri := uploaded.URI
				inputContents = append(inputContents, imodels.NewContent(imodels.DocumentContent{URI: &uri}))
			}
		}
	}
	if len(inputContents) == 0 {
		return errors.New("message cannot be empty")
	}

	if _, err := AppendMessage(turnCtx, pool, req.SessionID, "user", nil, userParts); err != nil {
		return err
	}

	// Set initial session title from first message if blank.
	if sess, ok, _ := GetSession(turnCtx, pool, req.SessionID, req.UserID, req.Superuser); ok && strings.TrimSpace(sess.Title) == "" {
		title := strings.TrimSpace(req.Message)
		if len(title) > 64 {
			title = title[:64] + "..."
		}
		if title == "" {
			title = "New Chat"
		}
		_ = UpdateSessionTitle(turnCtx, pool, req.SessionID, title)
	}

	prevID := LastInteractionID(turnCtx, pool, req.SessionID)
	sysPrompt := assistantSystemPrompt
	// Inject the latest compaction summary only when there is no prior interaction ID to chain from.
	if comp, ok, _ := LatestCompaction(turnCtx, pool, req.SessionID); ok && comp.Summary != "" && prevID == "" {
		sysPrompt += "\n\nConversation summary so far:\n" + comp.Summary
	}
	tools := hub.GetTools(app)

	var currentInput imodels.InteractionsInput
	if len(inputContents) == 1 && inputContents[0].TextContent != nil {
		currentInput = imodels.NewInteractionsInput(inputContents[0].TextContent.Text)
	} else {
		currentInput = imodels.NewInteractionsInput(inputContents)
	}

	tc := ToolContext{
		SessionID: req.SessionID,
		UserID:    req.UserID,
		Role:      req.Role,
		Superuser: req.Superuser,
	}

	var inputLimit uint32
	resolveInputLimit := func() uint32 {
		if inputLimit == 0 {
			inputLimit = hub.GetInputTokenLimit(turnCtx, client, model)
		}
		return inputLimit
	}

	for range AssistantToolRounds {
		if turnCtx.Err() != nil {
			return turnCtx.Err()
		}

		stream, err := client.StreamModelInteraction(turnCtx, CreateInteractionInput{
			Model:                 model,
			SystemInstruction:     sysPrompt,
			PreviousInteractionID: prevID,
			Input:                 currentInput,
			Tools:                 tools,
			MaxOutputTokens:       prefs.MaxOutputTokens,
		})
		if err != nil {
			return err
		}

		var textBuf strings.Builder
		var thoughtBuf strings.Builder
		var calls []FunctionCallData
		seenCallIDs := map[string]bool{}
		var interactionID string
		var finalUsage *UsageStats

		for ev := range stream {
			if ev.Err != nil {
				return ev.Err
			}
			if ev.InteractionID != "" {
				interactionID = ev.InteractionID
			}
			if ev.ThoughtDelta != "" {
				thoughtBuf.WriteString(ev.ThoughtDelta)
				if hub != nil {
					hub.Broadcast(req.SessionID, TurnStreamMsg{
						Type:    "thought_delta",
						Payload: map[string]any{"session_id": req.SessionID, "delta": ev.ThoughtDelta},
					})
				}
			}
			if ev.TextDelta != "" {
				textBuf.WriteString(ev.TextDelta)
				if hub != nil {
					hub.Broadcast(req.SessionID, TurnStreamMsg{
						Type:    "text_delta",
						Payload: map[string]any{"session_id": req.SessionID, "delta": ev.TextDelta},
					})
				}
			}
			if ev.FunctionCall != nil && !seenCallIDs[ev.FunctionCall.ID] {
				seenCallIDs[ev.FunctionCall.ID] = true
				calls = append(calls, *ev.FunctionCall)
			}
			if ev.Usage != nil {
				finalUsage = ev.Usage
			}
		}

		if interactionID != "" {
			prevID = interactionID
		}

		var modelParts []SessionMessagePart
		if thoughtBuf.Len() > 0 {
			modelParts = append(modelParts, SessionMessagePart{
				Kind:    PartKindText,
				Thought: true,
				Text:    &PartText{Text: thoughtBuf.String()},
			})
		}
		if textBuf.Len() > 0 {
			modelParts = append(modelParts, SessionMessagePart{
				Kind: PartKindText,
				Text: &PartText{Text: textBuf.String()},
			})
		}
		for _, fc := range calls {
			modelParts = append(modelParts, SessionMessagePart{
				Kind: PartKindFunctionCall,
				FunctionCall: &PartFunctionCall{
					FunctionCallID: fc.ID,
					Name:           fc.Name,
					Args:           fc.Arguments,
				},
			})
		}

		var ixPtr *string
		if interactionID != "" {
			ixPtr = &interactionID
		}
		if len(modelParts) > 0 {
			if _, err := AppendMessage(turnCtx, pool, req.SessionID, "model", ixPtr, modelParts); err != nil {
				log.Printf("llm_assistant: persist model message: %v", err)
			}
		}

		if finalUsage != nil {
			if finalUsage.TotalTokens > 0 {
				_ = RecordTokenUsage(turnCtx, pool, req.UserID, model, int64(finalUsage.TotalTokens))
				_ = UpdateSessionContextTokens(turnCtx, pool, req.SessionID, finalUsage.TotalTokens)
				if hub != nil {
					hub.Broadcast(req.SessionID, TurnStreamMsg{
						Type:    "context_usage",
						Payload: ContextUsagePayload(req.SessionID, uint32(finalUsage.TotalTokens), resolveInputLimit()),
					})
				}
			}
		}

		if len(calls) == 0 {
			break
		}

		// Execute tool calls and build FunctionResultSteps for the next round.
		var resultSteps []imodels.Step
		var toolParts []SessionMessagePart
		for _, fc := range calls {
			argBytes, _ := json.Marshal(fc.Arguments)
			if hub != nil {
				callPayload := map[string]any{
					"session_id": req.SessionID,
					"id":         fc.ID,
					"name":       fc.Name,
					"arguments":  fc.Arguments,
				}
				if argsHTML := renderToolHTML(turnCtx, app, fc.Name, false, argBytes); argsHTML != "" {
					callPayload["html"] = argsHTML
				}
				hub.Broadcast(req.SessionID, TurnStreamMsg{
					Type:    "tool_call",
					Payload: callPayload,
				})
			}

			var out any
			var toolErr error
			collector := &attachedFilesCollector{}
			def, ok := GetTool(app, fc.Name)
			if !ok {
				toolErr = fmt.Errorf("unknown tool %q", fc.Name)
			} else {
				execCtx := withAttachedFilesCollector(withTurnClient(turnCtx, client), collector)
				out, toolErr = def.Execute(execCtx, app, tc, argBytes)
			}

			var resultStr string
			if toolErr != nil {
				errObj, _ := json.Marshal(map[string]string{"error": toolErr.Error()})
				resultStr = string(errObj)
			} else {
				resBytes, _ := json.Marshal(out)
				resultStr = string(resBytes)
			}

			if hub != nil {
				resPayload := map[string]any{
					"session_id": req.SessionID,
					"id":         fc.ID,
					"name":       fc.Name,
					"result":     resultStr,
				}
				if resHTML := renderToolHTML(turnCtx, app, fc.Name, true, json.RawMessage(resultStr)); resHTML != "" {
					resPayload["html"] = resHTML
				}
				hub.Broadcast(req.SessionID, TurnStreamMsg{
					Type:    "tool_result",
					Payload: resPayload,
				})
			}

			var frParts []FunctionResponsePart
			resultUnion := imodels.NewFunctionResultStepResultUnion(resultStr)
			if toolErr == nil {
				if attached := collector.Items(); len(attached) > 0 {
					frParts = make([]FunctionResponsePart, 0, len(attached))
					subs := make([]imodels.FunctionResultSubcontent, 0, 1+len(attached))
					subs = append(subs, imodels.NewFunctionResultSubcontent(imodels.TextContent{Text: resultStr}))
					for _, att := range attached {
						frParts = append(frParts, att.part)
						subs = append(subs, att.subcontent)
					}
					resultUnion = imodels.NewFunctionResultStepResultUnion(subs)
				}
			}

			toolParts = append(toolParts, SessionMessagePart{
				Kind: PartKindFunctionResponse,
				FunctionResponse: &PartFunctionResponse{
					FunctionResponseID: fc.ID,
					Name:               fc.Name,
					Response:           json.RawMessage(resultStr),
					Parts:              frParts,
				},
			})

			nameCopy := fc.Name
			resultSteps = append(resultSteps, imodels.NewStep(imodels.FunctionResultStep{
				CallID: fc.ID,
				Name:   &nameCopy,
				Result: resultUnion,
			}))
		}

		if _, err := AppendMessage(turnCtx, pool, req.SessionID, "model", nil, toolParts); err != nil {
			log.Printf("llm_assistant: persist tool results: %v", err)
		}
		currentInput = imodels.NewInteractionsInput(resultSteps)
	}

	// Check compaction after turn finishes.
	if sess, ok, _ := GetSession(turnCtx, pool, req.SessionID, req.UserID, req.Superuser); ok {
		compacted, err := CompactSessionIfNeeded(turnCtx, app, pool, client, prefs, sess, resolveInputLimit())
		if err != nil {
			log.Printf("llm_assistant: compaction: %v", err)
		} else if compacted && hub != nil {
			hub.Broadcast(req.SessionID, TurnStreamMsg{
				Type:    "context_usage",
				Payload: ContextUsagePayload(req.SessionID, 0, resolveInputLimit()),
			})
		}
	}

	if hub != nil {
		hub.Broadcast(req.SessionID, TurnStreamMsg{
			Type:    "turn_done",
			Payload: map[string]any{"session_id": req.SessionID},
		})
	}
	return nil
}
