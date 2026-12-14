package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	imodels "google.golang.org/genai/interactions/models/interactions"
)

// RegisterHITL registers a HITL-gated script binding on the bus.
func RegisterHITL(app *core.App, b HITLBinding) {
	if app == nil || b.Name == "" || b.Run == nil {
		return
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, busHITL)
	if !ok || m == nil {
		seeded := map[string]any{}
		m = &seeded
		app.SetItem(m, busNamespace, busHITL)
	}
	(*m)[b.Name] = b
}

// ListHITLBindings returns all registered HITL bindings.
func ListHITLBindings(app *core.App) []HITLBinding {
	if app == nil {
		return nil
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, busHITL)
	if !ok || m == nil {
		return nil
	}
	out := make([]HITLBinding, 0, len(*m))
	for _, v := range *m {
		if b, ok := v.(HITLBinding); ok {
			out = append(out, b)
		}
	}
	return out
}

// HITLDecision is sent by the user over WebSocket to approve or deny a pending HITL request.
type HITLDecision struct {
	Approved bool
}

// TurnHub coordinates active turns, cancellation, pending HITL approvals, and cached turn setup.
type TurnHub struct {
	mu      sync.Mutex
	cancels map[int64]context.CancelFunc
	hitl    map[string]chan HITLDecision
	subs    map[int64]map[chan TurnStreamMsg]struct{}

	cacheMu      sync.RWMutex
	cachedPrefs  *Preferences
	cachedClient InteractionsClient
	cachedAPIKey string
	cachedTools  []imodels.Tool
	cachedLimits map[string]uint32
}

// TurnStreamMsg is an event broadcast to WebSocket subscribers of a session.
type TurnStreamMsg struct {
	Type    string `json:"type"`
	Payload any    `json:"payload,omitempty"`
}

// NewTurnHub constructs a TurnHub.
func NewTurnHub() *TurnHub {
	return &TurnHub{
		cancels:      map[int64]context.CancelFunc{},
		hitl:         map[string]chan HITLDecision{},
		subs:         map[int64]map[chan TurnStreamMsg]struct{}{},
		cachedLimits: map[string]uint32{},
	}
}

// InvalidateCache clears all cached preferences, client, tools, and model token limits.
func (h *TurnHub) InvalidateCache() {
	if h == nil {
		return
	}
	h.cacheMu.Lock()
	h.cachedPrefs = nil
	h.cachedClient = nil
	h.cachedAPIKey = ""
	h.cachedTools = nil
	h.cachedLimits = map[string]uint32{}
	h.cacheMu.Unlock()
}

// GetPreferences returns cached Preferences or loads and caches them.
func (h *TurnHub) GetPreferences(ctx context.Context, pool *pgxpool.Pool) (Preferences, error) {
	if h == nil {
		return LoadPreferences(ctx, pool)
	}
	h.cacheMu.RLock()
	if h.cachedPrefs != nil {
		p := *h.cachedPrefs
		h.cacheMu.RUnlock()
		return p, nil
	}
	h.cacheMu.RUnlock()

	p, err := LoadPreferences(ctx, pool)
	if err != nil {
		return Preferences{}, err
	}
	h.cacheMu.Lock()
	pCopy := p
	h.cachedPrefs = &pCopy
	h.cacheMu.Unlock()
	return p, nil
}

