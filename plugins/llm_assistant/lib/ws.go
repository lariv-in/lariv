package lib

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// SessionChat implements webcomponents.Chat for a single llm_assistant session.
type SessionChat struct {
	app       *core.App
	pool      *pgxpool.Pool
	hub       *TurnHub
	actor     usersLib.Actor
	sessionID int64
}

// NewSessionChat constructs a SessionChat for sessionID.
func NewSessionChat(app *core.App, pool *pgxpool.Pool, hub *TurnHub, actor usersLib.Actor, sessionID int64) *SessionChat {
	return &SessionChat{
		app:       app,
		pool:      pool,
		hub:       hub,
		actor:     actor,
		sessionID: sessionID,
	}
}

// Stream subscribes to TurnHub events for the session and yields normalized
// webcomponents.ChatMessage values. Thought and text deltas are accumulated and
// re-rendered through larivmarkdown.RenderSafe at most once every 80ms, and
// flushed with Partial=false before tool calls, turn completion, or errors.
func (c *SessionChat) Stream(ctx context.Context) iter.Seq2[webcomponents.ChatMessage, error] {
	return func(yield func(webcomponents.ChatMessage, error) bool) {
		if c.hub == nil {
			yield(webcomponents.ChatMessage{}, errors.New("turn hub not initialized"))
			return
		}
		ch, pending, cancelSub := c.hub.SubscribeWithPending(c.sessionID)
		defer cancelSub()

		emitHITLRequest := func(p map[string]any) bool {
			id, _ := p["id"].(string)
			bindingName, _ := p["binding_name"].(string)
			html, _ := p["html"].(string)
			return yield(webcomponents.ChatMessage{
				Type: "hitl_request",
				HITLRequest: &webcomponents.ChatHITLRequest{
					ID:          id,
					BindingName: bindingName,
					Args:        p["args"],
					HTML:        html,
				},
			}, nil)
		}

		for _, m := range pending {
			if p, _ := m.Payload.(map[string]any); p != nil {
				if !emitHITLRequest(p) {
					return
				}
			}
		}

		var thoughtBuf strings.Builder
		var textBuf strings.Builder
		thoughtDirty := false
		textDirty := false
		const renderInterval = 80 * time.Millisecond
		var lastRender time.Time

		flushThought := func(partial bool) bool {
			if thoughtBuf.Len() == 0 {
				return true
			}
			thoughtDirty = false
			lastRender = time.Now()
			return yield(webcomponents.ChatMessage{
				Type:    "thought",
				Partial: partial,
				HTML:    larivmarkdown.RenderSafe(thoughtBuf.String()),
			}, nil)
		}

		flushText := func(partial bool) bool {
			if textBuf.Len() == 0 {
				return true
			}
			textDirty = false
			lastRender = time.Now()
			return yield(webcomponents.ChatMessage{
				Type:    "text",
				Partial: partial,
				HTML:    larivmarkdown.RenderSafe(textBuf.String()),
			}, nil)
		}

		ticker := time.NewTicker(renderInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if thoughtDirty {
					if !flushThought(true) {
						return
					}
				}
				if textDirty {
					if !flushText(true) {
						return
					}
				}
			case m, ok := <-ch:
				if !ok {
					return
				}
				p, _ := m.Payload.(map[string]any)
				switch m.Type {
				case "thought_delta":
					delta, _ := p["delta"].(string)
					if delta != "" {
						thoughtBuf.WriteString(delta)
						thoughtDirty = true
						if time.Since(lastRender) >= renderInterval {
							if !flushThought(true) {
								return
							}
						}
					}
				case "text_delta":
					if thoughtBuf.Len() > 0 {
						if !flushThought(false) {
							return
						}
						thoughtBuf.Reset()
					}
					delta, _ := p["delta"].(string)
					if delta != "" {
						textBuf.WriteString(delta)
						textDirty = true
						if time.Since(lastRender) >= renderInterval {
							if !flushText(true) {
								return
							}
						}
					}
				case "tool_call":
					if thoughtBuf.Len() > 0 {
						if !flushThought(false) {
							return
						}
						thoughtBuf.Reset()
					}
					if textBuf.Len() > 0 {
						if !flushText(false) {
							return
						}
						textBuf.Reset()
					}
					id, _ := p["id"].(string)
					name, _ := p["name"].(string)
					html, _ := p["html"].(string)
					if !yield(webcomponents.ChatMessage{
						Type: "tool_call",
						ToolCall: &webcomponents.ChatToolCall{
							ID:        id,
							Name:      name,
							Arguments: p["arguments"],
							HTML:      html,
						},
					}, nil) {
						return
					}
				case "tool_result":
					id, _ := p["id"].(string)
					name, _ := p["name"].(string)
					res, _ := p["result"].(string)
					html, _ := p["html"].(string)
					if !yield(webcomponents.ChatMessage{
						Type: "tool_result",
						ToolResult: &webcomponents.ChatToolResult{
							ID:     id,
							Name:   name,
							Result: res,
							HTML:   html,
						},
					}, nil) {
						return
					}
				case "hitl_request":
					if !emitHITLRequest(p) {
						return
					}
				case "hitl_resolved", "hitl_result":
					id, _ := p["id"].(string)
					bindingName, _ := p["binding_name"].(string)
					approved, _ := p["approved"].(bool)
					pending, _ := p["pending"].(bool)
					html, _ := p["html"].(string)
					errMsg, _ := p["error"].(string)
					if !yield(webcomponents.ChatMessage{
						Type: "hitl_resolved",
						HITLResolved: &webcomponents.ChatHITLResolved{
							ID:          id,
							BindingName: bindingName,
							Approved:    approved,
							Pending:     pending,
							Args:        p["args"],
							HTML:        html,
							Result:      p["result"],
							Error:       errMsg,
						},
					}, nil) {
						return
					}
				case "context_usage":
					cu := contextUsageFromPayload(p)
					if cu != nil {
						if !yield(webcomponents.ChatMessage{
							Type:         "context_usage",
							ContextUsage: cu,
						}, nil) {
							return
						}
					}
				case "turn_done":
					if thoughtBuf.Len() > 0 {
						if !flushThought(false) {
							return
						}
						thoughtBuf.Reset()
					}
					if textBuf.Len() > 0 {
						if !flushText(false) {
							return
						}
						textBuf.Reset()
					}
					if !yield(webcomponents.ChatMessage{Type: "turn_done"}, nil) {
						return
					}
				case "error":
					if thoughtBuf.Len() > 0 {
						if !flushThought(false) {
							return
						}
						thoughtBuf.Reset()
					}
					if textBuf.Len() > 0 {
						if !flushText(false) {
							return
						}
						textBuf.Reset()
					}
					errMsg, _ := p["error"].(string)
					if !yield(webcomponents.ChatMessage{Type: "error", Error: errMsg}, nil) {
						return
					}
				}
			}
		}
	}
}

