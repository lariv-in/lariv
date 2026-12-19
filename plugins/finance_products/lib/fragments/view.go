package fragments

import (
	"context"
	"strconv"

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
	Modal   bool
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

// ProductRow holds display fields, picker metadata, and optional row actions for one product row.
type ProductRow struct {
	IDText     string
	Href       string
	EditHref   string
	DeleteHref string
	Name       string
	Kind       string
	HSNCode    string
	Formula    string
	SalesPrice string
	Variables  string
	Remarks    string
}

// ListView configures the products index table rendered by ListPage.
type ListView struct {
	Title      string
	StorageKey string
	Action     string
	Query      string
	Schema     string
	Sort       string
	CreateHref string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Rows       []ProductRow
	Page       int
	PageSize   int
	Pages      int
	PrevHref   string
	NextHref   string
}

// PickerView configures the modal single/multi product picker rendered by PickerPage.
type PickerView struct {
	Title      string
	StorageKey string
	Action     string
	ForID      string
	Multi      bool
	Query      string
	Schema     string
	CreateHref string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Rows       []ProductRow
	Page       int
	PageSize   int
	Pages      int
	PrevHref   string
	NextHref   string
}

// VariableRow is one product variable, shown as its own table row.
type VariableRow struct {
	Name string
	Type string
	Unit string
}

// JournalLineRow is one journal template line.
type JournalLineRow struct {
	Account string
	Formula string
}

// DetailView supplies read-only fields, tables, and actions for DetailPage.
type DetailView struct {
	Title         string
	Name          string
	Kind          string
	HSNCode       string
	Remarks       string
	Variables     []VariableRow
	PriceFormula  string
	TaxIDs        string
	TaxSelected   string
	JournalName   string
	JournalHref   string
	TemplateLines []JournalLineRow
	EditHref      string
	DeleteHref    string
}

// FormView supplies field values, picker targets, and errors for ProductForm.
type FormView struct {
	Title             string
	Action            string
	Submit            string
	Cancel            string
	DeleteHref        string
	Error             string
	Name              string
	ProductKind       string
	HSNCode           string
	Remarks           string
	VariablesJSON     string
	SalesPriceFormula string
	TaxIDs            string
	TaxDisplays       string
	TaxPicker         string
	TaxCreate         string
	TaxSelected       string
	JournalID         string
	JournalDisplay    string
	JournalPicker     string
	LinesJSON         string
}

// DeleteView configures the delete confirmation form rendered by DeleteForm.
type DeleteView struct {
	Title   string
	Message string
	Action  string
	Cancel  string
	Error   string
}

func itoa(n int) string { return strconv.Itoa(n) }

func colEnabled(enabled map[string]bool, key string) bool {
	if len(enabled) == 0 {
		return true
	}
	return enabled[key]
}
