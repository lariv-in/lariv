package lib

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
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
}

func TestParseWSMessage(t *testing.T) {
	m, err := ParseWSMessage([]byte(`{"body":{"session_id":12,"message":" hi ","files":[3,4]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.SessionID != 12 || m.Message != "hi" || len(m.Files) != 2 {
		t.Fatalf("unexpected parsed msg: %+v", m)
	}

	attach, err := ParseWSMessage([]byte(`{"session_id":5,"attach":true}`))
	if err != nil || !attach.IsAttach() || attach.IsStop() {
		t.Fatalf("unexpected attach: %+v err=%v", attach, err)
	}

	hitl, err := ParseWSMessage([]byte(`{"session_id":5,"hitl_id":"abc","hitl_approve":true}`))
	if err != nil || !hitl.IsHITL() || !hitl.HITLApprove {
		t.Fatalf("unexpected hitl: %+v err=%v", hitl, err)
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
		"read_vnode":              false,
		"create_vnode":            false,
		"edit_vnode":              false,
		"attach_vnode_to_context": false,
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

func TestHITLApproval(t *testing.T) {
	hub := NewTurnHub()
	ctx := t.Context()

	ch, unsub := hub.Subscribe(99)
	defer unsub()

	done := make(chan bool, 1)
	go func() {
		approved, err := hub.RequestApproval(ctx, nil, 99, 1, "dangerous_op", []any{"x"})
		if err != nil {
			t.Errorf("RequestApproval: %v", err)
		}
		done <- approved
	}()

	msg := <-ch
	if msg.Type != "hitl_request" {
		t.Fatalf("expected hitl_request, got %s", msg.Type)
	}
	payload := msg.Payload.(map[string]any)
	id := payload["id"].(string)
	if !hub.ResolveApproval(id, true) {
		t.Fatal("ResolveApproval returned false")
	}
	if !<-done {
		t.Fatal("expected approved=true")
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
	views := toChatMessageViews(raw)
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
