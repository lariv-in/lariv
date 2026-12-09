package fragments

import (
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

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

type PaymentRow struct {
	Href     string
	Number   string
	Customer string
	Amount   string
	Date     string
}

type ListView struct {
	Title                string
	StorageKey           string
	Action               string
	Query                string
	Sort                 string
	Schema               string
	Error                string
	CreateHref           string
	Rows                 []PaymentRow
	Page                 int
	PageSize             int
	Pages                int
	PrevHref             string
	NextHref             string
	Columns              []webcomponents.ColumnOption
	Enabled              map[string]bool
	SortNumber           financecommon.SortHeader
	SortTransactingParty financecommon.SortHeader
	SortAmount           financecommon.SortHeader
	SortDate             financecommon.SortHeader
}

type DetailView struct {
	Title                string
	Number               string
	CustomerName         string
	TransactingPartyHref string
	Amount               string
	Date                 string
	Taxes                string
	JournalEntryHref     string
	JournalEntryID       string
}

type FormView struct {
	Title                   string
	Action                  string
	Cancel                  string
	Error                   string
	TransactingPartyID      string
	TransactingPartyDisplay string
	TransactingPartyPicker  string
	Amount                  string
	Datetime                string
	TaxIDs                  string
	TaxDisplays             string
	TaxPicker               string
	TaxCreate               string
	TaxSelected             string
	JournalID               string
	JournalDisplay          string
	JournalPicker           string
	LinesJSON               string
}

func itoa(n int) string { return strconv.Itoa(n) }
