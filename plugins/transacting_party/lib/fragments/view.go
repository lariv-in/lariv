package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

type pageKey struct{}

// Page holds the shell and body content for one response.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	Modal   bool
}

// WithPage stores page in ctx.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

// PageFrom reads Page from ctx.
func PageFrom(ctx context.Context) Page {
	p, _ := ctx.Value(pageKey{}).(Page)
	return p
}

// Crumb is one breadcrumb item.
type Crumb struct {
	Label string
	Href  string
}

// SidebarView holds stacked sidebar menus.
type SidebarView struct {
	Sections []SidebarSection
}

// SidebarSection is one <lariv-sidebar-menu> group.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarItem is one link inside a SidebarSection.
type SidebarItem struct {
	Title  string
	Href   string
	Active bool
}

// TransactingPartyRow is one row in the transacting party picker table.
type TransactingPartyRow struct {
	IDText string
	Name   string
	Kind   string
	Href   string
}

// PickerView drives PickerPage.
type PickerView struct {
	Action     string
	CreateHref string
	ForID      string
	Multi      bool
	Query      string
	Schema     string
	Sort       string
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

// FormView drives TransactingPartyForm.
type FormView struct {
	Title             string
	Action            string
	Cancel            string
	Submit            string
	Error             string
	CompanyID         string
	CompanyDisplay    string
	CompanyPickerHref string
	IndividualID      string
	IndividualDisplay string
	ContactPickerHref string
}
