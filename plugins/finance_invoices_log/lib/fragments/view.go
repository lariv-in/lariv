package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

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

type SortHeader struct {
	Label string
	Dir   string
	Href  string
}

type LogRow struct {
	ID    string
	Href  string
	Time  string
	Table string
	Kind  string
	User  string
}

type LogListView struct {
	Title        string
	StorageKey   string
	FilterAction string
	Query        string
	Schema       string
	Sort         string
	Error        string
	Columns      []webcomponents.ColumnOption
	Enabled      map[string]bool
	Rows         []LogRow
	Page         int
	PageSize     int
	Pages        int
	PrevHref     string
	NextHref     string
	SortWhen     SortHeader
	SortTable    SortHeader
	SortKind     SortHeader
}
