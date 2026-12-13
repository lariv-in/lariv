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
		return documents.Document{
			ID:             7,
			DocumentNumber: "DOC-2026-7",
			Name:           input.Name,
			RevisionNumber: input.RevisionNumber,
			Content:        input.Content,
			LuaScript:      input.LuaScript,
			TemplateID:     input.TemplateID,
			TagIDs:         input.TagIDs,
		}, nil
	}), "documents", "services", "create_document")

	var updated documents.DocumentWrite
	app.SetItem(documents.UpdateDocumentFunc(func(_ context.Context, id int64, input documents.DocumentWrite) (documents.Document, error) {
		updated = input
		return documents.Document{
			ID:             id,
			DocumentNumber: input.DocumentNumber,
			Name:           input.Name,
			RevisionNumber: input.RevisionNumber,
			Content:        input.Content,
			LuaScript:      input.LuaScript,
			TemplateID:     input.TemplateID,
			TagIDs:         input.TagIDs,
		}, nil
	}), "documents", "services", "update_document")

	app.SetItem(documents.GetDocumentFunc(func(_ context.Context, id int64) (documents.Document, error) {
		issued := time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)
		createdAt := time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC)
		updatedAt := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
		templateID := int64(3)
		return documents.Document{
			ID:             id,
			CreatedAt:      &createdAt,
			UpdatedAt:      &updatedAt,
			DocumentNumber: "DOC-2026-7",
			Name:           "Sample Doc",
			RevisionNumber: "2",
			IssuedDate:     &issued,
			Content:        "# Hello",
			LuaScript:      "return { ok = true }",
			TemplateID:     &templateID,
			TagIDs:         []int64{2, 5},
		}, nil
	}), "documents", "services", "get_document")

	app.SetItem(documents.SearchDocumentsFunc(func(_ context.Context, query string, limit int) ([]documents.Document, error) {
		templateID := int64(3)
		return []documents.Document{{
			ID:             7,
			DocumentNumber: "DOC-2026-7",
			Name:           "Sample Doc",
			RevisionNumber: "2",
			Content:        "# Hello",
			LuaScript:      "return {}",
			TemplateID:     &templateID,
			TagIDs:         []int64{2},
		}}, nil
	}), "documents", "services", "search_documents")

	var deletedID int64
	app.SetItem(documents.DeleteDocumentFunc(func(_ context.Context, id int64) error {
		deletedID = id
		return nil
	}), "documents", "services", "delete_document")

	var createdTagName, createdTagColor string
	app.SetItem(documents.CreateDocumentTagFunc(func(_ context.Context, name, color string) (documents.DocumentTag, error) {
		createdTagName = name
		createdTagColor = color
		return documents.DocumentTag{ID: 11, Name: name, Color: 0x00ff0000}, nil
	}), "documents", "services", "create_document_tag")

	var updatedTagID int64
	var updatedTagName, updatedTagColor string
	app.SetItem(documents.UpdateDocumentTagFunc(func(_ context.Context, id int64, name, color string) (documents.DocumentTag, error) {
		updatedTagID = id
		updatedTagName = name
		updatedTagColor = color
		return documents.DocumentTag{ID: id, Name: name, Color: 0x0000ff00}, nil
	}), "documents", "services", "update_document_tag")

	app.SetItem(documents.GetDocumentTagFunc(func(_ context.Context, id int64) (documents.DocumentTag, error) {
		return documents.DocumentTag{ID: id, Name: "Invoice", Color: 0x006366f1}, nil
	}), "documents", "services", "get_document_tag")

	app.SetItem(documents.SearchDocumentTagsFunc(func(_ context.Context, query string, limit int) ([]documents.DocumentTag, error) {
		return []documents.DocumentTag{{ID: 11, Name: "Invoice", Color: 0x006366f1}}, nil
	}), "documents", "services", "search_document_tags")

	var deletedTagID int64
	app.SetItem(documents.DeleteDocumentTagFunc(func(_ context.Context, id int64) error {
		deletedTagID = id
		return nil
	}), "documents", "services", "delete_document_tag")

	var createdTmpl documents.DocumentTemplateWrite
	app.SetItem(documents.CreateDocumentTemplateFunc(func(_ context.Context, input documents.DocumentTemplateWrite) (documents.DocumentTemplate, error) {
		createdTmpl = input
		return documents.DocumentTemplate{
			ID:                   15,
			Name:                 input.Name,
			DocumentNumberFormat: input.DocumentNumberFormat,
			HTMLTemplate:         input.HTMLTemplate,
			TagIDs:               input.TagIDs,
		}, nil
	}), "documents", "services", "create_document_template")

	var updatedTmplID int64
	var updatedTmpl documents.DocumentTemplateWrite
	app.SetItem(documents.UpdateDocumentTemplateFunc(func(_ context.Context, id int64, input documents.DocumentTemplateWrite) (documents.DocumentTemplate, error) {
		updatedTmplID = id
		updatedTmpl = input
		return documents.DocumentTemplate{
			ID:                   id,
			Name:                 input.Name,
			DocumentNumberFormat: input.DocumentNumberFormat,
			HTMLTemplate:         input.HTMLTemplate,
			TagIDs:               input.TagIDs,
		}, nil
	}), "documents", "services", "update_document_template")

	app.SetItem(documents.GetDocumentTemplateFunc(func(_ context.Context, id int64) (documents.DocumentTemplate, error) {
		createdAt := time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC)
		updatedAt := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
		return documents.DocumentTemplate{
			ID:                   id,
			CreatedAt:            &createdAt,
			UpdatedAt:            &updatedAt,
			Name:                 "Invoice Template",
			DocumentNumberFormat: "INV-{seq}",
			HTMLTemplate:         "<h1>{{.DocumentNumber}}</h1>",
			TagIDs:               []int64{2, 5},
		}, nil
	}), "documents", "services", "get_document_template")

	app.SetItem(documents.SearchDocumentTemplatesFunc(func(_ context.Context, query string, limit int) ([]documents.DocumentTemplate, error) {
		return []documents.DocumentTemplate{{
			ID:                   15,
			Name:                 "Invoice Template",
			DocumentNumberFormat: "INV-{seq}",
			HTMLTemplate:         "<h1>{{.DocumentNumber}}</h1>",
			TagIDs:               []int64{2},
		}}, nil
	}), "documents", "services", "search_document_templates")

	var deletedTmplID int64
	app.SetItem(documents.DeleteDocumentTemplateFunc(func(_ context.Context, id int64) error {
		deletedTmplID = id
		return nil
	}), "documents", "services", "delete_document_template")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{
		"create_document", "update_document", "get_document", "get_document_html", "search_documents",
		"create_document_tag", "update_document_tag", "get_document_tag", "search_document_tags",
		"create_document_template", "update_document_template", "get_document_template", "search_document_templates",
	} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_document({ document_number = "DOC-7", name = "Proposal", revision_number = "1", issued_date = "2026-12-07", content = "# Hi", lua_script = "return { x = 1 }", template_id = 3, tag_ids = { 2, 5 } })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || created.DocumentNumber != "DOC-7" || created.Name != "Proposal" || created.RevisionNumber != "1" || created.IssuedDate == nil || created.IssuedDate.Format("2006-01-02") != "2026-12-07" || created.Content != "# Hi" || created.LuaScript != "return { x = 1 }" || created.TemplateID == nil || *created.TemplateID != 3 || !slices.Equal(created.TagIDs, []int64{2, 5}) || !created.ReplaceTags || (res != int64(7) && res != float64(7)) {
		t.Fatalf("create_document = (%#v, %v), created=%+v, want 7", res, err, created)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_document({ document_number = "DOC-7", template_id = 0 })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "template_id must be a positive integer") {
		t.Fatalf("invalid template_id error = %v, want template_id must be a positive integer", err)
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
		`return lariv.update_document({ id = 7, document_number = "DOC-7B", name = "Updated Proposal", revision_number = "2", content = "Updated", lua_script = "return { y = 2 }", template_id = 4 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || updated.Name != "Updated Proposal" || updated.RevisionNumber != "2" || updated.LuaScript != "return { y = 2 }" || updated.TemplateID == nil || *updated.TemplateID != 4 || updated.ReplaceTags || (res != int64(7) && res != float64(7)) {
		t.Fatalf("update_document (no tag_ids) = (%#v, %v), updated=%+v, want 7", res, err, updated)
	}

	res, err = scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.update_document({ id = 7, document_number = "DOC-7C", tag_ids = {} })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || updated.TemplateID != nil || !updated.ReplaceTags || len(updated.TagIDs) != 0 || (res != int64(7) && res != float64(7)) {
		t.Fatalf("update_document (empty tag_ids) = (%#v, %v), updated=%+v, want 7", res, err, updated)
	}

	docRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local d = lariv.get_document({ id = 7 }); return d.document_number .. ":" .. d.name .. ":" .. d.revision_number .. ":" .. d.issued_date .. ":" .. d.lua_script .. ":" .. d.template_id .. ":" .. #d.tag_ids .. ":" .. d.created_at .. ":" .. d.updated_at`,
		scriptenv.DefaultLimits,
	)
	if err != nil || docRes != "DOC-2026-7:Sample Doc:2:2026-12-07:return { ok = true }:3:2:2026-12-07T10:00:00Z:2026-12-08T12:00:00Z" {
		t.Fatalf("get_document = (%#v, %v), want DOC-2026-7:Sample Doc:2:2026-12-07:return { ok = true }:3:2:2026-12-07T10:00:00Z:2026-12-08T12:00:00Z", docRes, err)
	}

	htmlRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.get_document_html({ id = 7 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || htmlRes != "<h1>DOC-2026-7</h1>" {
		t.Fatalf("get_document_html = (%#v, %v), want <h1>DOC-2026-7</h1>", htmlRes, err)
	}

	searchRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local s = lariv.search_documents({ query = "DOC" }); return #s.results .. ":" .. s.results[1].name .. ":" .. s.results[1].revision_number .. ":" .. s.results[1].lua_script .. ":" .. s.results[1].template_id .. ":" .. #s.results[1].tag_ids`,
		scriptenv.DefaultLimits,
	)
	if err != nil || searchRes != "1:Sample Doc:2:return {}:3:1" {
		t.Fatalf("search_documents = (%#v, %v), want 1:Sample Doc:2:return {}:3:1", searchRes, err)
	}

	// Document tag script_env tests
	tagIDRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_document_tag({ name = "Invoice", color = "#ff0000" })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || createdTagName != "Invoice" || createdTagColor != "#ff0000" || (tagIDRes != int64(11) && tagIDRes != float64(11)) {
		t.Fatalf("create_document_tag = (%#v, %v), name=%q color=%q", tagIDRes, err, createdTagName, createdTagColor)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.update_document_tag({ id = 0, name = "Invoice" })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "positive document tag id") {
		t.Fatalf("update_document_tag invalid id error = %v", err)
	}

	tagUpdRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.update_document_tag({ id = 11, name = "Receipt", color = "#00ff00" })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || updatedTagID != 11 || updatedTagName != "Receipt" || updatedTagColor != "#00ff00" || (tagUpdRes != int64(11) && tagUpdRes != float64(11)) {
		t.Fatalf("update_document_tag = (%#v, %v), id=%d name=%q color=%q", tagUpdRes, err, updatedTagID, updatedTagName, updatedTagColor)
	}

	tagGetRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local t = lariv.get_document_tag({ id = 11 }); return t.name .. ":" .. t.color`,
		scriptenv.DefaultLimits,
	)
	if err != nil || tagGetRes != "Invoice:#6366f1" {
		t.Fatalf("get_document_tag = (%#v, %v), want Invoice:#6366f1", tagGetRes, err)
	}

	tagSearchRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local s = lariv.search_document_tags({ query = "Inv" }); return #s.results .. ":" .. s.results[1].name .. ":" .. s.results[1].color`,
		scriptenv.DefaultLimits,
	)
	if err != nil || tagSearchRes != "1:Invoice:#6366f1" {
		t.Fatalf("search_document_tags = (%#v, %v), want 1:Invoice:#6366f1", tagSearchRes, err)
	}

	// Document template script_env tests
	tmplIDRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_document_template({ name = "Invoice", document_number_format = "INV-{seq}", html_template = "<p>Hi</p>", tag_ids = { 2, 5 } })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || createdTmpl.Name != "Invoice" || createdTmpl.DocumentNumberFormat != "INV-{seq}" || createdTmpl.HTMLTemplate != "<p>Hi</p>" || !slices.Equal(createdTmpl.TagIDs, []int64{2, 5}) || !createdTmpl.ReplaceTags || (tmplIDRes != int64(15) && tmplIDRes != float64(15)) {
		t.Fatalf("create_document_template = (%#v, %v), createdTmpl=%+v", tmplIDRes, err, createdTmpl)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_document_template({ name = "   " })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "name is required") {
		t.Fatalf("create_document_template empty name error = %v", err)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.update_document_template({ id = 0, name = "Invoice" })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "positive document template id") {
		t.Fatalf("update_document_template invalid id error = %v", err)
	}

	tmplUpdRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.update_document_template({ id = 15, name = "Receipt", document_number_format = "REC-{seq}", html_template = "<p>Updated</p>" })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || updatedTmplID != 15 || updatedTmpl.Name != "Receipt" || updatedTmpl.DocumentNumberFormat != "REC-{seq}" || updatedTmpl.HTMLTemplate != "<p>Updated</p>" || updatedTmpl.ReplaceTags || (tmplUpdRes != int64(15) && tmplUpdRes != float64(15)) {
		t.Fatalf("update_document_template (no tag_ids) = (%#v, %v), id=%d updatedTmpl=%+v", tmplUpdRes, err, updatedTmplID, updatedTmpl)
	}

	tmplUpdTagsRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.update_document_template({ id = 15, name = "Receipt", tag_ids = {} })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || !updatedTmpl.ReplaceTags || len(updatedTmpl.TagIDs) != 0 || (tmplUpdTagsRes != int64(15) && tmplUpdTagsRes != float64(15)) {
		t.Fatalf("update_document_template (empty tag_ids) = (%#v, %v), updatedTmpl=%+v", tmplUpdTagsRes, err, updatedTmpl)
	}

	tmplGetRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local t = lariv.get_document_template({ id = 15 }); return t.name .. ":" .. t.document_number_format .. ":" .. t.html_template .. ":" .. #t.tag_ids .. ":" .. t.created_at .. ":" .. t.updated_at`,
		scriptenv.DefaultLimits,
	)
	if err != nil || tmplGetRes != "Invoice Template:INV-{seq}:<h1>{{.DocumentNumber}}</h1>:2:2026-12-07T10:00:00Z:2026-12-08T12:00:00Z" {
		t.Fatalf("get_document_template = (%#v, %v)", tmplGetRes, err)
	}

	tmplSearchRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local s = lariv.search_document_templates({ query = "Inv" }); return #s.results .. ":" .. s.results[1].name .. ":" .. s.results[1].document_number_format .. ":" .. #s.results[1].tag_ids`,
		scriptenv.DefaultLimits,
	)
	if err != nil || tmplSearchRes != "1:Invoice Template:INV-{seq}:1" {
		t.Fatalf("search_document_templates = (%#v, %v), want 1:Invoice Template:INV-{seq}:1", tmplSearchRes, err)
	}

	hitls := llmassistant.ListHITLBindings(app)
	var delDocBinding, delTagBinding, delTmplBinding *llmassistant.HITLBinding
	for i := range hitls {
		switch hitls[i].Name {
		case "delete_document":
			delDocBinding = &hitls[i]
		case "delete_document_tag":
			delTagBinding = &hitls[i]
		case "delete_document_template":
			delTmplBinding = &hitls[i]
		}
	}
	if delDocBinding == nil {
		t.Fatal("expected delete_document HITL binding")
	}
	if _, err := delDocBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive document id") {
		t.Errorf("delete_document missing id error = %v, want positive document id", err)
	}
	if _, err := delDocBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(7)}}); err != nil || deletedID != 7 {
		t.Errorf("delete_document valid id err=%v, deletedID=%d", err, deletedID)
	}

	if delTagBinding == nil {
		t.Fatal("expected delete_document_tag HITL binding")
	}
	if _, err := delTagBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive document tag id") {
		t.Errorf("delete_document_tag missing id error = %v, want positive document tag id", err)
	}
	if _, err := delTagBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(11)}}); err != nil || deletedTagID != 11 {
		t.Errorf("delete_document_tag valid id err=%v, deletedTagID=%d", err, deletedTagID)
	}

	if delTmplBinding == nil {
		t.Fatal("expected delete_document_template HITL binding")
	}
	if _, err := delTmplBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive document template id") {
		t.Errorf("delete_document_template missing id error = %v, want positive document template id", err)
	}
	if _, err := delTmplBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(15)}}); err != nil || deletedTmplID != 15 {
		t.Errorf("delete_document_template valid id err=%v, deletedTmplID=%d", err, deletedTmplID)
	}
}

