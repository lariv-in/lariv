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

type HubRow struct {
	IDText   string
	Href     string
	Number   string
	Customer string
	Date     string
	Total    string
}

type HubView struct {
	Tab            string
	QuotHref       string
	DraftsHref     string
	PostedHref     string
	CancelHref     string
	CreateHref     string
	CreateQuotHref string
	Action         string
	Query          string
	Rows           []HubRow
}

type DetailView struct {
	Title      string
	Number     string
	Customer   string
	Date       string
	Reference  string
	Remarks    string
	Total      string
	PDFHref    string
	EditHref   string
	PostHref   string
	DeleteHref string
	PayHref    string
	CancelHref string
	EntryHref  string
	EntryID    string
	CreditHref string
	CreditID   string
}

type InvoiceFormView struct {
	Title          string
	Action         string
	Submit         string
	Cancel         string
	Error          string
	CustomerID     string
	CustomerPicker string
	Number         string
	Reference      string
	Datetime       string
	Remarks        string
	LinesJSON      string
}

type ConfirmFormView struct {
	Title      string
	Message    string
	Action     string
	Submit     string
	Cancel     string
	Variant    string
	Error      string
	WithReason bool
	Reason     string
}

type PayFormView struct {
	Title    string
	Action   string
	Cancel   string
	Error    string
	Amount   string
	Datetime string
}

func itoa(n int) string { return strconv.Itoa(n) }