// Send resolves a pending HITL approval if input carries a HITLID decision, or
// starts a background RunTurn goroutine using context.WithoutCancel so closing
// the WebSocket does not abort an in-flight turn. Returns an error if a turn is
// already running for the session.
func (c *SessionChat) Send(ctx context.Context, input webcomponents.ChatInput) error {
	if input.HITLID != "" && (input.HITLApprove || input.HITLDeny) {
		if c.app != nil {
			if resolveFn, ok := c.app.GetItem[scriptenv.ResolveHITLFunc]("script_env", "services", "resolve_hitl"); ok && resolveFn != nil {
				resolveFn(input.HITLID, input.HITLApprove && !input.HITLDeny)
			}
		}
		return nil
	}

	fileIDs := parseFileIDs(input.Files)
	if input.Message == "" && len(fileIDs) == 0 {
		return nil
	}

	if c.hub == nil {
		return errors.New("turn hub not initialized")
	}
	if c.hub.IsRunning(c.sessionID) {
		return errors.New("a turn is already running for this session")
	}

	turnBaseCtx := context.WithoutCancel(ctx)
	go func() {
		err := RunTurn(turnBaseCtx, c.app, c.pool, nil, TurnRequest{
			SessionID: c.sessionID,
			UserID:    c.actor.UserID,
			Role:      c.actor.Role,
			Superuser: c.actor.Superuser,
			Message:   input.Message,
			FileIDs:   fileIDs,
		})
		if err != nil {
			if errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "context canceled") {
				c.hub.Broadcast(c.sessionID, TurnStreamMsg{
					Type:    "turn_done",
					Payload: map[string]any{"session_id": c.sessionID, "canceled": true},
				})
			} else {
				c.hub.Broadcast(c.sessionID, TurnStreamMsg{
					Type: "error",
					Payload: map[string]any{
						"session_id": c.sessionID,
						"error":      err.Error(),
					},
				})
			}
		}
	}()
	return nil
}

// Stop cancels the active turn for this session, if any.
func (c *SessionChat) Stop(_ context.Context) error {
	if c.hub != nil {
		c.hub.Cancel(c.sessionID)
	}
	return nil
}

func parseFileIDs(raw []any) []int64 {
	if len(raw) == 0 {
		return nil
	}
	out := make([]int64, 0, len(raw))
	for _, item := range raw {
		switch v := item.(type) {
		case float64:
			if v > 0 {
				out = append(out, int64(v))
			}
		case int64:
			if v > 0 {
				out = append(out, v)
			}
		case string:
			if id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && id > 0 {
				out = append(out, id)
			}
		}
	}
	return out
}

func contextUsageFromPayload(p map[string]any) *webcomponents.ChatContextUsage {
	if p == nil {
		return nil
	}
	toStr := func(v any) string {
		if v == nil {
			return "0"
		}
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprint(v)
	}
	pct, _ := p["percent"].(float64)
	if pct == 0 {
		if n, ok := p["percent"].(int); ok {
			pct = float64(n)
		}
	}
	cls, _ := p["class"].(string)
	return &webcomponents.ChatContextUsage{
		Used:    toStr(p["used"]),
		Max:     toStr(p["max"]),
		Percent: pct,
		Class:   cls,
	}
}

func handleWS(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok || actor.UserID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	sid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || sid <= 0 {
		http.Error(w, "invalid session id", http.StatusBadRequest)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if _, found, err := GetSession(r.Context(), pool, sid, actor.UserID, actor.Superuser); err != nil {
		serverError(w, err)
		return
	} else if !found {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	hub := GetTurnHub(app)
	chat := NewSessionChat(app, pool, hub, actor, sid)
	webcomponents.ChatWSHandler(chat).ServeHTTP(w, r)
}
