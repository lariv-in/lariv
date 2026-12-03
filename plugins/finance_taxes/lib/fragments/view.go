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

type TaxRow struct {
	IDText     string
	Href       string
	EditHref   string
	DeleteHref string
	Name       string
	Percentage string
	TaxType    string
	// Kind is the stored tax type, "levied" or "withholding", for the picker.
	Kind string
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
	Rows       []TaxRow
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
	Rows       []TaxRow
	Page       int
	PageSize   int
	Pages      int
	PrevHref   string
	NextHref   string
}

type DetailView struct {
	Title        string
	Warning      string
	Name         string
	Percentage   string
	TaxType      string
	JournalName  string
	TemplateText string
	EditHref     string
	DeleteHref   string
}

type FormView struct {
	Title          string
	Action         string
	Submit         string
	Cancel         string
	DeleteHref     string
	Error          string
	Name           string
	Percentage     string
	TaxType        string
	JournalID      string
	JournalDisplay string
	JournalPicker  string
	LinesJSON      string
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
