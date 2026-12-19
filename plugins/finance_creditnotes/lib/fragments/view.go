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

// Page holds the layout metadata and content components for a credit notes response.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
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

// CreditNoteRow is a single table row on the credit notes list page.
type CreditNoteRow struct {
	Href               string
	Number             string
	Date               string
	OriginalNoteNumber string
	OriginalNoteDate   string
	Reason             string
	// OriginalEntry labels the journal entry being reversed (reversed_journal_entry_id).
	OriginalEntry string
	// ReversalEntry labels the reversing journal entry created for this credit note (journal_entry_id).
	ReversalEntry string
}

// ListView carries search, column, pagination, and sort state for ListPage.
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

// DetailView carries the read-only fields rendered by DetailPage.
type DetailView struct {
	Title              string
	Number             string
	Date               string
	Reason             string
	OriginalNoteNumber string
	OriginalNoteDate   string
	// JournalEntryHref and JournalEntryLabel link to the credit note's reversing journal entry.
	JournalEntryHref  string
	JournalEntryLabel string
	// ReversedEntryHref and ReversedEntryLabel link to the original entry that was reversed.
	ReversedEntryHref  string
	ReversedEntryLabel string
}

func itoa(n int) string { return strconv.Itoa(n) }
