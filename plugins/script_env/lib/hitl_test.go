package lib

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
)

func TestHITLRegisterOrderAndDocDedup(t *testing.T) {
	app := &core.App{}
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	regHITL, ok := app.GetItem[RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		t.Fatal("register_hitl service missing")
	}

	noop := func(context.Context, *core.App, *int64, []any) (any, error) { return "ok", nil }
	regHITL(HITLBinding{Name: "op_a", Doc: "op_a({ id }) // requires human approval", Run: noop})
	regHITL(HITLBinding{Name: "op_b", Doc: "op_b({ id })", Run: noop})
	regHITL(HITLBinding{Name: "op_c", Doc: "", Run: noop})
	regHITL(HITLBinding{Name: "op_a", Doc: "op_a({ id }) // requires human approval (v2)", Run: noop})

	hitls := ListHITLBindings(app)
	var gotNames []string
	for _, h := range hitls {
		gotNames = append(gotNames, h.Name)
	}
	if !reflect.DeepEqual(gotNames, []string{"op_a", "op_b", "op_c"}) {
		t.Fatalf("hitl order = %v, want [op_a op_b op_c]", gotNames)
	}

	docsFn, _ := app.GetItem[func() []string]("script_env", "services", "binding_docs")
	docs := docsFn()
	if len(docs) != 3 {
		t.Fatalf("docs len = %d, got %v", len(docs), docs)
	}
	if strings.Count(strings.ToLower(docs[0]), "requires human approval") != 1 || !strings.Contains(docs[0], "(v2)") {
		t.Fatalf("unexpected op_a doc: %q", docs[0])
	}
	if docs[1] != "op_b({ id }) (requires human approval)" {
		t.Fatalf("unexpected op_b doc: %q", docs[1])
	}
	if docs[2] != "op_c (requires human approval)" {
		t.Fatalf("unexpected op_c doc: %q", docs[2])
	}
}

func TestHITLSessionAndHandlerGuards(t *testing.T) {
	app := &core.App{}
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	runFn, _ := app.GetItem[RunFunc]("script_env", "services", "run")
	RegisterHITL(app, HITLBinding{
		Name: "danger",
		Doc:  "danger()",
		Run:  func(context.Context, *core.App, *int64, []any) (any, error) { return true, nil },
	})

	if _, err := runFn(context.Background(), app, nil, `return lariv.danger()`); err == nil || !strings.Contains(err.Error(), "interactive chat session") {
		t.Fatalf("expected interactive session error, got %v", err)
	}

	zero := int64(0)
	if _, err := runFn(context.Background(), app, &zero, `return lariv.danger()`); err == nil || !strings.Contains(err.Error(), "interactive chat session") {
		t.Fatalf("expected interactive session error for 0, got %v", err)
	}

	sid := int64(7)
	if _, err := runFn(context.Background(), app, &sid, `return lariv.danger()`); err == nil || !strings.Contains(err.Error(), "approval handler") {
		t.Fatalf("expected missing approval handler error, got %v", err)
	}
}

