package lib

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestDocumentsScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	var created documents.DocumentWrite
	app.SetItem(documents.CreateDocumentFunc(func(_ context.Context, input documents.DocumentWrite) (documents.Document, error) {
		created = input
		return documents.Document{ID: 7, DocumentNumber: "DOC-2026-7", Content: input.Content}, nil
	}), "documents", "services", "create_document")

	app.SetItem(documents.UpdateDocumentFunc(func(_ context.Context, id int64, input documents.DocumentWrite) (documents.Document, error) {
		return documents.Document{ID: id, DocumentNumber: input.DocumentNumber, Content: input.Content}, nil
	}), "documents", "services", "update_document")

	app.SetItem(documents.GetDocumentFunc(func(_ context.Context, id int64) (documents.Document, error) {
		issued := time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)
		return documents.Document{ID: id, DocumentNumber: "DOC-2026-7", IssuedDate: &issued, Content: "# Hello"}, nil
	}), "documents", "services", "get_document")

	app.SetItem(documents.SearchDocumentsFunc(func(_ context.Context, query string, limit int) ([]documents.Document, error) {
		return []documents.Document{{ID: 7, DocumentNumber: "DOC-2026-7", Content: "# Hello"}}, nil
	}), "documents", "services", "search_documents")

	var deletedID int64
	app.SetItem(documents.DeleteDocumentFunc(func(_ context.Context, id int64) error {
		deletedID = id
		return nil
	}), "documents", "services", "delete_document")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{"create_document", "update_document", "get_document", "search_documents"} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_document({ document_number = "DOC-7", issued_date = "2026-12-07", content = "# Hi" })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || created.DocumentNumber != "DOC-7" || created.IssuedDate == nil || created.IssuedDate.Format("2006-01-02") != "2026-12-07" || created.Content != "# Hi" || (res != int64(7) && res != float64(7)) {
		t.Fatalf("create_document = (%#v, %v), created=%+v, want 7", res, err, created)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_document({ document_number = "DOC-7", issued_date = "not-a-date" })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
		t.Fatalf("invalid issued_date error = %v, want YYYY-MM-DD", err)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.update_document({ id = 7, document_number = "" })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "document_number is required") {
		t.Fatalf("empty document_number error = %v, want document_number is required", err)
	}

	res, err = scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.update_document({ id = 7, document_number = "DOC-7B", content = "Updated" })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || (res != int64(7) && res != float64(7)) {
		t.Fatalf("update_document = (%#v, %v), want 7", res, err)
	}

	docRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local d = lariv.get_document({ id = 7 }); return d.document_number .. ":" .. d.issued_date`,
		scriptenv.DefaultLimits,
	)
	if err != nil || docRes != "DOC-2026-7:2026-12-07" {
		t.Fatalf("get_document = (%#v, %v), want DOC-2026-7:2026-12-07", docRes, err)
	}

	searchRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local s = lariv.search_documents({ query = "DOC" }); return #s.results`,
		scriptenv.DefaultLimits,
	)
	if err != nil || (searchRes != int64(1) && searchRes != float64(1)) {
		t.Fatalf("search_documents = (%#v, %v), want 1", searchRes, err)
	}

	hitls := llmassistant.ListHITLBindings(app)
	var delBinding *llmassistant.HITLBinding
	for i := range hitls {
		if hitls[i].Name == "delete_document" {
			delBinding = &hitls[i]
		}
	}
	if delBinding == nil {
		t.Fatal("expected delete_document HITL binding")
	}
	if _, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive document id") {
		t.Errorf("delete_document missing id error = %v, want positive document id", err)
	}
	if _, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(7)}}); err != nil || deletedID != 7 {
		t.Errorf("delete_document valid id err=%v, deletedID=%d", err, deletedID)
	}
}
