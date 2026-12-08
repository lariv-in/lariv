package lib

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"unicode"

	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
)

// TemplateData is the input passed to the document HTML export template.
type TemplateData struct {
	DocumentNumber string
	IssuedDate     string
	Content        template.HTML
}

// RenderDocumentHTML renders a Document's Markdown content to safe HTML and
// executes the configured html/template (or DefaultHTMLTemplate when empty).
func RenderDocumentHTML(doc Document, tmplStr string) (string, error) {
	source := strings.TrimSpace(tmplStr)
	if source == "" {
		source = DefaultHTMLTemplate
	}
	tmpl, err := template.New("document").Parse(source)
	if err != nil {
		return "", fmt.Errorf("parse html template: %w", err)
	}
	renderedMarkdown := larivmarkdown.RenderSafe(doc.Content)
	var issuedDate string
	if doc.IssuedDate != nil {
		issuedDate = doc.IssuedDate.UTC().Format("2006-01-02")
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, TemplateData{
		DocumentNumber: doc.DocumentNumber,
		IssuedDate:     issuedDate,
		Content:        template.HTML(renderedMarkdown),
	}); err != nil {
		return "", fmt.Errorf("execute html template: %w", err)
	}
	return buf.String(), nil
}

func sanitizeFilename(docNumber, ext string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.TrimSpace(docNumber) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.':
			b.WriteRune(r)
			prevDash = false
		case r == '-' || unicode.IsSpace(r):
			if !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	base := strings.Trim(b.String(), ".-")
	if base == "" {
		base = "document"
	}
	return base + "." + strings.TrimPrefix(ext, ".")
}
