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

// Page carries layout metadata and content components for Shell, Nav, and Body fragments.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	// Modal wraps Main in <lariv-modal> when rendered via Body.
	Modal bool
}

// WithPage stores page in ctx for downstream fragment rendering.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

// PageFrom retrieves the Page stored in ctx, or a zero Page if absent.
func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

// Crumb represents one entry in Breadcrumbs.
type Crumb struct {
	Label string
	// Href is omitted on the final/current breadcrumb.
	Href string
}

// SidebarItem represents a link or expandable dropdown group in Sidebar.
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

// SidebarView is the view model for Sidebar.
type SidebarView struct {
	Sections []SidebarSection
}

// HubRow holds formatted cell values and optional row action URLs for HubPage.
type HubRow struct {
	IDText string
	Href   string
	// EditHref and DeleteHref are set only on editable draft rows to populate the context menu.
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

// HubView holds search, sorting, column picker, pagination, and row state for HubPage.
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
	Currency             string
	MinorUnit            int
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

// DetailLineRow holds formatted display values for one line item on DetailPage.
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

// DetailView holds header fields, action URLs, and line rows for DetailPage.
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
	Currency         string
	MinorUnit        int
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

// DraftFormView holds field values, picker URLs, and action targets for DraftForm.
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

// ConfirmFormView configures a confirmation POST form (delete draft or cancel posted purchase).
type ConfirmFormView struct {
	Title   string
	Message string
	Action  string
	Submit  string
	Cancel  string
	Variant string
	Error   string
	// WithReason renders an optional reason textarea when true (used for cancellation).
	WithReason bool
	Reason     string
}

// PostFormView holds journal selection, posting timestamp, and journal lines JSON for PostForm.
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

// PDFDoc holds a compiled Typst source document and its embedded assets JSON for rendering.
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
