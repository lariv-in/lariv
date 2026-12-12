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
	EditHref         string
	DeleteHref       string
	InternalNumber   string
	Number           string
	TransactingParty string
	Date             string
	DeliveryDate     string
	References       string
	PaymentReference string
	BankAccount      string
	VNode            string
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
	Sort                 string
	Schema               string
	Error                string
	EmptyText            string
	DefaultColumns       string
	Columns              []webcomponents.ColumnOption
	Enabled              map[string]bool
	Rows                 []HubRow
	Page                 int
	Pages                int
	PageSize             int
	PrevHref             string
	NextHref             string
	SortInternalNumber   financecommon.SortHeader
	SortNumber           financecommon.SortHeader
	SortTransactingParty financecommon.SortHeader
	SortDate             financecommon.SortHeader
	SortDeliveryDate     financecommon.SortHeader
	SortReferences       financecommon.SortHeader
	SortPaymentReference financecommon.SortHeader
	SortBankAccount      financecommon.SortHeader
	SortVNode            financecommon.SortHeader
	SortRemarks          financecommon.SortHeader
	SortTotal            financecommon.SortHeader
}

type DetailLineRow struct {
	Product string
	HSN     string
	Remarks string
	Qty     string
	Rate    string
	Taxes   string
	PreTax  string
	Tax     string
	PostTax string
}

type DetailView struct {
	Title            string
	InternalNumber   string
	Number           string
	TransactingParty string
	Date             string
	DeliveryDate     string
	References       [][2]string
	VNode            string
	VNodeHref        string
	Remarks          string
	Total            string
	LineColumns      []webcomponents.ColumnOption
	LineEnabled      map[string]bool
	Lines            []DetailLineRow
	PDFHref          string
	EditHref         string
	PostHref         string
	DeleteHref       string
	CancelHref       string
	EntryHref        string
	EntryID          string
}

type DraftFormView struct {
	Title                  string
	Action                 string
	Submit                 string
	Cancel                 string
	DeleteHref             string
	Error                  string
	TransactingPartyID     string
	TransactingPartyPicker string
	BankAccountID          string
	BankAccountDisplay     string
	VNodeID                string
	VNodeDisplay           string
	VNodePicker            string
	InternalNumber         string
	Number                 string
	ReferencesJSON         string
	Datetime               string
	DeliveryDate           string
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

type PDFDoc struct {
	Title    string
	Filename string
	Source   string
	// Assets is the filename -> base64 JSON the template's images need ("" when none).
	Assets string
}

func itoa(n int) string { return strconv.Itoa(n) }

// pageSizeText is the page-size attribute value for the table, defaulting to the first choice.
func pageSizeText(n int) string {
	if n < 1 {
		n = financecommon.PageSizeChoices[0]
	}
	return strconv.Itoa(n)
}
