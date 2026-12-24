package lib

import (
	"context"
	"encoding/json"
	"iter"
	"log"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
)

var chatWSUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

// ChatAttachment describes an attached file reference sent with a chat message.
type ChatAttachment struct {
	ID   any    `json:"id"`
	Name string `json:"name"`
}

// ChatToolCall describes an LLM tool invocation.
type ChatToolCall struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments any    `json:"arguments,omitempty"`
	HTML      string `json:"html,omitempty"`
}

// ChatToolResult describes an LLM tool execution result.
type ChatToolResult struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Result string `json:"result,omitempty"`
	HTML   string `json:"html,omitempty"`
}

// ChatHITLRequest describes a pending human-in-the-loop approval prompt.
type ChatHITLRequest struct {
	ID          string `json:"id"`
	BindingName string `json:"binding_name"`
	Args        any    `json:"args,omitempty"`
	HTML        string `json:"html,omitempty"`
}

// ChatHITLResolved describes the outcome of a human-in-the-loop approval prompt.
type ChatHITLResolved struct {
	ID          string `json:"id"`
	BindingName string `json:"binding_name"`
	Approved    bool   `json:"approved"`
	Pending     bool   `json:"pending,omitempty"`
	Args        any    `json:"args,omitempty"`
	HTML        string `json:"html,omitempty"`
	Result      any    `json:"result,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ChatContextUsage describes token context consumption for the chat.
type ChatContextUsage struct {
	Used    string  `json:"used"`
	Max     string  `json:"max"`
	Percent float64 `json:"percent"`
	Class   string  `json:"class,omitempty"`
}

// ChatMessage represents a complete history message or a partial/complete streamed event.
type ChatMessage struct {
	ID           string            `json:"id,omitempty"`
	Role         string            `json:"role,omitempty"`
	Type         string            `json:"type"`
	Partial      bool              `json:"partial,omitempty"`
	HTML         string            `json:"html,omitempty"`
	Text         string            `json:"text,omitempty"`
	ThoughtHTML  string            `json:"thought_html,omitempty"`
	Files        []string          `json:"files,omitempty"`
	ToolCalls    []ChatToolCall    `json:"tool_calls,omitempty"`
	ToolResults  []ChatToolResult  `json:"tool_results,omitempty"`
	ToolCall     *ChatToolCall     `json:"tool_call,omitempty"`
	ToolResult   *ChatToolResult   `json:"tool_result,omitempty"`
	HITLRequest  *ChatHITLRequest  `json:"hitl_request,omitempty"`
	HITLResolved *ChatHITLResolved `json:"hitl_resolved,omitempty"`
	ContextUsage *ChatContextUsage `json:"context_usage,omitempty"`
	Status       string            `json:"status,omitempty"`
	Error        string            `json:"error,omitempty"`
	Running      *bool             `json:"running,omitempty"`
}

// ChatInput represents an incoming message or control signal from the frontend.
type ChatInput struct {
	Message     string `json:"message"`
	Files       []any  `json:"files"`
	Stop        bool   `json:"stop"`
	HITLID      string `json:"hitl_id"`
	HITLApprove bool   `json:"hitl_approve"`
	HITLDeny    bool   `json:"hitl_deny"`
}

// ParseChatInput decodes either a flat JSON payload or an envelope `{ body: ... }`.
func ParseChatInput(raw []byte) (ChatInput, error) {
	var env struct {
		Body *ChatInput `json:"body"`
	}
	if err := json.Unmarshal(raw, &env); err == nil && env.Body != nil {
		env.Body.Message = strings.TrimSpace(env.Body.Message)
		return *env.Body, nil
	}
	var flat ChatInput
	if err := json.Unmarshal(raw, &flat); err != nil {
		return ChatInput{}, err
	}
	flat.Message = strings.TrimSpace(flat.Message)
	return flat, nil
}

// Chat is implemented by backends to drive a single <lariv-chat> WebSocket connection.
type Chat interface {
	// Stream yields outbound messages until ctx is cancelled or the backend ends the stream.
	Stream(ctx context.Context) iter.Seq2[ChatMessage, error]
	// Send handles a user message or HITL approval/denial payload from the client.
	Send(ctx context.Context, input ChatInput) error
	// Stop cancels any in-flight generation requested by the client.
	Stop(ctx context.Context) error
}

// ChatWSHandler returns an http.Handler that upgrades to a WebSocket and drives chat.
// Outbound writes are serialized through a bounded channel (capacity 64). On read failure
// it cancels ctx, waits for Stream to exit, closes the write channel, and drains queued writes.
// Origin validation is intentionally permissive (CheckOrigin returns true); enforce origin
// checks in host middleware when required.
func ChatWSHandler(chat Chat) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := chatWSUpgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("web_components: chat ws upgrade: %v", err)
			return
		}
		defer conn.Close()

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()

		writeCh := make(chan any, 64)
		doneWrite := make(chan struct{})
		go func() {
			defer close(doneWrite)
			for payload := range writeCh {
				if err := conn.WriteJSON(payload); err != nil {
					cancel()
					return
				}
			}
		}()

		enqueue := func(payload any) bool {
			select {
			case writeCh <- payload:
				return true
			case <-ctx.Done():
				return false
			}
		}

		streamDone := make(chan struct{})
		go func() {
			defer close(streamDone)
			for msg, err := range chat.Stream(ctx) {
				if err != nil {
					enqueue(ChatMessage{Type: "error", Error: err.Error()})
					return
				}
				if !enqueue(msg) {
					return
				}
			}
		}()

		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				cancel()
				break
			}
			input, err := ParseChatInput(raw)
			if err != nil {
				enqueue(ChatMessage{Type: "error", Error: err.Error()})
				continue
			}
			if input.Stop {
				if err := chat.Stop(ctx); err != nil {
					enqueue(ChatMessage{Type: "error", Error: err.Error()})
				}
				continue
			}
			if err := chat.Send(ctx, input); err != nil {
				enqueue(ChatMessage{Type: "error", Error: err.Error()})
			}
		}

		<-streamDone
		close(writeCh)
		<-doneWrite
	})
}
