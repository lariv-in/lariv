package fragments

import (
	"context"

	"github.com/a-h/templ"
)

const (
	FragDocument = "lariv.mdbook.document"
	FragNav      = "lariv.mdbook.nav"
	FragBody     = "lariv.mdbook.body"
)

type pageKey struct{}

// Crumb is one breadcrumb item.
type Crumb struct {
	Label string
	Href  string
}

// MenuItem is one sidebar item.
type MenuItem struct {
	Title  string
	Href   string
	Active bool
}

// Page carries rendering state for mdbook pages.
type Page struct {
	Title  string
	Menu   MenuItem
	Crumbs []Crumb
	Main   templ.Component
}

func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

func PageFrom(ctx context.Context) Page {
	p, _ := ctx.Value(pageKey{}).(Page)
	return p
}

// PrefsView drives PrefsPage.
type PrefsView struct {
	Action        string
	BuildAction   string
	SourceID      string
	SourceDisplay string
	OutputID      string
	OutputDisplay string
	PickerHref    string
	URLPrefix     string
	BuildOnServe  bool
	Error         string
	Notice        string
}
