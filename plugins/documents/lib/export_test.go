package lib

import (
	"strings"
	"testing"
	"time"
)

func TestRenderDocumentHTMLDefaultTemplate(t *testing.T) {
	issued := time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)
	doc := Document{
		ID:             1,
		DocumentNumber: "DOC-2026-001",
		IssuedDate:     &issued,
		Content:        "# Hello World\n\nThis is **bold** and <script>alert(1)</script>.",
	}
	out, err := RenderDocumentHTML(doc, "")
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	if !strings.Contains(out, "<title>DOC-2026-001</title>") {
		t.Errorf("missing document number in title: %s", out)
	}
	if !strings.Contains(out, `<div class="doc-number">DOC-2026-001</div>`) {
		t.Errorf("missing document number in header: %s", out)
	}
	if !strings.Contains(out, `<div class="issued-date">Issued: 2026-12-07</div>`) {
		t.Errorf("missing issued date in header: %s", out)
	}
	if !strings.Contains(out, "<h1") || !strings.Contains(out, "<strong>bold</strong>") {
		t.Errorf("missing rendered markdown HTML: %s", out)
	}
	if strings.Contains(out, "<script>") {
		t.Errorf("unsafe script tag was not stripped: %s", out)
	}
}

func TestRenderDocumentHTMLCustomTemplate(t *testing.T) {
	doc := Document{
		DocumentNumber: "INV-42",
		Content:        "- Item A\n- Item B",
	}
	tmpl := `<article data-num="{{.DocumentNumber}}">{{.Content}}</article>`
	out, err := RenderDocumentHTML(doc, tmpl)
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	if !strings.Contains(out, `<article data-num="INV-42">`) {
		t.Errorf("missing custom template wrapper: %s", out)
	}
	if !strings.Contains(out, "<li>Item A") || !strings.Contains(out, "<li>Item B</li>") {
		t.Errorf("missing rendered list item: %s", out)
	}
}

func TestRenderDocumentHTMLInvalidTemplate(t *testing.T) {
	_, err := RenderDocumentHTML(Document{DocumentNumber: "DOC-1"}, "{{.DocumentNumber")
	if err == nil {
		t.Fatal("expected error for invalid template syntax")
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		in   string
		ext  string
		want string
	}{
		{"DOC-001", "html", "DOC-001.html"},
		{"DOC / 2026 #1", ".html", "DOC-2026-1.html"},
		{"   ", "html", "document.html"},
	}
	for _, tc := range cases {
		if got := sanitizeFilename(tc.in, tc.ext); got != tc.want {
			t.Errorf("sanitizeFilename(%q, %q) = %q, want %q", tc.in, tc.ext, got, tc.want)
		}
	}
}
