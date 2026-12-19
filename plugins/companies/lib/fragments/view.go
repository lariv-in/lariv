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
	Modal   bool // When true on a partial GET, Shell/Body wraps Main in <lariv-modal>.
}

// WithPage returns a derived context carrying page for fragment rendering.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

// PageFrom extracts the Page attached by WithPage, or a zero Page if absent.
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

// SidebarItem is one navigation link inside a SidebarSection.
type SidebarItem struct {
	Title  string
	Href   string
	Active bool
}

// CompanyRow is one row in the companies listing or picker table.
type CompanyRow struct {
	IDText       string
	Name         string
	AddressLine1 string
	AddressLine2 string
	City         string
	Pincode      string
	State        string
	Website      string
	GSTIN        string
	CIN          string
	PAN          string
	Phone        string
	Email        string
	Href         string
	EditHref     string
	DeleteHref   string
}

// SortHeader describes one sortable column header.
type SortHeader struct {
	Label string
	Href  string
	Dir   string
}

// ListView drives ListPage.
type ListView struct {
	Action      string
	CreateHref  string
	Query       string
	Schema      string
	Sort        string
	SortHeaders map[string]SortHeader
	Error       string
	Columns     []webcomponents.ColumnOption
	Enabled     map[string]bool
	Rows        []CompanyRow
	Page        int
	Pages       int
	PageSize    int
	PageHref    func(page int) string
}

// PickerView drives PickerPage.
type PickerView struct {
	Action     string
	CreateHref string
	ForID      string // Target foreign-key input ID notified when a row is selected.
	Multi      bool
	Query      string
	Schema     string
	Sort       string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Rows       []CompanyRow
	Page       int
	Pages      int
	PageSize   int
	PageHref   func(page int) string
}

// DetailView drives DetailPage.
type DetailView struct {
	IDText       string
	Name         string
	AddressLine1 string
	AddressLine2 string
	City         string
	Pincode      string
	State        string
	Website      string
	GSTIN        string
	CIN          string
	PAN          string
	Phone        string
	Email        string
	Logo         string
	BankAccount  string
	EditHref     string
	DeleteHref   string
}

// SelectOption is one <option> in a select input.
type SelectOption struct {
	Value    string
	Label    string
	Selected bool
}

// FormView drives CompanyForm.
type FormView struct {
	Title              string
	Action             string
	Cancel             string
	DeleteHref         string
	Submit             string
	Error              string
	Name               string
	AddressLine1       string
	AddressLine2       string
	City               string
	Pincode            string
	State              string
	StateOptions       []SelectOption
	Website            string
	GSTIN              string
	CIN                string
	PAN                string
	Phone              string
	Email              string
	LogoID             string
	LogoDisplay        string
	LogoHref           string
	BankAccountID      string
	BankAccountDisplay string
	BankAccountHref    string
}

// DeleteView drives DeleteConfirm.
type DeleteView struct {
	Title   string
	Action  string
	Cancel  string
	Message string
	Error   string
}
