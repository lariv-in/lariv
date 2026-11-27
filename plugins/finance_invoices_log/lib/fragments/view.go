package fragments

import (
	"context"

	"github.com/a-h/templ"
)

type pageContextKey struct{}

type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
}

func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

type Crumb struct {
	Label string
	Href  string
}

type LogRow struct {
	ID      string
	Time    string
	Table   string
	Kind    string
	Summary string
}

type LogListView struct {
	Title      string
	StorageKey string
	Rows       []LogRow
}
