package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageContextKey struct{}

// Page holds the chrome and main content rendered by Shell, Nav, and Body.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
}

// WithPage stores page on ctx for retrieval by registered HTML fragment renderers.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

// PageFrom returns the Page attached to ctx, or a zero Page if none is present.
func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

// Crumb represents a single breadcrumb entry.
type Crumb struct {
	Label string
	Href  string
}

// SidebarItem represents a link or collapsible group inside a SidebarSection.
type SidebarItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []SidebarItem
}

// SidebarSection represents a titled menu block in the sidebar.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView supplies stacked sections for the Sidebar template.
type SidebarView struct {
	Sections []SidebarSection
}

// TransactingPartyRow holds display fields and link target for one table row.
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

// ListView configures the transacting parties index table rendered by ListPage.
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

// DetailView supplies read-only fields, party link, and XLSX export action for DetailPage.
type DetailView struct {
	Title      string
	Name       string
	Kind       string
	PartyHref  string
	PartyLabel string
	ExportHref string
}

// JournalSectionHTML holds a pre-rendered HTML section contributed by a peer plugin.
type JournalSectionHTML struct {
	Title string
	HTML  string
}

// JournalView supplies formatted summary totals, export link, and peer sections for JournalPage.
type JournalView struct {
	Title          string
	ExportHref     string
	Currency       string
	MinorUnit      int
	InvoicedAmount string
	PaidAmount     string
	PendingAmount  string
	Sections       []JournalSectionHTML
}
