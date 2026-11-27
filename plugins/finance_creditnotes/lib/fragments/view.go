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

type CreditNoteRow struct {
	Href   string
	Number string
	Date   string
	Reason string
}

type ListView struct {
	Title      string
	StorageKey string
	Action     string
	Rows       []CreditNoteRow
	Page       int
	Pages      int
	PrevHref   string
	NextHref   string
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
