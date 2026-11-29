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

type HubRow struct {
	IDText           string
	Href             string
	Number           string
	Vendor           string
	Date             string
	DeliveryDate     string
	Reference        string
	PaymentReference string
	BankAccount      string
	Remarks          string
	Total            string
}

type HubView struct {
	Title                string
	StorageKey           string
	CreateHref           string
	CreateLabel          string
	Action               string
	Query                string
	EmptyText            string
	Columns              []webcomponents.ColumnOption
	Enabled              map[string]bool
	Rows                 []HubRow
	SortNumber           financecommon.SortHeader
	SortVendor           financecommon.SortHeader
	SortDate             financecommon.SortHeader
	SortDeliveryDate     financecommon.SortHeader
	SortReference        financecommon.SortHeader
	SortPaymentReference financecommon.SortHeader
	SortBankAccount      financecommon.SortHeader
	SortRemarks          financecommon.SortHeader
	SortTotal            financecommon.SortHeader
}

type DetailView struct {
	Title      string
	Number     string
	Vendor     string
	Date       string
	Reference  string
	Remarks    string
	Total      string
	PDFHref    string
	EditHref   string
	PostHref   string
	DeleteHref string
	CancelHref string
	EntryHref  string
	EntryID    string
}

type DraftFormView struct {
	Title              string
	Action             string
	Submit             string
	Cancel             string
	Error              string
	VendorID           string
	VendorPicker       string
	BankAccountID      string
	BankAccountDisplay string
	Number             string
	Reference          string
	Datetime           string
	Remarks            string
	LinesJSON          string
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

type PostFormView struct {
	Title          string
	Action         string
	Submit         string
	Cancel         string
	Error          string
	JournalID      string
	JournalDisplay string
	Datetime       string
	LinesJSON      string
}

type VendorRow struct {
	IDText string
	Name   string
	Kind   string
}

type VendorPickerView struct {
	Action     string
	ForID      string
	Query      string
	CreateHref string
	Rows       []VendorRow
}

type VendorFormView struct {
	Action        string
	Cancel        string
	Error         string
	CompanyID     string
	CompanyPicker string
	ContactID     string
	ContactPicker string
}

func itoa(n int) string { return strconv.Itoa(n) }
