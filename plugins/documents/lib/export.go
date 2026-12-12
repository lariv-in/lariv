package lib

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"strings"
	texttemplate "text/template"
	"time"
	"unicode"

	"github.com/lariv-in/lariv/core"
	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
)

// TemplateData is the input passed to the document HTML export template.
type TemplateData struct {
	DocumentNumber string
	Name           string
	RevisionNumber string
	IssuedDate     string
	Content        template.HTML
}

// RenderDocumentHTML executes doc.LuaScript (if any), feeds the resulting Go
// value into text/template using doc.Content as the Markdown template, compiles
// the resulting Markdown to safe HTML, and executes tmplStr (or DefaultHTMLTemplate).
func RenderDocumentHTML(ctx context.Context, app *core.App, doc Document, tmplStr string) (string, error) {
	source := strings.TrimSpace(tmplStr)
	if source == "" {
		source = DefaultHTMLTemplateForApp(app)
	}
	tmpl, err := template.New("document").Parse(source)
	if err != nil {
		return "", fmt.Errorf("parse html template: %w", err)
	}

	ttl, maxEntries := documentsLuaCacheSettings(app)
	return renderDocumentHTMLWithCache(ctx, defaultLuaCache, ttl, maxEntries, doc, tmpl)
}

func renderDocumentHTMLWithCache(ctx context.Context, cache *luaCompileCache, ttl time.Duration, maxEntries int, doc Document, htmlTmpl *template.Template) (string, error) {
	luaCtx, err := evalDocumentLua(ctx, cache, ttl, maxEntries, doc.LuaScript)
	if err != nil {
		return "", err
	}

	mdTmpl, err := texttemplate.New("markdown").Parse(doc.Content)
	if err != nil {
		return "", fmt.Errorf("parse markdown template: %w", err)
	}
	var mdBuf bytes.Buffer
	if err := mdTmpl.Execute(&mdBuf, luaCtx); err != nil {
		return "", fmt.Errorf("execute markdown template: %w", err)
	}

	renderedMarkdown := larivmarkdown.RenderSafe(mdBuf.String())
	var issuedDate string
	if doc.IssuedDate != nil {
		issuedDate = doc.IssuedDate.UTC().Format("2006-01-02")
	}
	var buf bytes.Buffer
	if err := htmlTmpl.Execute(&buf, TemplateData{
		DocumentNumber: doc.DocumentNumber,
		Name:           doc.Name,
		RevisionNumber: doc.RevisionNumber,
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
