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

func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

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

type SidebarSection struct {
	Title string
	Items []SidebarItem
}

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
}

// SortHeader describes one sortable column header.
type SortHeader struct {
	Label string
	Href  string
	Dir   string
}

// PageLink is one numbered pagination link.
type PageLink struct {
	Label   string
	Href    string
	Current bool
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
	PageLinks   []PageLink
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
	Rows       []CompanyRow
	Page       int
	Pages      int
	PageLinks  []PageLink
}

// MemberRow is one member entry on DetailPage.
type MemberRow struct {
	IDText     string
	Label      string
	UserHref   string
	OwnedBy    bool
	IsSelf     bool
	RemoveHref string
}

// DetailView drives DetailPage.
type DetailView struct {
	IDText        string
	Name          string
	AddressLine1  string
	AddressLine2  string
	City          string
	Pincode       string
	State         string
	Website       string
	GSTIN         string
	CIN           string
	PAN           string
	Phone         string
	Email         string
	IsOwner       bool
	EditHref      string
	DeleteHref    string
	AddMemberHref string
	Members       []MemberRow
	MemberError   string
	MemberEmail   string
}

// SelectOption is one <option> in a select input.
type SelectOption struct {
	Value    string
	Label    string
	Selected bool
}

// FormView drives CompanyForm.
type FormView struct {
	Title        string
	Action       string
	Cancel       string
	DeleteHref   string
	Submit       string
	Error        string
	Name         string
	AddressLine1 string
	AddressLine2 string
	City         string
	Pincode      string
	State        string
	StateOptions []SelectOption
	Website      string
	GSTIN        string
	CIN          string
	PAN          string
	Phone        string
	Email        string
}

// DeleteView drives DeleteConfirm.
type DeleteView struct {
	Title   string
	Action  string
	Cancel  string
	Message string
	Error   string
}
