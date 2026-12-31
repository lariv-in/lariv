package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestContextUsageAndFormat(t *testing.T) {
	if got := FormatTokenCount(0); got != "0" {
		t.Fatalf("got %q", got)
	}
	if got := FormatTokenCount(1240); got != "1.2k" {
		t.Fatalf("got %q", got)
	}
	if got := FormatTokenCount(12450); got != "12k" {
		t.Fatalf("got %q", got)
	}
	if got := FormatTokenCount(2000000); got != "2M" {
		t.Fatalf("got %q", got)
	}

	low := NewContextUsageView(100, 1000)
	if low.Percent() != 10 || low.ProgressClass() != "progress-success" {
		t.Fatalf("unexpected low: %+v", low)
	}
	high := NewContextUsageView(950, 1000)
	if high.Percent() != 95 || high.ProgressClass() != "progress-error" {
		t.Fatalf("unexpected high: %+v", high)
	}
	if !NewContextUsageView(800, 1000).AtOrOverThreshold(80) {
		t.Fatal("expected threshold match")
	}

	payload := ContextUsagePayload(42, 750_000, 1_000_000)
	if payload["session_id"] != int64(42) || payload["used"] != "750k" || payload["max"] != "1M" || payload["percent"] != 75 || payload["class"] != "progress-warning" {
		t.Fatalf("unexpected ContextUsagePayload: %+v", payload)
	}
	cu := contextUsageFromPayload(payload)
	if cu == nil || cu.Used != "750k" || cu.Max != "1M" || cu.Percent != 75 || cu.Class != "progress-warning" {
		t.Fatalf("unexpected contextUsageFromPayload: %+v", cu)
	}
}

