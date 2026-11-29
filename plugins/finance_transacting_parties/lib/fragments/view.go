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

type SidebarItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []SidebarItem
}

type SidebarSection struct {
	Title string
	Items []SidebarItem
}

type SidebarView struct {
	Sections []SidebarSection
}

type TransactingPartyRow struct {
	Href string
	Name string
	Kind string
}

type ListView struct {
	Title      string
	StorageKey string
	Action     string
	Query      string
	Rows       []TransactingPartyRow
}

type DetailView struct {
	Title      string
	Name       string
	Kind       string
	PartyHref  string
	ExportHref string
}

type JournalSectionHTML struct {
	Title string
	HTML  string
}

type JournalView struct {
	Title      string
	ExportHref string
	Sections   []JournalSectionHTML
}
