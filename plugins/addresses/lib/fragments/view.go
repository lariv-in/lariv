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

// AddressRow is one row in the addresses listing or picker table.
type AddressRow struct {
	IDText     string
	Label      string
	Line1      string
	City       string
	PinCode    string
	District   string
	StateName  string
	Href       string
	EditHref   string
	DeleteHref string
}

// ListView drives ListPage.
type ListView struct {
	Action       string
	CreateHref   string
	Query        string
	Schema       string
	Sort         string
	LabelHref    string
	CityHref     string
	PinHref      string
	DistrictHref string
	StateHref    string
	Error        string
	Columns      []webcomponents.ColumnOption
	Enabled      map[string]bool
	Rows         []AddressRow
	Page         int
	Pages        int
	PageSize     int
	PrevHref     string
	NextHref     string
}

// PickerView drives PickerPage.
type PickerView struct {
	Action       string
	CreateHref   string
	ForID        string
	Multi        bool
	Query        string
	Schema       string
	Sort         string
	LabelHref    string
	CityHref     string
	PinHref      string
	DistrictHref string
	StateHref    string
	Error        string
	Columns      []webcomponents.ColumnOption
	Enabled      map[string]bool
	Rows         []AddressRow
	Page         int
	Pages        int
	PageSize     int
	PrevHref     string
	NextHref     string
}

// DetailView drives DetailPage.
type DetailView struct {
	IDText    string
	Label     string
	Line1     string
	Line2     string
	Landmark  string
	City      string
	PinCode   string
	Office    string
	District  string
	StateName string
	EditHref  string
}

// FormView drives AddressForm.
type FormView struct {
	Title          string
	Action         string
	Cancel         string
	DeleteHref     string
	Submit         string
	Error          string
	Label          string
	Line1          string
	Line2          string
	Landmark       string
	City           string
	PinCode        string
	PinCodeDisplay string
	PinCodePicker  string
}

// DeleteView drives DeleteConfirm.
type DeleteView struct {
	Title   string
	Action  string
	Cancel  string
	Message string
	Error   string
}

// PinCodeRow is one row in the pin codes list or picker table.
type PinCodeRow struct {
	PinCode  string
	Office   string
	District string
	State    string
	Delivery string
	Display  string
}

// PinCodeListView drives PinCodeListPage.
type PinCodeListView struct {
	Action          string
	PreferencesHref string
	Query           string
	Schema          string
	Sort            string
	PinHref         string
	OfficeHref      string
	DistrictHref    string
	StateHref       string
	Error           string
	Rows            []PinCodeRow
	Page            int
	Pages           int
	PageSize        int
	PrevHref        string
	NextHref        string
}

// PinCodePickerView drives PinCodePickerPage.
type PinCodePickerView struct {
	Action       string
	ForID        string
	Query        string
	Schema       string
	Sort         string
	PinHref      string
	OfficeHref   string
	DistrictHref string
	StateHref    string
	Error        string
	Rows         []PinCodeRow
	Page         int
	Pages        int
	PageSize     int
	PrevHref     string
	NextHref     string
}

// PreferencesView drives PreferencesForm.
type PreferencesView struct {
	Action       string
	PinCodeCount string
	Error        string
	Success      string
}
