package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

// HITLBinding describes a script_env function that pauses for human approval before running.
// Name, Format, and Run are all required.
type HITLBinding struct {
	Name   string
	Doc    string
	Format HITLFormatterFunc
	Run    func(ctx context.Context, app *core.App, sessionID *int64, args []any) (any, error)
}

// HITLDecision is sent by a human reviewer to approve or deny a pending HITL request.
type HITLDecision struct {
	Approved bool
}

// HITLEvent describes a pending, resolved, or completed HITL approval broadcast to session listeners.
type HITLEvent struct {
	Type        string // "hitl_request", "hitl_resolved", or "hitl_result"
	ID          string
	SessionID   int64
	UserID      int64
	BindingName string
	HTML        string
	Args        []any
	Approved    bool
	Result      any
	Error       string
}

// HITLRequest is the persisted record payload passed to HITLHooks.
type HITLRequest struct {
	ID          string
	SessionID   int64
	UserID      int64
	BindingName string
	HTML        string
	Args        []any
	Status      string // "pending", "approved", "denied", "expired"
}

// HITLHooks connects HITLHub to host-provided transport (e.g., WebSocket broadcast)
// and optional persistence (e.g., llm_assistant.hitl_requests).
type HITLHooks struct {
	// ExtractUserID returns the acting user ID from the script context (optional).
	ExtractUserID func(ctx context.Context) int64
	// OnCreate is called before blocking; returning a non-nil error aborts the request (fail closed).
	OnCreate func(ctx context.Context, req HITLRequest) error
	// OnStatus is called when a request becomes "approved", "denied", or "expired".
	// On "expired", ctx is context.Background() so status persists after cancellation.
	OnStatus func(ctx context.Context, req HITLRequest)
	// OnEvent broadcasts "hitl_request" and "hitl_resolved" events to interactive listeners.
	OnEvent func(ev HITLEvent)
}

// HITLHub manages HITL binding registrations, pending approval channels, and approval hooks.
type HITLHub struct {
	mu       sync.Mutex
	bindings map[string]HITLBinding
	order    []string
	pending  map[string]chan HITLDecision
	hooks    HITLHooks
}

// NewHITLHub constructs an empty, concurrency-safe HITLHub.
func NewHITLHub() *HITLHub {
	return &HITLHub{
		bindings: map[string]HITLBinding{},
		pending:  map[string]chan HITLDecision{},
	}
}

// SetHooks replaces the host hooks used for user extraction, persistence, and event delivery.
func (h *HITLHub) SetHooks(hooks HITLHooks) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.hooks = hooks
	h.mu.Unlock()
}

// Register stores b in registration order and immediately registers/replaces its
// approval-gated contextual wrapper on reg (if non-nil).
// Returns an error if b.Name, b.Run, or b.Format is missing.
func (h *HITLHub) Register(reg *Registry, b HITLBinding) error {
	if h == nil {
		return errors.New("HITL hub is nil")
	}
	if b.Name == "" {
		return errors.New("HITL binding name is required")
	}
	if b.Run == nil {
		return fmt.Errorf("HITL binding %q requires Run", b.Name)
	}
	if b.Format == nil {
		return fmt.Errorf("HITL binding %q requires Format", b.Name)
	}
	h.mu.Lock()
	if h.bindings == nil {
		h.bindings = map[string]HITLBinding{}
	}
	if _, exists := h.bindings[b.Name]; !exists {
		h.order = append(h.order, b.Name)
	}
	h.bindings[b.Name] = b
	h.mu.Unlock()

	if reg == nil {
		return nil
	}
	binding := b
	doc := hitlDoc(binding.Name, binding.Doc)
	reg.RegisterContextual(binding.Name, doc, func(_ Ctx) Binding {
		return Func(func(c Ctx, args ...any) (any, error) {
			if c.SessionID == nil || *c.SessionID <= 0 {
				return nil, errors.New("HITL bindings require an interactive chat session")
			}
			renderedHTML, err := renderHITLHTML(c.Context, c.App, binding, args)
			if err != nil {
				return nil, err
			}
			h.mu.Lock()
			extractUser := h.hooks.ExtractUserID
			h.mu.Unlock()
			var userID int64
			if extractUser != nil {
				userID = extractUser(c.Context)
			}
			reqID, approved, err := h.requestApproval(c.Context, *c.SessionID, userID, binding.Name, renderedHTML, args)
			if err != nil {
				return nil, err
			}
			if !approved {
				return nil, errors.New("action denied by user")
			}
			res, runErr := binding.Run(c.Context, c.App, c.SessionID, args)
			h.emitResult(reqID, *c.SessionID, userID, binding.Name, renderedHTML, args, res, runErr)
			return res, runErr
		})
	})
	return nil
}

func renderHITLHTML(ctx context.Context, app *core.App, b HITLBinding, args []any) (string, error) {
	comp, err := b.Format(ctx, app, args)
	if err != nil {
		return "", fmt.Errorf("format HITL %s: %w", b.Name, err)
	}
	if comp == nil {
		return "", fmt.Errorf("format HITL %s returned nil component", b.Name)
	}
	var buf strings.Builder
	if err := comp.Render(ctx, &buf); err != nil {
		return "", fmt.Errorf("render HITL %s: %w", b.Name, err)
	}
	return buf.String(), nil
}

