package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestDocumentsMarkup(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("document_number", []webcomponents.ColumnSpec{
		{Key: "id", Label: "ID"},
		{Key: "document_number", Label: "Document Number"},
		{Key: "created_at", Label: "Created"},
		{Key: "updated_at", Label: "Updated"},
	})
	var buf bytes.Buffer
	err := ListPage(ListView{
		Action:             "/dashboard/documents",
		CreateHref:         "/dashboard/documents/create",
		DocumentNumberHref: "/dashboard/documents?sort=DocumentNumber",
		Columns:            cols,
		Enabled:            enabled,
		Rows: []DocumentRow{{
			IDText:         "5",
			DocumentNumber: "DOC-005",
			Href:           "/dashboard/documents/5",
			DeleteHref:     "/dashboard/documents/5/delete",
		}},
		Page:  1,
		Pages: 1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	listHTML := buf.String()
	if !strings.Contains(listHTML, "DOC-005") {
		t.Errorf("missing document row: %s", listHTML)
	}

	buf.Reset()
	err = DetailPage(DetailView{
		Title:               "DOC-005",
		Action:              "/dashboard/documents/5",
		DocumentNumber:      "DOC-005",
		RevisionNumber:      "2",
		IssuedDate:          "2026-12-07",
		Content:             "# Heading",
		SavedDocumentNumber: "DOC-005",
		SavedRevisionNumber: "2",
		SavedIssuedDate:     "2026-12-07",
		SavedContent:        "# Heading",
		DeleteHref:          "/dashboard/documents/5/delete",
		ExportHTMLHref:      "/dashboard/documents/5/export/html",
		ExportHTMLFilename:  "DOC-005.html",
		PrintHTMLHref:       "/dashboard/documents/5/export/html?inline=1",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	detailHTML := buf.String()
	for _, want := range []string{
		`<lariv-document-dirty-form>`,
		`<lariv-button-submit form="document-detail-form" fit label="Save" disabled></lariv-button-submit>`,
		`<lariv-document-print-button src="/dashboard/documents/5/export/html?inline=1" icon="file-type-pdf" aria-label="Export PDF" title="Export PDF" shape="square" variant="plain"></lariv-document-print-button>`,
		`<lariv-form id="document-detail-form" method="POST" action="/dashboard/documents/5">`,
		`<lariv-input-text name="document_number" label="Document Number" value="DOC-005"></lariv-input-text>`,
		`<lariv-input-text name="revision_number" label="Revision Number" value="2"></lariv-input-text>`,
		`<lariv-input-date name="issued_date" label="Issued Date" value="2026-12-07"></lariv-input-date>`,
		`<lariv-document-content-editor>`,
		`<lariv-milkdown-crepe name="content" label="Content (Rich Text)" value="# Heading" placeholder="Write your document in Markdown..." no-tabs></lariv-milkdown-crepe>`,
		`<lariv-input-code-textarea label="Content (Markdown)" language="markdown" value="# Heading" placeholder="Write your document in Markdown..."></lariv-input-code-textarea>`,
		`<lariv-document-info-tooltip label="Lua Script info"`,
	} {
		if !strings.Contains(detailHTML, want) {
			t.Errorf("missing %q in DetailPage:\n%s", want, detailHTML)
		}
	}
	if strings.Contains(detailHTML, "Export HTML") {
		t.Errorf("DetailPage should not render Export HTML button:\n%s", detailHTML)
	}

	buf.Reset()
	err = DetailPage(DetailView{
		Title:                    "DOC-005",
		Action:                   "/dashboard/documents/5",
		DocumentNumber:           "DOC-005",
		ExportHTMLHref:           "/dashboard/documents/5/export/html",
		ExportStandaloneHTMLHref: "/dashboard/documents/5/export/html?standalone=1",
		ExportHTMLFilename:       "DOC-005.html",
		PrintHTMLHref:            "/dashboard/documents/5/export/html?inline=1",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	standaloneHTML := buf.String()
	wantBtn := `<lariv-button-download href="/dashboard/documents/5/export/html?standalone=1" download="DOC-005.html" icon="file-type-html" aria-label="Export Standalone HTML" title="Export Standalone HTML" shape="square" variant="plain"></lariv-button-download>`
	if !strings.Contains(standaloneHTML, wantBtn) {
		t.Errorf("DetailPage missing standalone HTML export button %q:\n%s", wantBtn, standaloneHTML)
	}
	if strings.Contains(detailHTML, "<iframe") {
		t.Errorf("DetailPage should not render an iframe:\n%s", detailHTML)
	}
	if strings.Contains(detailHTML, "/edit") {
		t.Errorf("DetailPage should not link to an edit page:\n%s", detailHTML)
	}

	buf.Reset()
	err = DetailPage(DetailView{
		Title:               "DOC-005",
		Action:              "/dashboard/documents/5",
		Error:               "Document number is required.",
		DocumentNumber:      "",
		IssuedDate:          "2026-12-08",
		Content:             "# Updated",
		SavedDocumentNumber: "DOC-005",
		SavedIssuedDate:     "2026-12-07",
		SavedContent:        "# Heading",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	detailErrHTML := buf.String()
	for _, want := range []string{
		`message="Document number is required."`,
		`data-saved-value="DOC-005"`,
		`data-saved-value="2026-12-07"`,
		`data-saved-value="# Heading"`,
	} {
		if !strings.Contains(detailErrHTML, want) {
			t.Errorf("missing %q in DetailPage error render:\n%s", want, detailErrHTML)
		}
	}

	buf.Reset()
	err = DocumentForm(FormView{
		Title:          "New document",
		Action:         "/dashboard/documents/create",
		Submit:         "Create",
		DocumentNumber: "DOC-005",
		RevisionNumber: "1",
		IssuedDate:     "2026-12-07",
		Content:        "Hello",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	formHTML := buf.String()
	if !strings.Contains(formHTML, `<lariv-document-template-sync`) {
		t.Errorf("missing lariv-document-template-sync wrapper:\n%s", formHTML)
	}
	if !strings.Contains(formHTML, `<lariv-input-foreign-key id="template" name="template_id" label="Document Template"`) {
		t.Errorf("missing template_id foreign-key input:\n%s", formHTML)
	}
	if !strings.Contains(formHTML, `<lariv-input-text id="document_number" name="document_number" label="Document Number" value="DOC-005"`) {
		t.Errorf("missing document_number input:\n%s", formHTML)
	}
	if !strings.Contains(formHTML, `<lariv-input-text name="revision_number" label="Revision Number" value="1"`) {
		t.Errorf("missing revision_number input:\n%s", formHTML)
	}
	if !strings.Contains(formHTML, `<lariv-input-date name="issued_date" label="Issued Date" value="2026-12-07"></lariv-input-date>`) {
		t.Errorf("missing issued_date input:\n%s", formHTML)
	}
	if !strings.Contains(formHTML, `<lariv-milkdown-crepe name="content" label="Content (Rich Text)" value="Hello"`) || !strings.Contains(formHTML, `<lariv-input-code-textarea label="Content (Markdown)" language="markdown" value="Hello"`) {
		t.Errorf("missing dual content editor inputs:\n%s", formHTML)
	}

	buf.Reset()
	err = PreferencesForm(PreferencesView{
		Action:                 "/dashboard/documents/preferences",
		DefaultTemplateID:      "1",
		DefaultTemplateDisplay: "Default",
		DefaultTemplateHref:    "/dashboard/document-templates/select",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	prefsHTML := buf.String()
	if !strings.Contains(prefsHTML, `<lariv-input-foreign-key id="default_template" name="default_template_id" label="Default Document Template" value="1" display="Default" href="/dashboard/document-templates/select"`) {
		t.Errorf("missing default_template_id foreign-key input:\n%s", prefsHTML)
	}

	buf.Reset()
	err = TemplateForm(TemplateFormView{
		Title:                "New template",
		Action:               "/dashboard/document-templates/create",
		Submit:               "Create",
		Name:                 "Invoice",
		DocumentNumberFormat: "INV-{{YYYY}}-{{SEQ}}",
		HTMLTemplate:         "<html>{{.DocumentNumber}}</html>",
		DefaultContent:       "# Invoice",
		DefaultLuaScript:     "return { title = 'Invoice' }",
		TagsJSON:             "[]",
		TagsHref:             "/dashboard/document-tags/select",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	tmplFormHTML := buf.String()
	for _, want := range []string{
		`<lariv-input-text name="name" label="Name" value="Invoice" required>`,
		`<lariv-input-text name="document_number_format" label="Document Number Format" value="INV-{{YYYY}}-{{SEQ}}"`,
		`<lariv-input-many-to-many id="template_tags" name="tags" label="Tags"`,
		`<lariv-input-code-textarea name="html_template" label="HTML Export Template" language="html"`,
		`<lariv-input-code-textarea name="default_lua_script" language="lua" value="return { title = &#39;Invoice&#39; }"`,
		`<lariv-input-code-textarea name="default_content" label="Default Markdown Content" language="markdown" value="# Invoice"`,
	} {
		if !strings.Contains(tmplFormHTML, want) {
			t.Errorf("TemplateForm missing %q:\n%s", want, tmplFormHTML)
		}
	}

	buf.Reset()
	err = TemplateDetail(TemplateDetailView{
		IDText:               "3",
		Name:                 "Invoice",
		DocumentNumberFormat: "INV-{{YYYY}}-{{SEQ}}",
		DefaultContent:       "# Invoice",
		DefaultLuaScript:     "return { title = 'Invoice' }",
		DuplicateAction:      "/dashboard/document-templates/3/duplicate",
		EditHref:             "/dashboard/document-templates/3/edit",
		DeleteHref:           "/dashboard/document-templates/3/delete",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	tmplDetailHTML := buf.String()
	if !strings.Contains(tmplDetailHTML, `<lariv-button-post slot="actions" action="/dashboard/document-templates/3/duplicate" icon="copy" aria-label="Duplicate" title="Duplicate" shape="square" variant="plain"></lariv-button-post>`) {
		t.Errorf("TemplateDetail missing duplicate button:\n%s", tmplDetailHTML)
	}
	for _, want := range []string{
		`<lariv-input-code-textarea label="Default Lua Script" language="lua" value="return { title = &#39;Invoice&#39; }" disabled></lariv-input-code-textarea>`,
		`<lariv-input-code-textarea label="Default Markdown Content" language="markdown" value="# Invoice" disabled></lariv-input-code-textarea>`,
	} {
		if !strings.Contains(tmplDetailHTML, want) {
			t.Errorf("TemplateDetail missing %q:\n%s", want, tmplDetailHTML)
		}
	}

	buf.Reset()
	if err := DetailPage(DetailView{
		Title:             "DOC-005",
		Action:            "/dashboard/documents/5",
		AutosaveAction:    "/dashboard/documents/5/autosave",
		PreviewAction:     "/dashboard/documents/preview",
		ExpectedUpdatedAt: "2026-12-08T10:00:00Z",
		DocumentNumber:    "DOC-005",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	autosaveHTML := buf.String()
	for _, want := range []string{
		`<lariv-document-dirty-form autosave-action="/dashboard/documents/5/autosave">`,
		`data-autosave-status`,
		`<lariv-input-text name="expected_updated_at" value="2026-12-08T10:00:00Z" hidden></lariv-input-text>`,
		`<lariv-window-panes storage-key="documents:detail-panes">`,
		`<div data-pane="wysiwyg" data-label="Content (Rich Text)">`,
		`<div data-pane="preview" data-label="Preview">`,
		`<lariv-document-preview-tab preview-action="/dashboard/documents/preview"></lariv-document-preview-tab>`,
		`<div data-pane="markdown" data-label="Content (Markdown)" data-enabled="false">`,
		`<div data-pane="lua" data-label="Lua Script" data-enabled="false">`,
	} {
		if !strings.Contains(autosaveHTML, want) {
			t.Errorf("missing %q in autosave DetailPage:\n%s", want, autosaveHTML)
		}
	}

	buf.Reset()
	if err := HistoryPage(HistoryView{
		Title:       "DOC-005 History",
		PruneAction: "/dashboard/documents/5/history/prune",
		Pruned:      true,
		Page:        1,
		Pages:       1,
		PageSize:    12,
		Rows: []RevisionRow{
			{
				IDText:         "9",
				CreatedAt:      "2026-12-08 10:00",
				Source:         "autosave",
				Author:         "User #1",
				DocumentNumber: "DOC-005",
				IssuedDate:     "2026-12-08",
				Href:           "/dashboard/documents/5/history/9",
			},
		},
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	histHTML := buf.String()
	for _, want := range []string{
		`<lariv-button-post`,
		`action="/dashboard/documents/5/history/prune"`,
		`Autosave revisions have been pruned.`,
		`href="/dashboard/documents/5/history/9"`,
		`autosave`,
	} {
		if !strings.Contains(histHTML, want) {
			t.Errorf("missing %q in HistoryPage:\n%s", want, histHTML)
		}
	}
	if strings.Contains(histHTML, "Back to Document") {
		t.Errorf("HistoryPage should not contain Back to Document button:\n%s", histHTML)
	}

	buf.Reset()
	if err := HistoryDetailPage(HistoryDetailView{
		Title:          "Revision #9",
		RestoreAction:  "/dashboard/documents/5/history/9/restore",
		CreatedAt:      "2026-12-08 10:00",
		Source:         "autosave",
		Author:         "User #1",
		DocumentNumber: "DOC-005",
		IssuedDate:     "2026-12-08",
		Content:        "# Hello",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	histDetailHTML := buf.String()
	for _, want := range []string{
		`<lariv-button-post`,
		`action="/dashboard/documents/5/history/9/restore"`,
		`Restore this version`,
		`readonly`,
	} {
		if !strings.Contains(histDetailHTML, want) {
			t.Errorf("missing %q in HistoryDetailPage:\n%s", want, histDetailHTML)
		}
	}
	if strings.Contains(histDetailHTML, "Back to History") {
		t.Errorf("HistoryDetailPage should not contain Back to History button:\n%s", histDetailHTML)
	}
}
