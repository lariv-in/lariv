package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	imodels "google.golang.org/genai/interactions/models/interactions"
)

type fakeUploadClient struct {
	uploads int
	lastMIME string
	failErr error
}

func (f *fakeUploadClient) StreamModelInteraction(_ context.Context, _ CreateInteractionInput) (<-chan StreamEvent, error) {
	return nil, nil
}
func (f *fakeUploadClient) CreateModelInteractionText(_ context.Context, _, _, _ string, _ int32) (string, *UsageStats, error) {
	return "", nil, nil
}
func (f *fakeUploadClient) UploadFile(_ context.Context, _ []byte, mimeType, displayName string) (UploadedFile, error) {
	f.uploads++
	f.lastMIME = mimeType
	if f.failErr != nil {
		return UploadedFile{}, f.failErr
	}
	return UploadedFile{
		URI:      "https://generativelanguage.googleapis.com/v1beta/files/" + displayName,
		Name:     "files/" + displayName,
		MimeType: mimeType,
	}, nil
}
func (f *fakeUploadClient) GetInputTokenLimit(_ context.Context, _ string) (uint32, error) {
	return 0, nil
}

func TestDetectVnodeMimeType(t *testing.T) {
	if got := detectVnodeMimeType("notes.txt", []byte("hello")); got != "text/plain" {
		t.Fatalf("notes.txt mime = %q, want text/plain", got)
	}
	if got := detectVnodeMimeType("blob", []byte("%PDF-1.4\n%test")); got != "application/pdf" {
		t.Fatalf("extensionless pdf mime = %q, want application/pdf", got)
	}
}

