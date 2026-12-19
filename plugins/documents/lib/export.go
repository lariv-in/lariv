package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"sort"
	"strings"
	texttemplate "text/template"
	"time"
	"unicode"

	"github.com/lariv-in/lariv/core"
	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
)

const (
	busTextTemplatePatches = "text_template_patches"
	busHTMLTemplatePatches = "html_template_patches"
)

// TextTemplatePatchFunc customizes a parsed document Markdown text/template before execution.
type TextTemplatePatchFunc = func(ctx context.Context, app *core.App, tmpl *texttemplate.Template) error

// HTMLTemplatePatchFunc customizes a parsed document html/template before execution.
type HTMLTemplatePatchFunc = func(ctx context.Context, app *core.App, tmpl *template.Template) error

func seedTemplateExtensions(app *core.App) {
	if app == nil {
		return
	}
	if _, ok := app.GetItem[*map[string]any](BusNamespace, busTextTemplatePatches); !ok {
		app.SetItem(&map[string]any{}, BusNamespace, busTextTemplatePatches)
	}
	if _, ok := app.GetItem[*map[string]any](BusNamespace, busHTMLTemplatePatches); !ok {
		app.SetItem(&map[string]any{}, BusNamespace, busHTMLTemplatePatches)
	}
}

// RegisterTextTemplatePatch registers a named text/template patcher on app.
func RegisterTextTemplatePatch(app *core.App, key string, fn TextTemplatePatchFunc) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if strings.TrimSpace(key) == "" {
		return errors.New("text template patch key is required")
	}
	if fn == nil {
		return errors.New("text template patch function is nil")
	}
	seedTemplateExtensions(app)
	app.SetItem(fn, BusNamespace, busTextTemplatePatches, key)
	return nil
}

// RegisterHTMLTemplatePatch registers a named html/template patcher on app.
func RegisterHTMLTemplatePatch(app *core.App, key string, fn HTMLTemplatePatchFunc) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if strings.TrimSpace(key) == "" {
		return errors.New("html template patch key is required")
	}
	if fn == nil {
		return errors.New("html template patch function is nil")
	}
	seedTemplateExtensions(app)
	app.SetItem(fn, BusNamespace, busHTMLTemplatePatches, key)
	return nil
}

func applyTemplatePatches[T any](ctx context.Context, app *core.App, collection string, tmpl T) error {
	if app == nil {
		return nil
	}
	coll, ok := app.GetItem[*map[string]any](BusNamespace, collection)
	if !ok || coll == nil || len(*coll) == 0 {
		return nil
	}
	keys := make([]string, 0, len(*coll))
	for k := range *coll {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if fn, ok := (*coll)[k].(func(context.Context, *core.App, T) error); ok && fn != nil {
			if err := fn(ctx, app, tmpl); err != nil {
				return fmt.Errorf("apply template patch %q: %w", k, err)
			}
		}
	}
	return nil
}

// TemplateData is the input passed to the document HTML export template.
type TemplateData struct {
	DocumentNumber string
	Name           string
	RevisionNumber string
	// IssuedDate is formatted as YYYY-MM-DD in UTC, or empty when unset.
	IssuedDate string
	// Content holds sanitized HTML compiled from the Markdown template via larivmarkdown.RenderSafe.
	Content template.HTML
}

// RenderDocumentHTML executes doc.LuaScript (if any), feeds the resulting Go
// value into text/template using doc.Content as the Markdown template, compiles
// the resulting Markdown to safe HTML, and executes tmplStr (or DefaultHTMLTemplateForApp).
// Registered text_template_patches and html_template_patches are applied in lexical key order.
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
	return renderDocumentHTMLWithCache(ctx, app, defaultLuaCache, ttl, maxEntries, doc, tmpl)
}

func renderDocumentHTMLWithCache(ctx context.Context, app *core.App, cache *luaCompileCache, ttl time.Duration, maxEntries int, doc Document, htmlTmpl *template.Template) (string, error) {
	luaCtx, err := evalDocumentLua(ctx, app, cache, ttl, maxEntries, doc.LuaScript)
	if err != nil {
		return "", err
	}

	mdTmpl, err := texttemplate.New("markdown").Parse(doc.Content)
	if err != nil {
		return "", fmt.Errorf("parse markdown template: %w", err)
	}
	if err := applyTemplatePatches(ctx, app, busTextTemplatePatches, mdTmpl); err != nil {
		return "", err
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
	clonedHTML, err := htmlTmpl.Clone()
	if err != nil {
		return "", fmt.Errorf("clone html template: %w", err)
	}
	if err := applyTemplatePatches(ctx, app, busHTMLTemplatePatches, clonedHTML); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := clonedHTML.Execute(&buf, TemplateData{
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

// sanitizeFilename builds a download filename safe for Content-Disposition, falling back to "document.<ext>".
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
