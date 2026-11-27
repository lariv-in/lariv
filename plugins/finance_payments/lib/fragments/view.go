package fragments

import (
	"context"
	"strconv"

	"github.com/a-h/templ"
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
	Title  string
	Href   string
	Active bool
}

type SidebarSection struct {
	Title string
	Items []SidebarItem
}

type SidebarView struct {
	Sections []SidebarSection
}

type PaymentRow struct {
	Href     string
	Number   string
	Customer string
	Amount   string
	Date     string
}

type ListView struct {
	Title      string
	StorageKey string
	Action     string
	CreateHref string
	Rows       []PaymentRow
	Page       int
	Pages      int
	PrevHref   string
	NextHref   string
}

type DetailView struct {
	Title            string
	Number           string
	CustomerName     string
	CustomerHref     string
	Amount           string
	Date             string
	Taxes            string
	JournalEntryHref string
	JournalEntryID   string
}

type FormView struct {
	Title          string
	Action         string
	Cancel         string
	Error          string
	CustomerID     string
	CustomerPicker string
	Amount         string
	Datetime       string
	TaxIDs         string
	TaxPicker      string
	JournalID      string
	JournalPicker  string
	LinesJSON      string
}

func itoa(n int) string { return strconv.Itoa(n) }