func TestGetDocumentHTML(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}

	tmplID := int64(3)
	missingTmplID := int64(99)
	app.SetItem(documents.GetDocumentFunc(func(_ context.Context, id int64) (documents.Document, error) {
		switch id {
		case 1:
			return documents.Document{
				ID:             1,
				DocumentNumber: "DOC-1",
				Name:           "Lua Doc",
				Content:        "# Hello {{.target}}",
				LuaScript:      `return { target = "World" }`,
				TemplateID:     &tmplID,
			}, nil
		case 2:
			return documents.Document{
				ID:             2,
				DocumentNumber: "DOC-2",
				Name:           "Default Template Doc",
				Content:        "**Bold**",
			}, nil
		case 3:
			return documents.Document{
				ID:             3,
				DocumentNumber: "DOC-3",
				Name:           "Missing Template Doc",
				Content:        "Fallback",
				TemplateID:     &missingTmplID,
			}, nil
		default:
			return documents.Document{}, documents.NotFoundError{Message: "not found"}
		}
	}), "documents", "services", "get_document")

	app.SetItem(documents.GetDocumentTemplateFunc(func(_ context.Context, id int64) (documents.DocumentTemplate, error) {
		if id == tmplID {
			return documents.DocumentTemplate{
				ID:           tmplID,
				HTMLTemplate: `<article data-doc="{{.DocumentNumber}}">{{.Content}}</article>`,
			}, nil
		}
		return documents.DocumentTemplate{}, documents.NotFoundError{Message: "template not found"}
	}), "documents", "services", "get_document_template")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.get_document_html({ id = 1 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil {
		t.Fatalf("get_document_html(1): %v", err)
	}
	html, _ := res.(string)
	if !strings.Contains(html, `<article data-doc="DOC-1">`) || !strings.Contains(html, "Hello World") {
		t.Fatalf("get_document_html(1) = %q", html)
	}

	res, err = scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.get_document_html({ id = 2 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil {
		t.Fatalf("get_document_html(2): %v", err)
	}
	html, _ = res.(string)
	if !strings.Contains(html, "<!DOCTYPE html>") || !strings.Contains(html, "<strong>Bold</strong>") {
		t.Fatalf("get_document_html(2) = %q", html)
	}

	res, err = scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.get_document_html({ id = 3 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil {
		t.Fatalf("get_document_html(3): %v", err)
	}
	html, _ = res.(string)
	if !strings.Contains(html, "<!DOCTYPE html>") || !strings.Contains(html, "Fallback") {
		t.Fatalf("get_document_html(3) = %q", html)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.get_document_html({ id = 0 })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "positive document id") {
		t.Fatalf("get_document_html({ id = 0 }) error = %v, want positive document id", err)
	}
}
