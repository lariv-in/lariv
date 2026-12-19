package lib

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	imodels "google.golang.org/genai/interactions/models/interactions"
)

// TurnHub coordinates active turns, cancellation, WebSocket subscribers, and cached turn setup.
type TurnHub struct {
	mu      sync.Mutex
	cancels map[int64]context.CancelFunc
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

// Subscribe registers a buffered event channel (size 64) for sessionID and
// returns a cleanup callback that removes it when the subscriber disconnects.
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

// Broadcast delivers msg to every active subscriber of sessionID without blocking;
// slow subscribers drop messages once their 64-event buffer fills.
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

// RegisterCancel stores the cancellation callback for an active turn on sessionID.
func (h *TurnHub) RegisterCancel(sessionID int64, cancel context.CancelFunc) {
	h.mu.Lock()
	h.cancels[sessionID] = cancel
	h.mu.Unlock()
}

// ClearCancel removes the active turn cancellation callback for sessionID.
func (h *TurnHub) ClearCancel(sessionID int64) {
	h.mu.Lock()
	delete(h.cancels, sessionID)
	h.mu.Unlock()
}

// IsRunning reports whether a turn is currently registered as active for sessionID.
func (h *TurnHub) IsRunning(sessionID int64) bool {
	h.mu.Lock()
	_, ok := h.cancels[sessionID]
	h.mu.Unlock()
	return ok
}

// Cancel invokes and reports whether an active turn cancellation callback existed for sessionID.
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