func TestAttachVnodeToContextMatchesRunTurn(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatal(err)
	}
	installBuiltinTools(app)
	installScriptBindings(app)

	pdfBytes := append([]byte("%PDF-1.4\n"), []byte{0xff, 0xfe, 0x00, 0x01}...)
	setupMockFS(app, map[int64]fsLib.NodeInfo{
		1: {ID: 1, Name: "notes.txt", SlashPath: "/docs/notes.txt"},
		2: {ID: 2, Name: "report", SlashPath: "/docs/report"},
		3: {ID: 3, Name: "dir", SlashPath: "/docs", IsDirectory: true},
		4: {ID: 4, Name: "huge.bin", SlashPath: "/docs/huge.bin"},
	}, map[int64][]byte{
		1: []byte("hello world"),
		2: pdfBytes,
		4: bytes.Repeat([]byte{0xff}, MaxUploadBytes+1),
	})

	// 1. UTF-8 text via run_script: uploads for file_uri, inlines TextContent, persists FileData with VNodeID.
	fc := &fakeUploadClient{}
	collector := &attachedFilesCollector{}
	execCtx := withAttachedFilesCollector(withTurnClient(context.Background(), fc), collector)
	runDef, _ := GetTool(app, "run_script")
	out, err := runDef.Execute(execCtx, app, ToolContext{SessionID: 10, UserID: 1}, json.RawMessage(`{"source":"return lariv.attach_vnode_to_context('/docs/notes.txt')"}`))
	if err != nil {
		t.Fatalf("run_script utf-8 attach: %v", err)
	}
	resMap := out.(map[string]any)["result"].(map[string]any)
	wantTextURI := "https://generativelanguage.googleapis.com/v1beta/files/notes.txt"
	if resMap["file_uri"] != wantTextURI || resMap["content"] != "hello world" || resMap["path"] != "/docs/notes.txt" || resMap["mime_type"] != "text/plain" {
		t.Fatalf("unexpected utf-8 result: %#v", resMap)
	}
	items := collector.Items()
	if len(items) != 1 {
		t.Fatalf("expected 1 collected item, got %d", len(items))
	}
	if items[0].subcontent.TextContent == nil || items[0].subcontent.TextContent.Text != "Attached file /docs/notes.txt (vnode_id=1):\n```\nhello world\n```" {
		t.Fatalf("unexpected utf-8 subcontent: %+v", items[0].subcontent)
	}
	if items[0].part.Kind != PartKindFileData || items[0].part.FileData == nil || items[0].part.FileData.FileURI != wantTextURI || items[0].part.FileData.VNodeID == nil || *items[0].part.FileData.VNodeID != 1 {
		t.Fatalf("unexpected utf-8 persisted part: %+v", items[0].part)
	}

	// 2. UTF-8 text when upload fails: still inlines TextContent and returns content with empty file_uri.
	failClient := &fakeUploadClient{failErr: errors.New("upload down")}
	collector = &attachedFilesCollector{}
	execCtx = withAttachedFilesCollector(withTurnClient(context.Background(), failClient), collector)
	id1 := int64(1)
	resMap, err = execAttachVnodeToContext(execCtx, app, &id1, "")
	if err != nil {
		t.Fatalf("utf-8 attach should fall back when upload fails: %v", err)
	}
	if resMap["file_uri"] != "" || resMap["content"] != "hello world" {
		t.Fatalf("unexpected fallback result: %#v", resMap)
	}
	items = collector.Items()
	if len(items) != 1 || items[0].part.Kind != PartKindInlineData || items[0].subcontent.TextContent == nil {
		t.Fatalf("unexpected fallback item: %+v", items)
	}

	// 3. Binary file (extensionless PDF): detects application/pdf, passes DocumentContent{URI}, returns file_uri, no content.
	fc = &fakeUploadClient{}
	collector = &attachedFilesCollector{}
	execCtx = withAttachedFilesCollector(withTurnClient(context.Background(), fc), collector)
	id2 := int64(2)
	resMap, err = execAttachVnodeToContext(execCtx, app, &id2, "")
	if err != nil {
		t.Fatalf("binary attach: %v", err)
	}
	wantBinURI := "https://generativelanguage.googleapis.com/v1beta/files/report"
	if fc.lastMIME != "application/pdf" || resMap["mime_type"] != "application/pdf" || resMap["file_uri"] != wantBinURI {
		t.Fatalf("unexpected binary result (lastMIME=%q): %#v", fc.lastMIME, resMap)
	}
	if _, hasContent := resMap["content"]; hasContent {
		t.Fatalf("binary result should not include content: %#v", resMap)
	}
	items = collector.Items()
	if len(items) != 1 || items[0].subcontent.DocumentContent == nil || items[0].subcontent.DocumentContent.URI == nil || *items[0].subcontent.DocumentContent.URI != wantBinURI {
		t.Fatalf("unexpected binary subcontent: %+v", items)
	}

	// Confirm FunctionResultStep JSON marshals both tool JSON text and DocumentContent URI.
	subs := []imodels.FunctionResultSubcontent{
		imodels.NewFunctionResultSubcontent(imodels.TextContent{Text: `{"result":"ok"}`}),
		items[0].subcontent,
	}
	raw, err := json.Marshal(imodels.NewFunctionResultStepResultUnion(subs))
	if err != nil {
		t.Fatalf("marshal FunctionResultStepResultUnion: %v", err)
	}
	if !strings.Contains(string(raw), wantBinURI) || !strings.Contains(string(raw), `"type":"document"`) {
		t.Fatalf("unexpected marshaled FunctionResultStepResultUnion: %s", raw)
	}

	// 4. Binary file upload failure returns error and does not record attachment.
	collector = &attachedFilesCollector{}
	execCtx = withAttachedFilesCollector(withTurnClient(context.Background(), failClient), collector)
	if _, err := execAttachVnodeToContext(execCtx, app, &id2, ""); err == nil {
		t.Fatal("expected error for binary upload failure")
	}
	if len(collector.Items()) != 0 {
		t.Fatalf("expected no collected items on failure, got %d", len(collector.Items()))
	}

	// 5. Rejects directory and oversized file.
	id3, id4 := int64(3), int64(4)
	if _, err := execAttachVnodeToContext(execCtx, app, &id3, ""); err == nil {
		t.Fatal("expected error for directory")
	}
	if _, err := execAttachVnodeToContext(execCtx, app, &id4, ""); err == nil {
		t.Fatal("expected error for oversized file")
	}
}