func TestHITLApproveDenyAndPersistFailClosed(t *testing.T) {
	app := &core.App{}
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	setHooks, _ := app.GetItem[SetHITLHooksFunc]("script_env", "services", "set_hitl_hooks")
	resolveFn, _ := app.GetItem[ResolveHITLFunc]("script_env", "services", "resolve_hitl")
	runFn, _ := app.GetItem[RunFunc]("script_env", "services", "run")

	type ctxKey struct{}
	events := make(chan HITLEvent, 8)
	var mu sync.Mutex
	var statuses []string
	var createdUserID int64
	var createErr error

	setHooks(HITLHooks{
		ExtractUserID: func(ctx context.Context) int64 {
			id, _ := ctx.Value(ctxKey{}).(int64)
			return id
		},
		OnCreate: func(_ context.Context, req HITLRequest) error {
			mu.Lock()
			createdUserID = req.UserID
			err := createErr
			mu.Unlock()
			return err
		},
		OnStatus: func(_ context.Context, req HITLRequest) {
			mu.Lock()
			statuses = append(statuses, req.Status)
			mu.Unlock()
		},
		OnEvent: func(ev HITLEvent) {
			events <- ev
		},
	})

	called := 0
	RegisterHITL(app, HITLBinding{
		Name: "delete_item",
		Doc:  "delete_item({ id }) -> { deleted, id }",
		Run: func(_ context.Context, _ *core.App, _ *int64, args []any) (any, error) {
			called++
			obj := args[0].(map[string]any)
			return map[string]any{"deleted": true, "id": obj["id"]}, nil
		},
	})

	sid := int64(42)
	ctx := context.WithValue(context.Background(), ctxKey{}, int64(99))

	// 1. Approve flow
	done := make(chan any, 1)
	errCh := make(chan error, 1)
	go func() {
		out, err := runFn(ctx, app, &sid, `return lariv.delete_item({ id = 5 })`)
		done <- out
		errCh <- err
	}()

	reqEv := <-events
	if reqEv.Type != "hitl_request" || reqEv.BindingName != "delete_item" || reqEv.UserID != 99 || reqEv.SessionID != 42 {
		t.Fatalf("unexpected hitl_request: %+v", reqEv)
	}
	if !resolveFn(reqEv.ID, true) {
		t.Fatal("resolve_hitl returned false")
	}
	resEv := <-events
	if resEv.Type != "hitl_resolved" || resEv.BindingName != "delete_item" || !resEv.Approved {
		t.Fatalf("unexpected hitl_resolved: %+v", resEv)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("unexpected run error: %v", err)
	}
	if out := (<-done).(map[string]any); out["deleted"] != true || out["id"] != int64(5) {
		t.Fatalf("unexpected result: %v", out)
	}
	if called != 1 {
		t.Fatalf("expected binding called once, got %d", called)
	}
	mu.Lock()
	if createdUserID != 99 || !reflect.DeepEqual(statuses, []string{"approved"}) {
		mu.Unlock()
		t.Fatalf("userID=%d statuses=%v", createdUserID, statuses)
	}
	mu.Unlock()

	// 2. Deny flow
	go func() {
		out, err := runFn(ctx, app, &sid, `return lariv.delete_item({ id = 6 })`)
		done <- out
		errCh <- err
	}()
	reqEv = <-events
	if !resolveFn(reqEv.ID, false) {
		t.Fatal("resolve_hitl deny returned false")
	}
	resEv = <-events
	if resEv.Type != "hitl_resolved" || resEv.BindingName != "delete_item" || resEv.Approved {
		t.Fatalf("unexpected deny hitl_resolved: %+v", resEv)
	}
	<-done
	if err := <-errCh; err == nil || !strings.Contains(err.Error(), "denied by user") {
		t.Fatalf("expected denied error, got %v", err)
	}
	if called != 1 {
		t.Fatalf("denied binding must not run, called=%d", called)
	}

	// 3. OnCreate failure aborts (fail closed)
	mu.Lock()
	createErr = errors.New("db down")
	mu.Unlock()
	if _, err := runFn(ctx, app, &sid, `return lariv.delete_item({ id = 7 })`); err == nil || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("expected persist error, got %v", err)
	}
	if called != 1 {
		t.Fatalf("failed persist must not run binding, called=%d", called)
	}
}

func TestHITLCancellationNotSwallowedByPCall(t *testing.T) {
	app := &core.App{}
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	hub := GetHITLHub(app)
	runFn, _ := app.GetItem[RunFunc]("script_env", "services", "run")

	expiredCh := make(chan struct {
		status string
		ctxErr error
	}, 1)
	started := make(chan struct{}, 1)
	hub.SetHooks(HITLHooks{
		OnStatus: func(ctx context.Context, req HITLRequest) {
			expiredCh <- struct {
				status string
				ctxErr error
			}{req.Status, ctx.Err()}
		},
		OnEvent: func(ev HITLEvent) {
			if ev.Type == "hitl_request" {
				started <- struct{}{}
			}
		},
	})
	RegisterHITL(app, HITLBinding{
		Name: "slow_op",
		Doc:  "slow_op()",
		Run:  func(context.Context, *core.App, *int64, []any) (any, error) { return "ran", nil },
	})

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	sid := int64(11)
	go func() {
		_, err := runFn(ctx, app, &sid, `local ok, e = pcall(lariv.slow_op); return { ok = ok, e = e }`)
		errCh <- err
	}()

	<-started
	cancel()

	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "cancelled") {
			t.Fatalf("expected cancellation error escaping pcall, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cancelled HITL request")
	}

	exp := <-expiredCh
	if exp.status != "expired" || exp.ctxErr != nil {
		t.Fatalf("expected expired status with live context, got %+v", exp)
	}
}

func TestHITLConcurrentAccess(t *testing.T) {
	app := &core.App{}
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	hub := GetHITLHub(app)
	hub.SetHooks(HITLHooks{
		OnEvent: func(ev HITLEvent) {
			if ev.Type == "hitl_request" {
				go hub.ResolveApproval(ev.ID, true)
			}
		},
	})
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			RegisterHITL(app, HITLBinding{
				Name: "op",
				Doc:  "op()",
				Run:  func(context.Context, *core.App, *int64, []any) (any, error) { return "ok", nil },
			})
			_ = ListHITLBindings(app)
		}()
		go func() {
			defer wg.Done()
			approved, err := hub.RequestApproval(context.Background(), int64(i+1), 1, "op", nil)
			if err != nil || !approved {
				t.Errorf("approved=%v err=%v", approved, err)
			}
		}()
	}
	wg.Wait()
}