func hitlDoc(name, doc string) string {
	if strings.Contains(strings.ToLower(doc), "requires human approval") {
		return doc
	}
	if doc == "" {
		return name + " (requires human approval)"
	}
	return doc + " (requires human approval)"
}

// List returns all registered HITL bindings in registration order.
func (h *HITLHub) List() []HITLBinding {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]HITLBinding, 0, len(h.order))
	for _, name := range h.order {
		if b, ok := h.bindings[name]; ok {
			out = append(out, b)
		}
	}
	return out
}

// RequestApproval creates a pending HITL request, emits hitl_request via hooks.OnEvent,
// and blocks until ResolveApproval delivers a decision or ctx is cancelled.
func (h *HITLHub) RequestApproval(ctx context.Context, sessionID, userID int64, bindingName, html string, args []any) (bool, error) {
	_, approved, err := h.requestApproval(ctx, sessionID, userID, bindingName, html, args)
	return approved, err
}

func (h *HITLHub) requestApproval(ctx context.Context, sessionID, userID int64, bindingName, html string, args []any) (string, bool, error) {
	if h == nil {
		return "", false, errors.New("HITL requires an active interactive turn")
	}
	h.mu.Lock()
	hooks := h.hooks
	h.mu.Unlock()
	if hooks.OnEvent == nil {
		return "", false, errors.New("HITL requires an active interactive approval handler")
	}

	id := uuid.NewString()
	req := HITLRequest{
		ID:          id,
		SessionID:   sessionID,
		UserID:      userID,
		BindingName: bindingName,
		HTML:        html,
		Args:        args,
		Status:      "pending",
	}
	if hooks.OnCreate != nil {
		if err := hooks.OnCreate(ctx, req); err != nil {
			return "", false, fmt.Errorf("HITL request %s persist failed: %w", id, err)
		}
	}

	ch := make(chan HITLDecision, 1)
	h.mu.Lock()
	if h.pending == nil {
		h.pending = map[string]chan HITLDecision{}
	}
	h.pending[id] = ch
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
	}()

	hooks.OnEvent(HITLEvent{
		Type:        "hitl_request",
		ID:          id,
		SessionID:   sessionID,
		UserID:      userID,
		BindingName: bindingName,
		HTML:        html,
		Args:        args,
	})

	select {
	case dec := <-ch:
		status := "denied"
		if dec.Approved {
			status = "approved"
		}
		if hooks.OnStatus != nil {
			req.Status = status
			hooks.OnStatus(ctx, req)
		}
		hooks.OnEvent(HITLEvent{
			Type:        "hitl_resolved",
			ID:          id,
			SessionID:   sessionID,
			UserID:      userID,
			BindingName: bindingName,
			HTML:        html,
			Args:        args,
			Approved:    dec.Approved,
		})
		return id, dec.Approved, nil
	case <-ctx.Done():
		// Use a detached context so the expired status persists after ctx cancellation.
		if hooks.OnStatus != nil {
			req.Status = "expired"
			hooks.OnStatus(context.Background(), req)
		}
		return "", false, fmt.Errorf("HITL request %s cancelled: %w", id, ctx.Err())
	}
}

func (h *HITLHub) emitResult(id string, sessionID, userID int64, bindingName, html string, args []any, result any, runErr error) {
	if h == nil {
		return
	}
	h.mu.Lock()
	onEvent := h.hooks.OnEvent
	h.mu.Unlock()
	if onEvent == nil {
		return
	}
	var errMsg string
	if runErr != nil {
		errMsg = runErr.Error()
	}
	onEvent(HITLEvent{
		Type:        "hitl_result",
		ID:          id,
		SessionID:   sessionID,
		UserID:      userID,
		BindingName: bindingName,
		HTML:        html,
		Args:        args,
		Approved:    true,
		Result:      result,
		Error:       errMsg,
	})
}

// ResolveApproval delivers a user's approval or denial to a waiting HITL request.
func (h *HITLHub) ResolveApproval(id string, approved bool) bool {
	if h == nil || id == "" {
		return false
	}
	h.mu.Lock()
	ch, ok := h.pending[id]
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

// GetHITLHub returns the HITLHub from the app bus.
func GetHITLHub(app *core.App) *HITLHub {
	if app == nil {
		return nil
	}
	h, _ := app.GetItem[*HITLHub](busNamespace, busHITL)
	return h
}

// RegisterHITL registers or replaces a HITL-gated script binding on the app's
// HITLHub and Registry. If Install has not been called yet, it seeds the hub
// (and leaves Registry wiring to direct callers using the hub).
func RegisterHITL(app *core.App, b HITLBinding) error {
	if app == nil {
		return errors.New("app is nil")
	}
	hub := GetHITLHub(app)
	if hub == nil {
		hub = NewHITLHub()
		app.SetItem(hub, busNamespace, busHITL)
	}
	reg, _ := app.GetItem[*Registry](busNamespace, busRegistry)
	return hub.Register(reg, b)
}

// ListHITLBindings returns all registered HITL bindings from the app's HITLHub.
func ListHITLBindings(app *core.App) []HITLBinding {
	return GetHITLHub(app).List()
}
