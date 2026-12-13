package lib

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/lariv-in/lariv/core"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

// WSIncomingMessage is the JSON payload sent from the browser chat component.
type WSIncomingMessage struct {
	SessionID   int64   `json:"session_id"`
	Message     string  `json:"message"`
	Files       []int64 `json:"files"`
	Attach      bool    `json:"attach"`
	Stop        bool    `json:"stop"`
	HITLID      string  `json:"hitl_id"`
	HITLApprove bool    `json:"hitl_approve"`
	HITLDeny    bool    `json:"hitl_deny"`
}

// ParseWSMessage decodes either a flat JSON payload or an envelope `{ body: ... }`.
func ParseWSMessage(raw []byte) (WSIncomingMessage, error) {
	var env struct {
		Body *WSIncomingMessage `json:"body"`
	}
	if err := json.Unmarshal(raw, &env); err == nil && env.Body != nil {
		env.Body.Message = strings.TrimSpace(env.Body.Message)
		return *env.Body, nil
	}
	var flat WSIncomingMessage
	if err := json.Unmarshal(raw, &flat); err != nil {
		return WSIncomingMessage{}, err
	}
	flat.Message = strings.TrimSpace(flat.Message)
	return flat, nil
}

func (m WSIncomingMessage) IsAttach() bool {
	return m.Attach && !m.Stop && m.Message == "" && len(m.Files) == 0
}

func (m WSIncomingMessage) IsStop() bool {
	return m.Stop && !m.Attach && m.Message == "" && len(m.Files) == 0
}

func (m WSIncomingMessage) IsHITL() bool {
	return m.HITLID != "" && (m.HITLApprove || m.HITLDeny) && !m.Stop && !m.Attach && m.Message == "" && len(m.Files) == 0
}

func handleWS(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok || actor.UserID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("llm_assistant: ws upgrade: %v", err)
		return
	}
	defer conn.Close()

	pool, err := dbPool(app)
	if err != nil {
		_ = conn.WriteJSON(TurnStreamMsg{Type: "error", Payload: map[string]string{"error": err.Error()}})
		return
	}
	hub := GetTurnHub(app)
	if hub == nil {
		_ = conn.WriteJSON(TurnStreamMsg{Type: "error", Payload: map[string]string{"error": "turn hub not initialized"}})
		return
	}

	writeCh := make(chan TurnStreamMsg, 64)
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		for msg := range writeCh {
			if err := conn.WriteJSON(msg); err != nil {
				return
			}
		}
	}()

	var unsub func()
	var subSessionID int64
	subscribe := func(sid int64) {
		if sid <= 0 || sid == subSessionID {
			return
		}
		if unsub != nil {
			unsub()
		}
		subSessionID = sid
		ch, cancelSub := hub.Subscribe(sid)
		stopForward := make(chan struct{})
		unsub = func() {
			close(stopForward)
			cancelSub()
		}
		go func() {
			for {
				select {
				case m, ok := <-ch:
					if !ok {
						return
					}
					select {
					case writeCh <- m:
					default:
					}
				case <-stopForward:
					return
				}
			}
		}()
	}
	defer func() {
		if unsub != nil {
			unsub()
		}
		close(writeCh)
		<-doneCh
	}()

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		msg, err := ParseWSMessage(raw)
		if err != nil {
			writeCh <- TurnStreamMsg{Type: "error", Payload: map[string]string{"error": err.Error()}}
			continue
		}

		if msg.IsHITL() {
			hub.ResolveApproval(msg.HITLID, msg.HITLApprove && !msg.HITLDeny)
			continue
		}

		if msg.IsStop() {
			if msg.SessionID > 0 {
				if _, found, _ := GetSession(r.Context(), pool, msg.SessionID, actor.UserID, actor.Superuser); found {
					hub.Cancel(msg.SessionID)
				}
			}
			continue
		}

		if msg.IsAttach() {
			if msg.SessionID > 0 {
				if sess, found, _ := GetSession(r.Context(), pool, msg.SessionID, actor.UserID, actor.Superuser); found {
					subscribe(msg.SessionID)
					writeCh <- TurnStreamMsg{
						Type: "attached",
						Payload: map[string]any{
							"session_id":    msg.SessionID,
							"running":       hub.IsRunning(msg.SessionID),
							"context_usage": ContextUsagePayload(msg.SessionID, uint32(sess.ContextTokens), DefaultInputTokenLimit),
						},
					}
				}
			}
			continue
		}

		if msg.Message == "" && len(msg.Files) == 0 {
			continue
		}

		sid := msg.SessionID
		if sid <= 0 {
			sess, err := CreateSession(r.Context(), pool, actor.UserID, "")
			if err != nil {
				writeCh <- TurnStreamMsg{Type: "error", Payload: map[string]string{"error": err.Error()}}
				continue
			}
			sid = sess.ID
			writeCh <- TurnStreamMsg{
				Type:    "session_created",
				Payload: map[string]any{"session_id": sid},
			}
		} else {
			if _, found, err := GetSession(r.Context(), pool, sid, actor.UserID, actor.Superuser); err != nil || !found {
				writeCh <- TurnStreamMsg{Type: "error", Payload: map[string]string{"error": "session not found"}}
				continue
			}
		}

		subscribe(sid)
		if hub.IsRunning(sid) {
			writeCh <- TurnStreamMsg{Type: "error", Payload: map[string]string{"error": "a turn is already running for this session"}}
			continue
		}

		turnBaseCtx := context.WithoutCancel(r.Context())
		go func(sessionID int64, m WSIncomingMessage) {
			err := RunTurn(turnBaseCtx, app, pool, nil, TurnRequest{
				SessionID: sessionID,
				UserID:    actor.UserID,
				Role:      actor.Role,
				Superuser: actor.Superuser,
				Message:   m.Message,
				FileIDs:   m.Files,
			})
			if err != nil {
				if errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "context canceled") {
					hub.Broadcast(sessionID, TurnStreamMsg{
						Type:    "turn_done",
						Payload: map[string]any{"session_id": sessionID, "canceled": true},
					})
				} else {
					hub.Broadcast(sessionID, TurnStreamMsg{
						Type: "error",
						Payload: map[string]any{
							"session_id": sessionID,
							"error":      err.Error(),
						},
					})
				}
			}
		}(sid, msg)
	}
}
