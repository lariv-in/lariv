package fragments

import (
	"context"

	"github.com/a-h/templ"
)

// Crumb is one breadcrumb.
type Crumb struct {
	Label string
	Href  string
}

// Page is the state a document or body fragment renders.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	Modal   bool
}

type pageKey struct{}

// WithPage returns a child context carrying p.
func WithPage(ctx context.Context, p Page) context.Context {
	return context.WithValue(ctx, pageKey{}, &p)
}

// PageFrom returns the page stored by WithPage, or the zero Page.
func PageFrom(ctx context.Context) Page {
	p, _ := ctx.Value(pageKey{}).(*Page)
	if p == nil {
		return Page{}
	}
	return *p
}

// FormView drives the archive sync upload form.
type FormView struct {
	Title       string
	Action      string
	Submit      string
	Error       string
	Cancel      string
	Message     string
	FileAccept  string
	ProgressID  string
	ProgressURL string
}

// ResultRow is one line of a sync result.
type ResultRow struct {
	Label string
	Value string
}

// ArchiveResultView is the result shown after an archive sync.
type ArchiveResultView struct {
	Title  string
	Format string
	Rows   []ResultRow
	Back   string
}
