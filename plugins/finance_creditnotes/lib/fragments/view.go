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

type CreditNoteRow struct {
	Href               string
	Number             string
	Date               string
	OriginalNoteNumber string
	OriginalNoteDate   string
	Reason             string
	OriginalEntry      string
	ReversalEntry      string
}

type ListView struct {
	Title                  string
	StorageKey             string
	Action                 string
	Query                  string
	Schema                 string
	Sort                   string
	Error                  string
	Columns                []webcomponents.ColumnOption
	Enabled                map[string]bool
	Rows                   []CreditNoteRow
	Page                   int
	PageSize               int
	Pages                  int
	PrevHref               string
	NextHref               string
	SortNumber             financecommon.SortHeader
	SortDate               financecommon.SortHeader
	SortOriginalNoteNumber financecommon.SortHeader
	SortOriginalNoteDate   financecommon.SortHeader
	SortOriginalEntry      financecommon.SortHeader
	SortReversalEntry      financecommon.SortHeader
	SortReason             financecommon.SortHeader
}

type DetailView struct {
	Title              string
	Number             string
	Date               string
	Reason             string
	OriginalNoteNumber string
	OriginalNoteDate   string
	JournalEntryHref   string
	JournalEntryLabel  string
	ReversedEntryHref  string
	ReversedEntryLabel string
}

func itoa(n int) string { return strconv.Itoa(n) }
