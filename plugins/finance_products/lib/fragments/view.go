package fragments

import (
	"context"
	"strconv"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageContextKey struct{}

type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	Modal   bool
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
