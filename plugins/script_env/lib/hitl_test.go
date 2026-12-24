package lib

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

func testHITLFormat(htmlStr string) HITLFormatterFunc {
	return func(context.Context, *core.App, []any) (templ.Component, error) {
		return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, htmlStr)
			return err
		}), nil
	}
}

func TestHITLRegisterRequiresFormat(t *testing.T) {
	app := &core.App{}
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	noop := func(context.Context, *core.App, *int64, []any) (any, error) { return "ok", nil }
	if err := RegisterHITL(app, HITLBinding{Name: "missing_fmt", Run: noop}); err == nil || !strings.Contains(err.Error(), "Format") {
		t.Fatalf("expected Format required error, got %v", err)
	}
}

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
	fmtFn := testHITLFormat("<div>confirm</div>")
	if err := regHITL(HITLBinding{Name: "op_a", Doc: "op_a({ id }) // requires human approval", Format: fmtFn, Run: noop}); err != nil {
		t.Fatal(err)
	}
	if err := regHITL(HITLBinding{Name: "op_b", Doc: "op_b({ id })", Format: fmtFn, Run: noop}); err != nil {
		t.Fatal(err)
	}
	if err := regHITL(HITLBinding{Name: "op_c", Doc: "", Format: fmtFn, Run: noop}); err != nil {
		t.Fatal(err)
	}
	if err := regHITL(HITLBinding{Name: "op_a", Doc: "op_a({ id }) // requires human approval (v2)", Format: fmtFn, Run: noop}); err != nil {
		t.Fatal(err)
	}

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
	if err := RegisterHITL(app, HITLBinding{
		Name:   "danger",
		Doc:    "danger()",
		Format: testHITLFormat("<div>danger</div>"),
		Run:    func(context.Context, *core.App, *int64, []any) (any, error) { return true, nil },
	}); err != nil {
		t.Fatal(err)
	}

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
	var createdHTML string
	var createErr error

	setHooks(HITLHooks{
		ExtractUserID: func(ctx context.Context) int64 {
			id, _ := ctx.Value(ctxKey{}).(int64)
			return id
		},
		OnCreate: func(_ context.Context, req HITLRequest) error {
			mu.Lock()
			createdUserID = req.UserID
			createdHTML = req.HTML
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
	if err := RegisterHITL(app, HITLBinding{
		Name:   "delete_item",
		Doc:    "delete_item({ id }) -> { deleted, id }",
		Format: testHITLFormat("<div>Delete item</div>"),
		Run: func(_ context.Context, _ *core.App, _ *int64, args []any) (any, error) {
			called++
			obj := args[0].(map[string]any)
			return map[string]any{"deleted": true, "id": obj["id"]}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Formatter failure must fail closed without prompting or running.
	if err := RegisterHITL(app, HITLBinding{
		Name: "bad_fmt",
		Doc:  "bad_fmt()",
		Format: func(context.Context, *core.App, []any) (templ.Component, error) {
			return nil, errors.New("bad preview")
		},
		Run: func(context.Context, *core.App, *int64, []any) (any, error) {
			called++
			return nil, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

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
	if reqEv.Type != "hitl_request" || reqEv.BindingName != "delete_item" || reqEv.UserID != 99 || reqEv.SessionID != 42 || reqEv.HTML != "<div>Delete item</div>" {
		t.Fatalf("unexpected hitl_request: %+v", reqEv)
	}
	if !resolveFn(reqEv.ID, true) {
		t.Fatal("resolve_hitl returned false")
	}
	resEv := <-events
	if resEv.Type != "hitl_resolved" || resEv.BindingName != "delete_item" || !resEv.Approved || resEv.HTML != "<div>Delete item</div>" || len(resEv.Args) != 1 {
		t.Fatalf("unexpected hitl_resolved: %+v", resEv)
	}
	resultEv := <-events
	if resultEv.Type != "hitl_result" || resultEv.ID != resEv.ID || resultEv.BindingName != "delete_item" || !resultEv.Approved || resultEv.Error != "" {
		t.Fatalf("unexpected hitl_result: %+v", resultEv)
	}
	if rm, ok := resultEv.Result.(map[string]any); !ok || rm["deleted"] != true || rm["id"] != int64(5) {
		t.Fatalf("unexpected hitl_result payload: %#v", resultEv.Result)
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
	if createdUserID != 99 || createdHTML != "<div>Delete item</div>" || !reflect.DeepEqual(statuses, []string{"approved"}) {
		mu.Unlock()
		t.Fatalf("userID=%d html=%q statuses=%v", createdUserID, createdHTML, statuses)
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

	// 4. Format failure aborts (fail closed)
	if _, err := runFn(ctx, app, &sid, `return lariv.bad_fmt()`); err == nil || !strings.Contains(err.Error(), "bad preview") {
		t.Fatalf("expected format error, got %v", err)
	}
	if called != 1 {
		t.Fatalf("failed format must not run binding, called=%d", called)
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
	if err := RegisterHITL(app, HITLBinding{
		Name:   "slow_op",
		Doc:    "slow_op()",
		Format: testHITLFormat("<div>slow</div>"),
		Run:    func(context.Context, *core.App, *int64, []any) (any, error) { return "ran", nil },
	}); err != nil {
		t.Fatal(err)
	}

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
			if err := RegisterHITL(app, HITLBinding{
				Name:   "op",
				Doc:    "op()",
				Format: testHITLFormat("<div>op</div>"),
				Run:    func(context.Context, *core.App, *int64, []any) (any, error) { return "ok", nil },
			}); err != nil {
				t.Errorf("RegisterHITL: %v", err)
			}
			_ = ListHITLBindings(app)
		}()
		go func() {
			defer wg.Done()
			approved, err := hub.RequestApproval(context.Background(), int64(i+1), 1, "op", "<div>op</div>", nil)
			if err != nil || !approved {
				t.Errorf("approved=%v err=%v", approved, err)
			}
		}()
	}
	wg.Wait()
}
