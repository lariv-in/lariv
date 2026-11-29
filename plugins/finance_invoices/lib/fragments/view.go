package fragments

import financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"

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

type HubRow struct {
	IDText           string
	Href             string
	Number           string
	Customer         string
	Date             string
	DeliveryDate     string
	Reference        string
	EWayBillNumber   string
	PaymentReference string
	BankAccount      string
	BankAccountHref  string
	Remarks          string
	Total            string
}

type HubView struct {
	Title                string
	StorageKey           string
	CreateHref           string
	CreateLabel          string
	ExportHref           string
	Action               string
	Query                string
	EmptyText            string
	Columns              []webcomponents.ColumnOption
	Enabled              map[string]bool
	Rows                 []HubRow
	SortNumber           financecommon.SortHeader
	SortTransactingParty financecommon.SortHeader
	SortDate             financecommon.SortHeader
	SortDeliveryDate     financecommon.SortHeader
	SortReference        financecommon.SortHeader
	SortEWayBillNumber   financecommon.SortHeader
	SortPaymentReference financecommon.SortHeader
	SortBankAccount      financecommon.SortHeader
	SortRemarks          financecommon.SortHeader
	SortTotal            financecommon.SortHeader
}

type DetailLineRow struct {
	Product string
	Remarks string
	Qty     string
	Rate    string
	Taxes   string
	PreTax  string
}

type PDFDoc struct {
	Title    string
	Filename string
	Source   string
}

type DetailView struct {
	Title                string
	Number               string
	Customer             string
	TransactingPartyHref string
	Date                 string
	DeliveryDate         string
	Reference            string
	EWayBillNumber       string
	PaymentReference     string
	BankAccount          string
	BankAccountHref      string
	Remarks              string
	TaxLabels            string
	Total                string
	LineColumns          []webcomponents.ColumnOption
	LineEnabled          map[string]bool
	Lines                []DetailLineRow
	PDFHref              string
	EditHref             string
	CreateDraftHref      string
	ResetDraftHref       string
	PostHref             string
	DeleteHref           string
	PayHref              string
	CancelHref           string
	EntryHref            string
	EntryID              string
	CreditHref           string
	CreditID             string
}

type InvoiceFormView struct {
	Title                  string
	Action                 string
	Submit                 string
	Cancel                 string
	Error                  string
	TransactingPartyID     string
	TransactingPartyPicker string
	BankAccountID          string
	BankAccountDisplay     string
	Number                 string
	Reference              string
	Datetime               string
	Remarks                string
	LinesJSON              string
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

type PayFormView struct {
	Title          string
	Action         string
	Cancel         string
	Error          string
	Amount         string
	Datetime       string
	TaxIDs         string
	TaxDisplays    string
	TaxPicker      string
	JournalID      string
	JournalDisplay string
	JournalPicker  string
	LinesJSON      string
}

func itoa(n int) string { return strconv.Itoa(n) }
