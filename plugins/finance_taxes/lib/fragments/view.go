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

// TaxRow holds display fields and optional row actions for one tax table or picker row.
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

// ListView configures the taxes index table rendered by ListPage.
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

// PickerView configures the modal single/multi tax picker rendered by PickerPage.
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

// DetailView supplies read-only fields and actions for DetailPage.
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

// FormView supplies field values, picker targets, and errors for TaxForm.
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
