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

// WithPage returns a copy of ctx carrying page for fragment rendering.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

// PageFrom returns the Page attached to ctx, or a zero Page if absent.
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

// SidebarSection is one titled group of navigation links in the sidebar.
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

// BankAccountRow is one row in the bank accounts listing or picker table.
type BankAccountRow struct {
	IDText        string
	Name          string
	AccountNumber string
	IFSC          string
	Bank          string
	Href          string
	EditHref      string
	DeleteHref    string
}

// ListView drives ListPage.
type ListView struct {
	Action     string
	CreateHref string
	Query      string
	Schema     string
	Sort       string
	NameHref   string
	AcctHref   string
	IFSCHref   string
	BankHref   string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Rows       []BankAccountRow
	Page       int
	Pages      int
	PageSize   int
	PrevHref   string
	NextHref   string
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
	NameHref   string
	AcctHref   string
	IFSCHref   string
	BankHref   string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Rows       []BankAccountRow
	Page       int
	Pages      int
	PageSize   int
	PrevHref   string
	NextHref   string
}

// DetailView drives DetailPage.
type DetailView struct {
	IDText        string
	Name          string
	AccountNumber string
	IFSC          string
	Bank          string
	Branch        string
	EditHref      string
}

// FormView drives AccountForm.
type FormView struct {
	Title         string
	Action        string
	Cancel        string
	DeleteHref    string
	Submit        string
	Error         string
	Name          string
	AccountNumber string
	IFSC          string
	IFSCDisplay   string
	IFSCPicker    string
}

// DeleteView drives DeleteConfirm.
type DeleteView struct {
	Title   string
	Action  string
	Cancel  string
	Message string
	Error   string
}

// BankRow is one row in the IFSC picker table.
type BankRow struct {
	IFSC    string
	Bank    string
	Branch  string
	City    string
	Display string
}

// BankPickerView drives BankPickerPage.
type BankPickerView struct {
	Action     string
	ForID      string
	Query      string
	Schema     string
	Sort       string
	IFSCHref   string
	BankHref   string
	BranchHref string
	CityHref   string
	Error      string
	Rows       []BankRow
	Page       int
	Pages      int
	PageSize   int
	PrevHref   string
	NextHref   string
}