func TestSessionChatStreamAndParseInput(t *testing.T) {
	m, err := webcomponents.ParseChatInput([]byte(`{"body":{"message":" hi ","files":[3,4]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Message != "hi" || len(m.Files) != 2 {
		t.Fatalf("unexpected parsed input: %+v", m)
	}

	hub := NewTurnHub()
	chat := NewSessionChat(nil, nil, hub, usersLib.Actor{UserID: 1}, 42)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gotCh := make(chan webcomponents.ChatMessage, 8)
	go func() {
		for msg, err := range chat.Stream(ctx) {
			if err != nil {
				return
			}
			gotCh <- msg
		}
	}()

	// Wait briefly for subscription to register, then broadcast events.
	time.Sleep(20 * time.Millisecond)
	hub.Broadcast(42, TurnStreamMsg{Type: "thought_delta", Payload: map[string]any{"delta": "*thinking*"}})
	hub.Broadcast(42, TurnStreamMsg{Type: "text_delta", Payload: map[string]any{"delta": "**hello**"}})
	hub.Broadcast(42, TurnStreamMsg{Type: "turn_done", Payload: map[string]any{}})

	var msgs []webcomponents.ChatMessage
	deadline := time.After(time.Second)
	for {
		select {
		case msg := <-gotCh:
			msgs = append(msgs, msg)
			if msg.Type == "turn_done" {
				goto done
			}
		case <-deadline:
			t.Fatalf("timed out waiting for turn_done, got %+v", msgs)
		}
	}
done:
	var gotThought, gotText bool
	for _, msg := range msgs {
		if msg.Type == "thought" && strings.Contains(msg.HTML, "<em>thinking</em>") {
			gotThought = true
		}
		if msg.Type == "text" && strings.Contains(msg.HTML, "<strong>hello</strong>") {
			gotText = true
		}
	}
	if !gotThought || !gotText {
		t.Fatalf("expected thought and text messages, got %+v", msgs)
	}
}

func TestRoutesAndMarkup(t *testing.T) {
	app := newTestApp(t)
	mux := mountRoutes(t, app)

	// Non-superuser cannot access preferences or usage.
	req := httptest.NewRequest(http.MethodGet, routeHref(app, namePreferences), nil)
	req.Header.Set("X-Test-User", "2:admin:0")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on prefs for non-superuser, got %d", rec.Code)
	}

	// Non-admin non-superuser cannot create skills.
	req = httptest.NewRequest(http.MethodGet, routeHref(app, nameSkillCreateGet), nil)
	req.Header.Set("X-Test-User", "3:member:0")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on skill create for member, got %d", rec.Code)
	}

	// Modal GET wraps in <lariv-modal>; POST 422 does not.
	req = httptest.NewRequest(http.MethodGet, httplib.PartialPath(routeHref(app, nameSkillCreateGet)), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<lariv-modal") {
		t.Fatalf("expected 200 with <lariv-modal>, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, routeHref(app, nameSkillCreatePost), strings.NewReader("name="))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<lariv-modal") {
		t.Fatal("422 re-render must not wrap in <lariv-modal>")
	}
	if strings.Contains(rec.Body.String(), "<svg") {
		t.Fatal("rendered HTML must not contain inline <svg>")
	}
}

func TestToolRegistryAndScriptEnv(t *testing.T) {
	app := newTestApp(t)
	if _, ok := GetTool(app, "run_script"); !ok {
		t.Fatal("run_script not registered")
	}
	if _, ok := GetTool(app, "read_vnode"); ok {
		t.Fatal("read_vnode should be in script_env, not top-level tools")
	}

	def, _ := GetTool(app, "run_script")
	res, err := def.Execute(context.Background(), app, ToolContext{UserID: 1}, json.RawMessage(`{"source":"return 2 + 3"}`))
	if err != nil {
		t.Fatalf("run_script failed: %v", err)
	}
	m, ok := res.(map[string]any)
	if !ok || m["result"] != int64(5) && m["result"] != float64(5) {
		t.Fatalf("unexpected run_script result: %#v", res)
	}

	listDef, _ := GetTool(app, "list_script_env")
	lres, err := listDef.Execute(context.Background(), app, ToolContext{UserID: 1}, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("list_script_env failed: %v", err)
	}
	lm := lres.(map[string]any)
	names := lm["names"].([]string)
	want := map[string]bool{
		"lariv.read_vnode":              false,
		"lariv.create_vnode":            false,
		"lariv.edit_vnode":              false,
		"lariv.attach_vnode_to_context": false,
	}
	for _, n := range names {
		if _, ok := want[n]; ok {
			want[n] = true
		}
	}
	for k, ok := range want {
		if !ok {
			t.Fatalf("expected %s in script_env names: %v", k, names)
		}
	}
	docs := lm["docs"].([]string)
	foundDoc := false
	for _, d := range docs {
		if strings.HasPrefix(d, "lariv.read_vnode(") {
			foundDoc = true
			break
		}
	}
	if !foundDoc {
		t.Fatalf("expected lariv.read_vnode( in script_env docs: %v", docs)
	}

	getDef, _ := GetTool(app, "get_script_env")
	for _, query := range []string{"read_vnode", "lariv.read_vnode"} {
		gres, err := getDef.Execute(context.Background(), app, ToolContext{UserID: 1}, json.RawMessage(`{"name":"`+query+`"}`))
		if err != nil {
			t.Fatalf("get_script_env(%q) failed: %v", query, err)
		}
		gm := gres.(map[string]any)
		if gm["name"] != "lariv.read_vnode" {
			t.Fatalf("get_script_env(%q) name = %v, want lariv.read_vnode", query, gm["name"])
		}
		if doc, _ := gm["doc"].(string); !strings.HasPrefix(doc, "lariv.read_vnode(") {
			t.Fatalf("get_script_env(%q) doc = %q, want prefix lariv.read_vnode(", query, doc)
		}
	}

	regCtx, _ := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	var gotUserID int64
	regCtx("probe_user", "probe_user() -> int", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
			if u, ok := usersLib.CurrentUser(c.Context); ok {
				gotUserID = u.ID
			}
			return gotUserID, nil
		})
	})
	if _, err := def.Execute(context.Background(), app, ToolContext{UserID: 42, Role: "admin"}, json.RawMessage(`{"source":"return lariv.probe_user()"}`)); err != nil {
		t.Fatalf("probe_user failed: %v", err)
	}
	if gotUserID != 42 {
		t.Fatalf("run_script did not propagate actor context: got user_id=%d, want 42", gotUserID)
	}
}

func TestHITLIntegrationViaScriptEnvAndSessionChat(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatal(err)
	}
	hub := NewTurnHub()
	app.SetItem(hub, busNamespace, busTurnHub)
	installHITLHooks(app, hub)
	installBuiltinTools(app)

	// Register HITL binding AFTER llm_assistant installs its hooks (simulating companion *_script_env plugins).
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		t.Fatal("script_env.services.register_hitl missing")
	}
	if err := regHITL(scriptenv.HITLBinding{
		Name: "dangerous_op",
		Doc:  "dangerous_op(x) -> string  // requires human approval",
		Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
			return templ.Raw("<div>Run dangerous_op</div>"), nil
		},
		Run: func(_ context.Context, _ *core.App, _ *int64, args []any) (any, error) {
			return "ran:" + args[0].(string), nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	listDef, _ := GetTool(app, "list_script_env")
	listRes, err := listDef.Execute(context.Background(), app, ToolContext{}, nil)
	if err != nil {
		t.Fatalf("list_script_env: %v", err)
	}
	foundName := false
	for _, n := range listRes.(map[string]any)["names"].([]string) {
		if n == "lariv.dangerous_op" {
			foundName = true
		}
	}
	if !foundName {
		t.Fatalf("expected lariv.dangerous_op in list_script_env: %v", listRes)
	}

	getDef, _ := GetTool(app, "get_script_env")
	getRes, err := getDef.Execute(context.Background(), app, ToolContext{}, json.RawMessage(`{"name":"dangerous_op"}`))
	if err != nil {
		t.Fatalf("get_script_env: %v", err)
	}
	if doc := getRes.(map[string]any)["doc"].(string); strings.Count(strings.ToLower(doc), "requires human approval") != 1 {
		t.Fatalf("unexpected doc (duplicate suffix?): %q", doc)
	}

	ch, unsub := hub.Subscribe(99)
	defer unsub()

	runDef, _ := GetTool(app, "run_script")
	done := make(chan any, 1)
	errCh := make(chan error, 1)
	go func() {
		res, err := runDef.Execute(context.Background(), app, ToolContext{
			SessionID: 99,
			UserID:    42,
			Role:      "admin",
		}, json.RawMessage(`{"source":"return lariv.dangerous_op('x')"}`))
		done <- res
		errCh <- err
	}()

	msg := <-ch
	if msg.Type != "hitl_request" {
		t.Fatalf("expected hitl_request, got %s", msg.Type)
	}
	payload := msg.Payload.(map[string]any)
	id := payload["id"].(string)
	if payload["binding_name"] != "dangerous_op" || payload["html"] != "<div>Run dangerous_op</div>" {
		t.Fatalf("expected binding_name=dangerous_op and html, got %v", payload)
	}

	chat := NewSessionChat(app, nil, hub, usersLib.Actor{UserID: 42, Role: "admin"}, 99)
	if err := chat.Send(context.Background(), webcomponents.ChatInput{HITLID: id, HITLApprove: true}); err != nil {
		t.Fatalf("SessionChat.Send approve: %v", err)
	}

	resolvedMsg := <-ch
	if resolvedMsg.Type != "hitl_resolved" {
		t.Fatalf("expected hitl_resolved, got %s", resolvedMsg.Type)
	}
	resPayload := resolvedMsg.Payload.(map[string]any)
	if resPayload["binding_name"] != "dangerous_op" || resPayload["approved"] != true || resPayload["pending"] != true || resPayload["html"] != "<div>Run dangerous_op</div>" {
		t.Fatalf("unexpected hitl_resolved payload: %v", resPayload)
	}

	resultMsg := <-ch
	if resultMsg.Type != "hitl_result" {
		t.Fatalf("expected hitl_result, got %s", resultMsg.Type)
	}
	resultPayload := resultMsg.Payload.(map[string]any)
	if resultPayload["binding_name"] != "dangerous_op" || resultPayload["pending"] != false || resultPayload["result"] != "ran:x" || resultPayload["html"] != "<div>Run dangerous_op</div>" {
		t.Fatalf("unexpected hitl_result payload: %v", resultPayload)
	}

	if err := <-errCh; err != nil {
		t.Fatalf("run_script error: %v", err)
	}
	out := (<-done).(map[string]any)
	if out["result"] != "ran:x" {
		t.Fatalf("unexpected result: %v", out)
	}
}

func TestHITLReplayOnReconnectAndClearOnResolveOrExpire(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatal(err)
	}
	hub := NewTurnHub()
	app.SetItem(hub, busNamespace, busTurnHub)
	installHITLHooks(app, hub)
	installBuiltinTools(app)

	regHITL, _ := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if err := regHITL(scriptenv.HITLBinding{
		Name: "delete_quotation",
		Doc:  "delete_quotation({ id }) -> { deleted, id } // requires human approval",
		Format: func(_ context.Context, _ *core.App, args []any) (templ.Component, error) {
			return templ.Raw("<div>Delete quotation</div>"), nil
		},
		Run: func(_ context.Context, _ *core.App, _ *int64, args []any) (any, error) {
			return map[string]any{"deleted": true, "id": args[0].(map[string]any)["id"]}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	const sessionID = int64(77)
	initialCh, unsubInitial := hub.Subscribe(sessionID)

	runDef, _ := GetTool(app, "run_script")
	done := make(chan error, 1)
	go func() {
		_, err := runDef.Execute(context.Background(), app, ToolContext{
			SessionID: sessionID,
			UserID:    1,
			Role:      "admin",
		}, json.RawMessage(`{"source":"return lariv.delete_quotation({ id = 5 })"}`))
		done <- err
	}()

	reqMsg := <-initialCh
	if reqMsg.Type != "hitl_request" {
		t.Fatalf("expected hitl_request, got %s", reqMsg.Type)
	}
	unsubInitial() // Simulate page refresh closing the original WebSocket.

	// Reconnecting client should immediately receive the pending hitl_request.
	chat := NewSessionChat(app, nil, hub, usersLib.Actor{UserID: 1, Role: "admin"}, sessionID)
	streamCtx, cancelStream := context.WithCancel(context.Background())
	defer cancelStream()

	got := make(chan webcomponents.ChatMessage, 4)
	go func() {
		for msg, err := range chat.Stream(streamCtx) {
			if err != nil {
				t.Errorf("Stream error: %v", err)
				return
			}
			got <- msg
		}
	}()

	replayed := <-got
	if replayed.Type != "hitl_request" || replayed.HITLRequest == nil {
		t.Fatalf("expected replayed hitl_request, got %+v", replayed)
	}
	if replayed.HITLRequest.BindingName != "delete_quotation" || replayed.HITLRequest.HTML != "<div>Delete quotation</div>" {
		t.Fatalf("unexpected replayed HITLRequest: %+v", replayed.HITLRequest)
	}

	if err := chat.Send(context.Background(), webcomponents.ChatInput{
		HITLID:      replayed.HITLRequest.ID,
		HITLApprove: true,
	}); err != nil {
		t.Fatalf("Send approve: %v", err)
	}

	resolved := <-got
	if resolved.Type != "hitl_resolved" || resolved.HITLResolved == nil || !resolved.HITLResolved.Approved || !resolved.HITLResolved.Pending {
		t.Fatalf("expected pending approved hitl_resolved, got %+v", resolved)
	}
	completed := <-got
	if completed.Type != "hitl_resolved" || completed.HITLResolved == nil || !completed.HITLResolved.Approved || completed.HITLResolved.Pending || completed.HITLResolved.HTML != "<div>Delete quotation</div>" {
		t.Fatalf("expected completed hitl_resolved, got %+v", completed)
	}
	if rm, ok := completed.HITLResolved.Result.(map[string]any); !ok || rm["deleted"] != true || rm["id"] != int64(5) {
		t.Fatalf("unexpected completed HITL result: %#v", completed.HITLResolved.Result)
	}
	if err := <-done; err != nil {
		t.Fatalf("run_script error: %v", err)
	}
	cancelStream()

	// After resolution, a fresh subscribe should see no pending HITL requests.
	_, pendingAfterResolve, unsubAfter := hub.SubscribeWithPending(sessionID)
	unsubAfter()
	if len(pendingAfterResolve) != 0 {
		t.Fatalf("expected 0 pending HITL after resolve, got %d", len(pendingAfterResolve))
	}

	// Cancelling a pending HITL request should clear it via OnStatus("expired").
	expireCtx, cancelExpire := context.WithCancel(context.Background())
	waitCh, unsubWait := hub.Subscribe(sessionID)
	expireDone := make(chan error, 1)
	go func() {
		_, err := runDef.Execute(expireCtx, app, ToolContext{
			SessionID: sessionID,
			UserID:    1,
			Role:      "admin",
		}, json.RawMessage(`{"source":"return lariv.delete_quotation({ id = 9 })"}`))
		expireDone <- err
	}()
	if msg := <-waitCh; msg.Type != "hitl_request" {
		t.Fatalf("expected hitl_request before expire, got %s", msg.Type)
	}
	unsubWait()
	cancelExpire()
	if err := <-expireDone; err == nil {
		t.Fatal("expected error from canceled HITL request")
	}

	_, pendingAfterExpire, unsubExpire := hub.SubscribeWithPending(sessionID)
	unsubExpire()
	if len(pendingAfterExpire) != 0 {
		t.Fatalf("expected 0 pending HITL after expire, got %d", len(pendingAfterExpire))
	}
}

func TestToChatMessageViewsMarkdownAndSkipHTML(t *testing.T) {
	raw := []MessageWithParts{
		{
			Message: SessionMessage{ID: 1, Role: "assistant"},
			Parts: []SessionMessagePart{
				{
					Kind:    PartKindText,
					Thought: true,
					Text:    &PartText{Text: "internal *thinking*"},
				},
				{
					Kind: PartKindText,
					Text: &PartText{Text: "# Heading\n\n**bold** ~~strike~~ 2^10^\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1))"},
				},
				{
					Kind:       PartKindInlineData,
					InlineData: &PartInlineData{DisplayName: "notes.txt", MimeType: "text/plain"},
				},
				{
					Kind:     PartKindFileData,
					FileData: &PartFileData{DisplayName: "report.pdf", FileURI: "https://example/files/1", MimeType: "application/pdf"},
				},
				{
					Kind: PartKindFunctionCall,
					FunctionCall: &PartFunctionCall{
						FunctionCallID: "call-1",
						Name:           "run_script",
						Args:           map[string]any{"source": "return 1"},
					},
				},
				{
					Kind: PartKindFunctionResponse,
					FunctionResponse: &PartFunctionResponse{
						FunctionResponseID: "call-1",
						Name:               "run_script",
						Response:           json.RawMessage(`{"result":1}`),
					},
				},
			},
		},
	}
	views := toChatMessageViews(context.Background(), nil, raw)
	if len(views) != 1 {
		t.Fatalf("expected 1 view, got %d", len(views))
	}
	got := views[0].Text
	if !strings.Contains(got, "<h1 id=\"heading\">Heading</h1>") {
		t.Fatalf("expected heading with auto id, got %q", got)
	}
	if !strings.Contains(got, "<strong>bold</strong>") || !strings.Contains(got, "<del>strike</del>") || !strings.Contains(got, "<sup>10</sup>") {
		t.Fatalf("expected markdown formatting, got %q", got)
	}
	if strings.Contains(got, "<script") || strings.Contains(got, "alert(1)") && strings.Contains(got, "javascript:") {
		t.Fatalf("expected XSS payloads to be stripped, got %q", got)
	}
	if !strings.Contains(views[0].Thought, "<em>thinking</em>") {
		t.Fatalf("expected thought markdown, got %q", views[0].Thought)
	}
	if len(views[0].Files) != 2 || views[0].Files[0] != "notes.txt" || views[0].Files[1] != "report.pdf" {
		t.Fatalf("unexpected files: %#v", views[0].Files)
	}
	if len(views[0].Tools) != 2 || views[0].Tools[0].Kind != "call" || views[0].Tools[1].Kind != "response" {
		t.Fatalf("unexpected tools: %#v", views[0].Tools)
	}
}

func TestClassifyPartKind(t *testing.T) {
	cases := []struct {
		part SessionMessagePart
		want PartKind
	}{
		{SessionMessagePart{Text: &PartText{Text: "hi"}}, PartKindText},
		{SessionMessagePart{Thought: true}, PartKindText},
		{SessionMessagePart{InlineData: &PartInlineData{MimeType: "text/plain"}}, PartKindInlineData},
		{SessionMessagePart{FileData: &PartFileData{FileURI: "uri"}}, PartKindFileData},
		{SessionMessagePart{FunctionCall: &PartFunctionCall{Name: "fn"}}, PartKindFunctionCall},
		{SessionMessagePart{FunctionResponse: &PartFunctionResponse{Name: "fn"}}, PartKindFunctionResponse},
		{SessionMessagePart{ExecutableCode: &PartExecutableCode{Code: "x=1"}}, PartKindExecutableCode},
		{SessionMessagePart{CodeExecutionResult: &PartCodeExecutionResult{Outcome: "OUTCOME_OK"}}, PartKindCodeExecutionResult},
		{SessionMessagePart{ToolCall: &PartToolCall{ToolType: "search"}}, PartKindToolCall},
		{SessionMessagePart{ToolResponse: &PartToolResponse{ToolType: "search"}}, PartKindToolResponse},
		{SessionMessagePart{MediaResolution: &PartMediaResolution{Level: "MEDIA_RESOLUTION_HIGH"}}, PartKindMediaResolution},
	}
	for _, tc := range cases {
		got, err := ClassifyPartKind(tc.part)
		if err != nil || got != tc.want {
			t.Fatalf("ClassifyPartKind(%+v) = (%q, %v), want %q", tc.part, got, err, tc.want)
		}
	}
	if _, err := ClassifyPartKind(SessionMessagePart{}); err == nil {
		t.Fatal("expected error for empty part")
	}
}

func TestDummyGeminiAPIKeyConfigIsolation(t *testing.T) {
	app := newTestApp(t)
	cfg := GetConfig(app)
	cfg.DummyGeminiAPIKey = "dummy-models-only-key"

	// When preferences API key is unset, model listing falls back to dummy key,
	// while ResolveAPIKey remains empty (no LLM call routed to dummy key).
	if got := ResolveDummyAPIKey(app, Preferences{}); got != "dummy-models-only-key" {
		t.Fatalf("expected dummy key fallback, got %q", got)
	}
	if got := ResolveAPIKey(Preferences{}); got != "" {
		t.Fatalf("expected empty inference key when preferences unset, got %q", got)
	}

	// Once preferences API key is set, both model listing and inference use it.
	prefs := Preferences{APIKey: "real-inference-key"}
	if got := ResolveDummyAPIKey(app, prefs); got != "real-inference-key" {
		t.Fatalf("expected preferences key to take precedence, got %q", got)
	}
	if got := ResolveAPIKey(prefs); got != "real-inference-key" {
		t.Fatalf("expected real inference key, got %q", got)
	}
}

func TestArgumentsDeltaConcatenation(t *testing.T) {
	var b strings.Builder
	chunk1 := `{"source":`
	chunk2 := `"return 1 + 1"}`
	b.WriteString(chunk1)
	b.WriteString(chunk2)

	args := map[string]any{}
	if err := json.Unmarshal([]byte(b.String()), &args); err != nil {
		t.Fatalf("unmarshal concatenated args: %v", err)
	}
	if args["source"] != "return 1 + 1" {
		t.Fatalf("unexpected source arg: %#v", args)
	}
}

func TestToolCustomFormatters(t *testing.T) {
	app := newTestApp(t)
	RegisterTool(app, ToolDefinition{
		Name: "pretty_tool",
		Execute: func(_ context.Context, _ *core.App, _ ToolContext, _ json.RawMessage) (any, error) {
			return nil, nil
		},
		FormatArgs: func(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
			var p struct {
				Query string `json:"query"`
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
				_, err := io.WriteString(w, `<span class="q">`+templ.EscapeString(p.Query)+`</span>`)
				return err
			}), nil
		},
		FormatResponse: func(_ context.Context, _ *core.App, raw json.RawMessage) (templ.Component, error) {
			var p struct {
				Count int `json:"count"`
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			return templ.Raw(`<span class="count">2</span>`), nil
		},
	})
	RegisterTool(app, ToolDefinition{
		Name: "fallback_tool",
		Execute: func(_ context.Context, _ *core.App, _ ToolContext, _ json.RawMessage) (any, error) {
			return nil, nil
		},
		FormatArgs: func(_ context.Context, _ *core.App, _ json.RawMessage) (templ.Component, error) {
			return nil, nil
		},
		FormatResponse: func(_ context.Context, _ *core.App, _ json.RawMessage) (templ.Component, error) {
			return nil, errors.New("boom")
		},
	})

	ctx := context.Background()
	raw := []MessageWithParts{
		{
			Message: SessionMessage{ID: 1, Role: "model"},
			Parts: []SessionMessagePart{
				{
					Kind: PartKindFunctionCall,
					FunctionCall: &PartFunctionCall{
						FunctionCallID: "c1",
						Name:           "pretty_tool",
						Args:           map[string]any{"query": "<script>xss</script>"},
					},
				},
				{
					Kind: PartKindFunctionResponse,
					FunctionResponse: &PartFunctionResponse{
						FunctionResponseID: "c1",
						Name:               "pretty_tool",
						Response:           json.RawMessage(`{"count":2}`),
					},
				},
				{
					Kind: PartKindFunctionCall,
					FunctionCall: &PartFunctionCall{
						FunctionCallID: "c2",
						Name:           "fallback_tool",
						Args:           map[string]any{"a": 1},
					},
				},
				{
					Kind: PartKindFunctionResponse,
					FunctionResponse: &PartFunctionResponse{
						FunctionResponseID: "c2",
						Name:               "fallback_tool",
						Response:           json.RawMessage(`{"b":2}`),
					},
				},
			},
		},
	}

	views := toChatMessageViews(ctx, app, raw)
	if len(views) != 1 || len(views[0].Tools) != 4 {
		t.Fatalf("unexpected views: %#v", views)
	}

	// Custom formatters populate Body and leave PayloadJSON empty.
	if views[0].Tools[0].Body == nil {
		t.Fatal("expected Body for pretty_tool call")
	}
	var buf bytes.Buffer
	if err := views[0].Tools[0].Body.Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `&lt;script&gt;xss&lt;/script&gt;`) {
		t.Fatalf("expected escaped html, got %q", buf.String())
	}
	if views[0].Tools[1].Body == nil {
		t.Fatal("expected Body for pretty_tool response")
	}

	// nil or error formatters fall back to PayloadJSON.
	if views[0].Tools[2].Body != nil || !strings.Contains(views[0].Tools[2].PayloadJSON, `"a": 1`) {
		t.Fatalf("expected fallback JSON for nil formatter, got %#v", views[0].Tools[2])
	}
	if views[0].Tools[3].Body != nil || !strings.Contains(views[0].Tools[3].PayloadJSON, `"b": 2`) {
		t.Fatalf("expected fallback JSON for error formatter, got %#v", views[0].Tools[3])
	}

	// renderToolHTML helper for live WebSocket payloads.
	if got := renderToolHTML(ctx, app, "pretty_tool", false, json.RawMessage(`{"query":"hello"}`)); got != `<span class="q">hello</span>` {
		t.Fatalf("unexpected renderToolHTML args: %q", got)
	}
	if got := renderToolHTML(ctx, app, "pretty_tool", true, json.RawMessage(`{"count":2}`)); got != `<span class="count">2</span>` {
		t.Fatalf("unexpected renderToolHTML response: %q", got)
	}
	if got := renderToolHTML(ctx, app, "fallback_tool", true, json.RawMessage(`{}`)); got != "" {
		t.Fatalf("expected empty renderToolHTML on error, got %q", got)
	}
}

func TestBuiltinToolFormatters(t *testing.T) {
	app := newTestApp(t)
	ctx := context.Background()

	// 1. get_current_datetime
	twoMinAgo := time.Now().Add(-2 * time.Minute).UTC().Format(time.RFC3339)
	dtHTML := renderToolHTML(ctx, app, "get_current_datetime", true, json.RawMessage(`{"utc":"`+twoMinAgo+`"}`))
	if !strings.Contains(dtHTML, "Time Since Fetch:") || !strings.Contains(dtHTML, "2m") || !strings.Contains(dtHTML, "UTC") {
		t.Fatalf("unexpected get_current_datetime html: %s", dtHTML)
	}

	// 2. get_attached_files
	afHTML := renderToolHTML(ctx, app, "get_attached_files", true, json.RawMessage(`{"files":[{"vnode_id":42,"name":"report.pdf","mime_type":"application/pdf"}]}`))
	if !strings.Contains(afHTML, "<table") || !strings.Contains(afHTML, `href="/dashboard/filesystem/42"`) || !strings.Contains(afHTML, "report.pdf") {
		t.Fatalf("unexpected get_attached_files html: %s", afHTML)
	}

	// 3. download_file
	dfArgs := renderToolHTML(ctx, app, "download_file", false, json.RawMessage(`{"url":"https://example.com/a.pdf","destination_path":"/docs/a.pdf"}`))
	if !strings.Contains(dfArgs, "https://example.com/a.pdf") || !strings.Contains(dfArgs, "/docs/a.pdf") {
		t.Fatalf("unexpected download_file args html: %s", dfArgs)
	}
	dfRes := renderToolHTML(ctx, app, "download_file", true, json.RawMessage(`{"id":99,"path":"/docs/a.pdf","bytes":2048}`))
	if !strings.Contains(dfRes, `href="/dashboard/filesystem/99"`) || !strings.Contains(dfRes, "2.0 KB") {
		t.Fatalf("unexpected download_file response html: %s", dfRes)
	}

	// 4. google_search & read_webpage
	gsArgs := renderToolHTML(ctx, app, "google_search", false, json.RawMessage(`{"query":"lariv go","num":5}`))
	if !strings.Contains(gsArgs, "lariv go") || !strings.Contains(gsArgs, "max 5") {
		t.Fatalf("unexpected google_search args html: %s", gsArgs)
	}
	gsRes := renderToolHTML(ctx, app, "google_search", true, json.RawMessage(`{"results":[{"title":"Lariv","link":"https://lariv.in","snippet":"ERP framework"}]}`))
	if !strings.Contains(gsRes, `href="https://lariv.in"`) || !strings.Contains(gsRes, "ERP framework") {
		t.Fatalf("unexpected google_search response html: %s", gsRes)
	}
	rwArgs := renderToolHTML(ctx, app, "read_webpage", false, json.RawMessage(`{"url":"https://lariv.in"}`))
	if !strings.Contains(rwArgs, `href="https://lariv.in"`) {
		t.Fatalf("unexpected read_webpage args html: %s", rwArgs)
	}
	rwRes := renderToolHTML(ctx, app, "read_webpage", true, json.RawMessage(`{"url":"https://lariv.in","text":"Hello\nWorld"}`))
	if !strings.Contains(rwRes, "Hello\nWorld") || strings.Contains(rwRes, `"text":`) {
		t.Fatalf("unexpected read_webpage response html: %s", rwRes)
	}

	// 5. list_script_env, get_script_env, run_script
	lseRes := renderToolHTML(ctx, app, "list_script_env", true, json.RawMessage(`{"names":["foo"],"docs":["foo(x) -> int"]}`))
	if !strings.Contains(lseRes, "<table") || !strings.Contains(lseRes, "foo(x) -&gt; int") {
		t.Fatalf("unexpected list_script_env html: %s", lseRes)
	}
	gseArgs := renderToolHTML(ctx, app, "get_script_env", false, json.RawMessage(`{"name":"foo"}`))
	if !strings.Contains(gseArgs, "<code>foo</code>") {
		t.Fatalf("unexpected get_script_env args html: %s", gseArgs)
	}
	gseRes := renderToolHTML(ctx, app, "get_script_env", true, json.RawMessage(`{"name":"foo","doc":"foo(x) -> int"}`))
	if !strings.Contains(gseRes, "foo(x) -&gt; int") {
		t.Fatalf("unexpected get_script_env response html: %s", gseRes)
	}
	rsArgs := renderToolHTML(ctx, app, "run_script", false, json.RawMessage(`{"source":"return 1 + 1"}`))
	if !strings.Contains(rsArgs, `<lariv-input-code-textarea language="lua" value="return 1 + 1" disabled>`) {
		t.Fatalf("unexpected run_script args html: %s", rsArgs)
	}
	rsErr := renderToolHTML(ctx, app, "run_script", true, json.RawMessage(`{"error":"script:1: attempt to index a nil value"}`))
	if !strings.Contains(rsErr, "--lariv-danger-0") || !strings.Contains(rsErr, "attempt to index a nil value") {
		t.Fatalf("unexpected run_script error html: %s", rsErr)
	}
	rsObj := renderToolHTML(ctx, app, "run_script", true, json.RawMessage(`{"result":{"user":{"name":"Alice","roles":["admin","editor"]},"count":42}}`))
	if strings.Count(rsObj, "<table") < 3 || !strings.Contains(rsObj, "Alice") || !strings.Contains(rsObj, "<code>42</code>") || !strings.Contains(rsObj, "admin") {
		t.Fatalf("unexpected run_script nested object html: %s", rsObj)
	}
	rsTable := renderToolHTML(ctx, app, "run_script", true, json.RawMessage(`{"result":[{"id":1,"meta":{"active":true}},{"id":2}]}`))
	if strings.Count(rsTable, "<table") < 2 || !strings.Contains(rsTable, "<code>true</code>") || !strings.Contains(rsTable, "—") {
		t.Fatalf("unexpected run_script object array table html: %s", rsTable)
	}
	rsJSONStr := renderToolHTML(ctx, app, "run_script", true, json.RawMessage(`{"result":"{\"status\":\"ok\",\"items\":[1,2]}"}`))
	if strings.Count(rsJSONStr, "<table") < 2 || !strings.Contains(rsJSONStr, "status") || !strings.Contains(rsJSONStr, "<code>1</code>") {
		t.Fatalf("unexpected run_script json string html: %s", rsJSONStr)
	}
	rsNull := renderToolHTML(ctx, app, "run_script", true, json.RawMessage(`{"result":null}`))
	if !strings.Contains(rsNull, "No return value (null).") {
		t.Fatalf("unexpected run_script null html: %s", rsNull)
	}

	// 6. list_skills, get_skill_detail, create_skill, edit_skill
	lsRes := renderToolHTML(ctx, app, "list_skills", true, json.RawMessage(`{"skills":[{"id":7,"name":"Billing","description":"Handles invoices"}]}`))
	if !strings.Contains(lsRes, "<table") || !strings.Contains(lsRes, "Billing") || !strings.Contains(lsRes, "Handles invoices") {
		t.Fatalf("unexpected list_skills html: %s", lsRes)
	}
	gsdArgs := renderToolHTML(ctx, app, "get_skill_detail", false, json.RawMessage(`{"id":7}`))
	if !strings.Contains(gsdArgs, "#7") && !strings.Contains(gsdArgs, "7") {
		t.Fatalf("unexpected get_skill_detail args html: %s", gsdArgs)
	}
	gsdRes := renderToolHTML(ctx, app, "get_skill_detail", true, json.RawMessage(`{"id":7,"name":"Billing","description":"Desc","content":"**Bold** rule","files":[{"id":12,"name":"guide.md","slash_path":"/skills/guide.md"}]}`))
	if !strings.Contains(gsdRes, "<strong>Bold</strong>") || !strings.Contains(gsdRes, `href="/dashboard/filesystem/12"`) {
		t.Fatalf("unexpected get_skill_detail response html: %s", gsdRes)
	}
	csArgs := renderToolHTML(ctx, app, "create_skill", false, json.RawMessage(`{"name":"NewSkill","description":"D","content":"# Heading"}`))
	if !strings.Contains(csArgs, "NewSkill") || !strings.Contains(csArgs, "<h1") {
		t.Fatalf("unexpected create_skill args html: %s", csArgs)
	}
	csRes := renderToolHTML(ctx, app, "create_skill", true, json.RawMessage(`{"id":8,"name":"NewSkill"}`))
	if !strings.Contains(csRes, "Created") || !strings.Contains(csRes, "NewSkill") {
		t.Fatalf("unexpected create_skill response html: %s", csRes)
	}
	esArgs := renderToolHTML(ctx, app, "edit_skill", false, json.RawMessage(`{"id":8,"name":"EditedSkill","description":"D2","content":"*Italic*"}`))
	if !strings.Contains(esArgs, "EditedSkill") || !strings.Contains(esArgs, "<em>Italic</em>") {
		t.Fatalf("unexpected edit_skill args html: %s", esArgs)
	}
	esRes := renderToolHTML(ctx, app, "edit_skill", true, json.RawMessage(`{"id":8,"updated":true}`))
	if !strings.Contains(esRes, "Updated") || !strings.Contains(esRes, "#8") {
		t.Fatalf("unexpected edit_skill response html: %s", esRes)
	}

	// 7. Error payload handling
	errHTML := renderToolHTML(ctx, app, "read_webpage", true, json.RawMessage(`{"error":"HTTP 404"}`))
	if !strings.Contains(errHTML, "HTTP 404") {
		t.Fatalf("expected error message in %s", errHTML)
	}
}

type fakeLimitClient struct {
	calls int
	limit uint32
}

func (f *fakeLimitClient) StreamModelInteraction(_ context.Context, _ CreateInteractionInput) (<-chan StreamEvent, error) {
	return nil, nil
}
func (f *fakeLimitClient) CreateModelInteractionText(_ context.Context, _, _, _ string, _ int32) (string, *UsageStats, error) {
	return "", nil, nil
}
func (f *fakeLimitClient) UploadFile(_ context.Context, _ []byte, _, _ string) (UploadedFile, error) {
	return UploadedFile{}, nil
}
func (f *fakeLimitClient) GetInputTokenLimit(_ context.Context, _ string) (uint32, error) {
	f.calls++
	return f.limit, nil
}

func TestTurnHubCacheAndRefreshEndpoint(t *testing.T) {
	app := newTestApp(t)
	mux := mountRoutes(t, app)
	hub := GetTurnHub(app)
	if hub == nil {
		t.Fatal("expected TurnHub on app")
	}

	fc := &fakeLimitClient{limit: 500_000}
	ctx := context.Background()
	if got := hub.GetInputTokenLimit(ctx, fc, "gemini-test"); got != 500_000 || fc.calls != 1 {
		t.Fatalf("unexpected first limit=%d calls=%d", got, fc.calls)
	}
	if got := hub.GetInputTokenLimit(ctx, fc, "gemini-test"); got != 500_000 || fc.calls != 1 {
		t.Fatalf("expected cached limit=500000 with calls=1, got limit=%d calls=%d", got, fc.calls)
	}

	// Calling refresh-cache endpoint clears the cache.
	req := httptest.NewRequest(http.MethodPost, routeHref(app, nameRefreshCache), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 from refresh-cache, got %d", rec.Code)
	}

	fc.limit = 750_000
	if got := hub.GetInputTokenLimit(ctx, fc, "gemini-test"); got != 750_000 || fc.calls != 2 {
		t.Fatalf("expected refreshed limit=750000 with calls=2, got limit=%d calls=%d", got, fc.calls)
	}
}
