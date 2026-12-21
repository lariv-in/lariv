package lib

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestChatExportFilename(t *testing.T) {
	cases := []struct {
		sess Session
		want string
	}{
		{Session{ID: 42, Title: "My Cool Chat!"}, "my-cool-chat.json"},
		{Session{ID: 7, Title: `  "weird/title"\n  `}, "weird-title-n.json"},
		{Session{ID: 9, Title: "   "}, "chat-9.json"},
		{Session{ID: 12, Title: "!!!"}, "chat-12.json"},
	}
	for _, tc := range cases {
		if got := chatExportFilename(tc.sess); got != tc.want {
			t.Fatalf("chatExportFilename(%+v) = %q, want %q", tc.sess, got, tc.want)
		}
	}
}

func TestChatExportBuildAndParseRoundTrip(t *testing.T) {
	ixID := "ix-123"
	vnodeID := int64(55)
	willContinue := true
	fps := 2.0
	numTokens := int32(128)
	created := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	sess := Session{ID: 10, Title: "Round Trip", ContextTokens: 321}
	msgs := []MessageWithParts{
		{
			Message: SessionMessage{ID: 101, Role: "user", CreatedAt: created},
			Parts: []SessionMessagePart{
				{Kind: PartKindText, Text: &PartText{Text: "hello"}},
				{
					Kind: PartKindInlineData,
					InlineData: &PartInlineData{
						MimeType:    "text/plain",
						Data:        []byte("abc"),
						DisplayName: "note.txt",
						VNodeID:     &vnodeID,
					},
					VideoMetadata: &VideoMetadata{StartOffset: 100, EndOffset: 200, FPS: &fps},
				},
			},
		},
		{
			Message: SessionMessage{ID: 102, Role: "model", InteractionID: &ixID, CreatedAt: created.Add(time.Second)},
			Parts: []SessionMessagePart{
				{Kind: PartKindText, Thought: true, ThoughtSignature: []byte("sig"), Text: &PartText{Text: "thinking"}},
				{
					Kind: PartKindFunctionCall,
					FunctionCall: &PartFunctionCall{
						FunctionCallID: "fc-1",
						Name:           "run_script",
						Args:           map[string]any{"source": "return 1"},
						WillContinue:   &willContinue,
					},
				},
				{
					Kind: PartKindFunctionResponse,
					FunctionResponse: &PartFunctionResponse{
						FunctionResponseID: "fc-1",
						Name:               "run_script",
						Scheduling:         "WHEN_IDLE",
						Response:           json.RawMessage(`{"result":1}`),
						Parts: []FunctionResponsePart{
							{Kind: PartKindInlineData, Blob: &FunctionResponseBlob{MimeType: "image/png", Data: []byte{1, 2}, DisplayName: "img.png"}},
							{Kind: PartKindFileData, FileData: &FunctionResponseFileData{FileURI: "uri://1", MimeType: "application/pdf", DisplayName: "doc.pdf", VNodeID: &vnodeID}},
						},
					},
				},
				{Kind: PartKindExecutableCode, ExecutableCode: &PartExecutableCode{Code: "x=1", Language: "PYTHON", ExecutableCodeID: "ec-1"}},
				{Kind: PartKindCodeExecutionResult, CodeExecutionResult: &PartCodeExecutionResult{Outcome: "OUTCOME_OK", Output: "1", ExecutableCodeID: "ec-1"}},
				{Kind: PartKindToolCall, ToolCall: &PartToolCall{ToolCallID: "tc-1", ToolType: "search", Args: json.RawMessage(`{"q":"hi"}`)}},
				{Kind: PartKindToolResponse, ToolResponse: &PartToolResponse{ToolCallID: "tc-1", ToolType: "search", Response: json.RawMessage(`{"ok":true}`)}},
				{Kind: PartKindMediaResolution, MediaResolution: &PartMediaResolution{Level: "HIGH", NumTokens: &numTokens}},
			},
		},
	}
	compactions := []SessionCompaction{{ThroughMessageID: 102, Summary: "summarized"}}

	exp := buildChatExport(sess, msgs, compactions)
	raw, err := json.Marshal(exp)
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseChatExport(raw)
	if err != nil {
		t.Fatalf("parseChatExport failed: %v", err)
	}
	if got.Version != chatExportFormatVersion || got.Title != "Round Trip" || got.ContextTokens != 321 {
		t.Fatalf("unexpected header: %+v", got)
	}
	if len(got.Messages) != 2 || len(got.Messages[1].Parts) != 8 {
		t.Fatalf("unexpected messages: %+v", got.Messages)
	}
	if got.Messages[1].InteractionID == nil || *got.Messages[1].InteractionID != ixID {
		t.Fatalf("lost interaction_id: %+v", got.Messages[1].InteractionID)
	}
	if len(got.Compactions) != 1 || got.Compactions[0].ThroughMessageIndex != 1 || got.Compactions[0].Summary != "summarized" {
		t.Fatalf("unexpected compactions: %+v", got.Compactions)
	}
	if got.Messages[0].Parts[1].VideoMetadata == nil || *got.Messages[0].Parts[1].VideoMetadata.FPS != 2.0 {
		t.Fatalf("lost video_metadata: %+v", got.Messages[0].Parts[1].VideoMetadata)
	}
	fr := got.Messages[1].Parts[2].FunctionResponse
	if fr == nil || len(fr.Parts) != 2 || fr.Parts[0].Blob == nil || fr.Parts[1].FileData == nil {
		t.Fatalf("lost function_response parts: %+v", fr)
	}
}

func TestParseChatExportValidation(t *testing.T) {
	badCases := []string{
		``,
		`{not-json`,
		`{"version":999,"messages":[]}`,
		`{"version":1,"messages":[{"role":"","parts":[]}]}`,
		`{"version":1,"messages":[{"role":"user","parts":[{"kind":"inline_data"}]}]}`,
		`{"version":1,"messages":[{"role":"user","parts":[{}]}]}`,
	}
	for _, raw := range badCases {
		if _, err := parseChatExport([]byte(raw)); err == nil {
			t.Fatalf("expected error for input %q", raw)
		}
	}
}

func TestChatImportExportRoutes(t *testing.T) {
	app := newTestApp(t)
	mux := mountRoutes(t, app)

	// Modal GET wraps in <lariv-modal>.
	req := httptest.NewRequest(http.MethodGet, httplib.PartialPath(routeHref(app, nameSessionImportGet)), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<lariv-modal") || !strings.Contains(rec.Body.String(), "Import Chat") {
		t.Fatalf("expected 200 modal Import Chat, got %d: %s", rec.Code, rec.Body.String())
	}

	// POST with invalid JSON returns 422 without <lariv-modal>.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "bad.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("{invalid"))
	_ = mw.Close()

	req = httptest.NewRequest(http.MethodPost, routeHref(app, nameSessionImportPost), &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "<lariv-modal") {
		t.Fatal("422 re-render must not wrap in <lariv-modal>")
	}
	if !strings.Contains(rec.Body.String(), "invalid chat JSON") {
		t.Fatalf("expected invalid chat JSON error in %s", rec.Body.String())
	}

	// Unauthenticated export returns 401.
	req = httptest.NewRequest(http.MethodGet, routeHref(app, nameSessionExport, 1), nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated export, got %d", rec.Code)
	}
}
