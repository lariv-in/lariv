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

// Page holds the layout metadata and content components for a payments response.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	// Modal wraps Main in <lariv-modal> when rendered as FragBody for a GET partial request.
	Modal bool
}

// WithPage returns a copy of ctx carrying page for fragment rendering.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

// PageFrom extracts the Page previously attached with WithPage, or returns a zero Page.
func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

// Crumb represents a single breadcrumb entry; an empty Href renders non-link text.
type Crumb struct {
	Label string
	Href  string
}

// SidebarItem describes a link or collapsible group inside a SidebarSection.
type SidebarItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []SidebarItem
}

// SidebarSection groups related SidebarItem entries under a titled menu.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView holds all sections rendered by Sidebar.
type SidebarView struct {
	Sections []SidebarSection
}

// PaymentRow is a single table row on the payments list page.
type PaymentRow struct {
	IDText   string
	Display  string
	Href     string
	Number   string
	Customer string
	Amount   string
	Date     string
}

// PickerView carries picker state and table rows for PickerPage.
type PickerView struct {
	Title                string
	StorageKey           string
	Action               string
	CreateHref           string
	ForID                string
	TransactingPartyID   string
	Query                string
	Sort                 string
	Schema               string
	Error                string
	Currency             string
	MinorUnit            int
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

// ListView carries search, column, pagination, and sort state for ListPage.
type ListView struct {
	Title                string
	StorageKey           string
	Action               string
	Query                string
	Sort                 string
	Schema               string
	Error                string
	CreateHref           string
	Currency             string
	MinorUnit            int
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

// DetailView carries the read-only fields rendered by DetailPage.
type DetailView struct {
	Title                string
	Number               string
	CustomerName         string
	TransactingPartyHref string
	Amount               string
	Currency             string
	MinorUnit            int
	Date                 string
	// Taxes is a comma-separated list of formatted withholding tax labels.
	Taxes            string
	JournalEntryHref string
	JournalEntryID   string
}

// FormView carries field values, picker URLs, and validation errors for PaymentForm.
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
	// LinesJSON is the JSON array passed to <lariv-input-journal-lines>.
	LinesJSON string
}

func itoa(n int) string { return strconv.Itoa(n) }
