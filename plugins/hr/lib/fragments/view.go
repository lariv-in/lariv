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

// SidebarItemView is one sidebar link or dropdown group.
type SidebarItemView struct {
	Title    string
	Href     string
	Icon     string
	Active   bool
	Open     bool
	Children []SidebarItemView
}

// SidebarSection groups sidebar links.
type SidebarSection struct {
	Title string
	Items []SidebarItemView
}

// Page is the data carried to document/nav/body rendering.
type Page struct {
	Title   string
	Sidebar templ.Component
	Crumbs  []Crumb
	Main    templ.Component
	Modal   bool
}

type ctxKey int

const pageKey ctxKey = iota

// WithPage attaches p to ctx for downstream fragment rendering.
func WithPage(ctx context.Context, p Page) context.Context {
	return context.WithValue(ctx, pageKey, p)
}

// PageFrom returns the Page attached to ctx by WithPage, or the zero Page.
func PageFrom(ctx context.Context) Page {
	if p, ok := ctx.Value(pageKey).(Page); ok {
		return p
	}
	return Page{}
}