// GetClient returns a cached InteractionsClient for apiKey or creates and caches one.
func (h *TurnHub) GetClient(ctx context.Context, apiKey string) (InteractionsClient, error) {
	if h == nil {
		return NewInteractionsClient(ctx, apiKey)
	}
	h.cacheMu.RLock()
	if h.cachedClient != nil && h.cachedAPIKey == apiKey {
		c := h.cachedClient
		h.cacheMu.RUnlock()
		return c, nil
	}
	h.cacheMu.RUnlock()

	c, err := NewInteractionsClient(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	h.cacheMu.Lock()
	h.cachedClient = c
	h.cachedAPIKey = apiKey
	h.cacheMu.Unlock()
	return c, nil
}

// GetTools returns cached tool declarations or builds and caches them.
func (h *TurnHub) GetTools(app *core.App) []imodels.Tool {
	if h == nil {
		return BuildInteractionTools(app)
	}
	h.cacheMu.RLock()
	if h.cachedTools != nil {
		tools := h.cachedTools
		h.cacheMu.RUnlock()
		return tools
	}
	h.cacheMu.RUnlock()

	tools := BuildInteractionTools(app)
	h.cacheMu.Lock()
	h.cachedTools = tools
	h.cacheMu.Unlock()
	return tools
}

// GetInputTokenLimit returns the cached input token limit for model or fetches and caches it.
func (h *TurnHub) GetInputTokenLimit(ctx context.Context, client InteractionsClient, model string) uint32 {
	if h != nil {
		h.cacheMu.RLock()
		if limit, ok := h.cachedLimits[model]; ok && limit > 0 {
			h.cacheMu.RUnlock()
			return limit
		}
		h.cacheMu.RUnlock()
	}

	var limit uint32 = DefaultInputTokenLimit
	if client != nil {
		if l, _ := client.GetInputTokenLimit(ctx, model); l > 0 {
			limit = l
		}
	}
	if h != nil {
		h.cacheMu.Lock()
		if h.cachedLimits == nil {
			h.cachedLimits = map[string]uint32{}
		}
		h.cachedLimits[model] = limit
		h.cacheMu.Unlock()
	}
	return limit
}

// GetTurnHub returns the TurnHub from the app bus.
func GetTurnHub(app *core.App) *TurnHub {
	if app == nil {
		return nil
	}
	h, _ := app.GetItem[*TurnHub](busNamespace, busTurnHub)
	return h
}

func (h *TurnHub) Subscribe(sessionID int64) (chan TurnStreamMsg, func()) {
	ch := make(chan TurnStreamMsg, 64)
	h.mu.Lock()
	if h.subs[sessionID] == nil {
		h.subs[sessionID] = map[chan TurnStreamMsg]struct{}{}
	}
	h.subs[sessionID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if m, ok := h.subs[sessionID]; ok {
			delete(m, ch)
			if len(m) == 0 {
				delete(h.subs, sessionID)
			}
		}
		h.mu.Unlock()
	}
}

func (h *TurnHub) Broadcast(sessionID int64, msg TurnStreamMsg) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[sessionID] {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (h *TurnHub) RegisterCancel(sessionID int64, cancel context.CancelFunc) {
	h.mu.Lock()
	h.cancels[sessionID] = cancel
	h.mu.Unlock()
}

func (h *TurnHub) ClearCancel(sessionID int64) {
	h.mu.Lock()
	delete(h.cancels, sessionID)
	h.mu.Unlock()
}

func (h *TurnHub) IsRunning(sessionID int64) bool {
	h.mu.Lock()
	_, ok := h.cancels[sessionID]
	h.mu.Unlock()
	return ok
}

func (h *TurnHub) Cancel(sessionID int64) bool {
	h.mu.Lock()
	cancel, ok := h.cancels[sessionID]
	h.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		return true
	}
	return false
}

// RequestApproval creates a pending HITL request, broadcasts it to session subscribers, and blocks until resolved or ctx cancelled.
func (h *TurnHub) RequestApproval(ctx context.Context, pool *pgxpool.Pool, sessionID, userID int64, bindingName string, args []any) (bool, error) {
	if h == nil {
		return false, errors.New("HITL requires an active interactive turn")
	}
	id := uuid.NewString()
	argsBytes, _ := json.Marshal(args)
	if pool != nil {
		_, _ = pool.Exec(ctx, `
			INSERT INTO `+tableHITLRequests+` (id, session_id, user_id, binding_name, args_json, status)
			VALUES ($1, $2, $3, $4, $5, 'pending')
		`, id, sessionID, userID, bindingName, argsBytes)
	}

	ch := make(chan HITLDecision, 1)
	h.mu.Lock()
	h.hitl[id] = ch
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.hitl, id)
		h.mu.Unlock()
	}()

	h.Broadcast(sessionID, TurnStreamMsg{
		Type: "hitl_request",
		Payload: map[string]any{
			"id":           id,
			"session_id":   sessionID,
			"binding_name": bindingName,
			"args":         args,
		},
	})

	select {
	case dec := <-ch:
		status := "denied"
		if dec.Approved {
			status = "approved"
		}
		if pool != nil {
			_, _ = pool.Exec(ctx, `UPDATE `+tableHITLRequests+` SET status = $2, updated_at = now() WHERE id = $1`, id, status)
		}
		h.Broadcast(sessionID, TurnStreamMsg{
			Type: "hitl_resolved",
			Payload: map[string]any{
				"id":       id,
				"approved": dec.Approved,
			},
		})
		return dec.Approved, nil
	case <-ctx.Done():
		if pool != nil {
			_, _ = pool.Exec(context.Background(), `UPDATE `+tableHITLRequests+` SET status = 'expired', updated_at = now() WHERE id = $1`, id)
		}
		return false, fmt.Errorf("HITL request %s cancelled: %w", id, ctx.Err())
	}
}

// ResolveApproval delivers a user's approval or denial to a waiting HITL request.
func (h *TurnHub) ResolveApproval(id string, approved bool) bool {
	if h == nil || id == "" {
		return false
	}
	h.mu.Lock()
	ch, ok := h.hitl[id]
	h.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case ch <- HITLDecision{Approved: approved}:
		return true
	default:
		return false
	}
}
