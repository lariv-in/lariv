package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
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

// SortHeader describes one sortable column header.
type SortHeader struct {
	Label string
	Href  string
	Dir   string
}

func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

type ListView struct {
	Title      string
	StorageKey string
	Action     string
	CreateHref string
	Query      string
	Schema     string
	Sort       string
	SortName   SortHeader
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Rows       []TransactingPartyRow
	Page       int
	PageSize   int
	Pages      int
	PrevHref   string
	NextHref   string
}

type DetailView struct {
	Title      string
	Name       string
	Kind       string
	PartyHref  string
	PartyLabel string
	ExportHref string
}

type JournalSectionHTML struct {
	Title string
	HTML  string
}

type JournalView struct {
	Title          string
	ExportHref     string
	InvoicedAmount string
	PaidAmount     string
	PendingAmount  string
	Sections       []JournalSectionHTML
}
