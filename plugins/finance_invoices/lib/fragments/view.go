package fragments

import financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageContextKey struct{}

// Page holds the top-level shell data rendered by Shell, Nav, and Body.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	Modal   bool
}

// WithPage returns a derived context carrying page for fragment rendering.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

// PageFrom returns the Page attached to ctx via WithPage, or a zero Page.
func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

// Crumb represents one entry in the page breadcrumb trail.
type Crumb struct {
	Label string
	Href  string
}

// SidebarItem represents one link or collapsible group in the left sidebar.
type SidebarItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []SidebarItem
}

// SidebarSection represents a titled group of SidebarItem entries.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView holds the ordered sidebar sections rendered by Sidebar.
type SidebarView struct {
	Sections []SidebarSection
}

// StatusAction describes a quick status-transition button on the detail header.
type StatusAction struct {
	Label   string
	Action  string
	Variant string
	Color   string
	Modal   bool
}

// HubRow holds formatted cell values and action links for one invoice hub row.
type HubRow struct {
	IDText           string
	Href             string
	EditHref         string
	DeleteHref       string
	Number           string
	Status           string
	StatusColor      string
	IsOverdue        bool
	OverdueText      string
	Customer         string
	Date             string
	DeliveryDate     string
	References       string
	PaymentReference string
	BankAccount      string
	BankAccountHref  string
	Remarks          string
	Total            string
	// Extra holds the text of each hub addon cell, keyed by the addon's column key.
	Extra map[string]string
}

// HubExtraColumn is a column contributed by a hub addon. It follows the built-in columns.
type HubExtraColumn struct {
	Key   string
	Title string
}

// HubView holds table state, column metadata, rows, and sort headers for HubPage.
type HubView struct {
	Title                string
	StorageKey           string
	CreateHref           string
	CreateLabel          string
	ExportHref           string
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
	ExtraColumns         []HubExtraColumn
	Page                 int
	Pages                int
	PageSize             int
	PrevHref             string
	NextHref             string
	SortNumber           financecommon.SortHeader
	SortStatus           financecommon.SortHeader
	ShowOverdue          bool
	SortOverdue          financecommon.SortHeader
	SortTransactingParty financecommon.SortHeader
	SortDate             financecommon.SortHeader
	SortDeliveryDate     financecommon.SortHeader
	SortReferences       financecommon.SortHeader
	SortPaymentReference financecommon.SortHeader
	SortBankAccount      financecommon.SortHeader
	SortRemarks          financecommon.SortHeader
	SortTotal            financecommon.SortHeader
}

// DetailPaymentTermLine holds one formatted installment row on DetailPage.
type DetailPaymentTermLine struct {
	DueDate string
	Amount  string
}

// DetailPaidAmountRow holds one formatted invoice_paid_amounts row on DetailPage.
type DetailPaidAmountRow struct {
	Amount        string
	PaymentNumber string
	PaymentHref   string
	CreatedAt     string
}

// DetailLineRow holds formatted display values for one invoice line item on DetailPage.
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

// PDFDoc holds rendered Typst source and collected asset metadata for PDFPreview and PDFBulk.
type PDFDoc struct {
	Title    string
	Filename string
	Source   string
	Assets   string
}

// DetailView holds header fields, actions, line rows, and payment terms for DetailPage.
type DetailView struct {
	Title                string
	Number               string
	Status               string
	StatusColor          string
	StatusActions        []StatusAction
	IsOverdue            bool
	OverdueText          string
	Customer             string
	TransactingPartyHref string
	Date                 string
	DeliveryDate         string
	References           [][2]string
	PaymentReference     string
	BankAccount          string
	BankAccountHref      string
	Remarks              string
	TaxLabels            string
	Total                string
	PaidAmount           string
	RemainingBalance     string
	PaidAmounts          []DetailPaidAmountRow
	LineColumns          []webcomponents.ColumnOption
	LineEnabled          map[string]bool
	Lines                []DetailLineRow
	PaymentTermLines     []DetailPaymentTermLine
	PDFHref              string
	DuplicateAction      string
	EditHref             string
	CreateDraftHref      string
	ResetDraftHref       string
	NewDraftHref         string
	PostHref             string
	DeleteHref           string
	CancelHref           string
	EntryHref            string
	EntryID              string
	CreditHref           string
	CreditID             string
}

// StatusOption represents one selectable invoice status in InvoiceForm.
type StatusOption struct {
	Value    string
	Label    string
	Selected bool
}

// InvoiceFormView holds form field values, error text, and addon sections for InvoiceForm.
type InvoiceFormView struct {
	Title                   string
	Action                  string
	Submit                  string
	Cancel                  string
	DeleteHref              string
	Error                   string
	TransactingPartyID      string
	TransactingPartyDisplay string
	TransactingPartyPicker  string
	BankAccountID           string
	BankAccountDisplay      string
	Number                  string
	Status                  string
	Statuses                []StatusOption
	ReferencesJSON          string
	Datetime                string
	DeliveryDate            string
	Remarks                 string
	PaymentTermJSON         string
	LinesJSON               string
	// Addons are the form addon sections, rendered below the line items editor in order.
	Addons []templ.Component
}

// ConfirmFormView holds confirmation prompt fields for delete, convert, reset, and cancel modals.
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

// PostFormView holds journal, timestamp, and line preview JSON for PostForm.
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

// PartiallyPaidFormView holds the required payment link and paid amount for PartiallyPaidForm.
type PartiallyPaidFormView struct {
	Title          string
	Action         string
	SubmitLabel    string
	Cancel         string
	DeleteHref     string
	Error          string
	InvoiceNumber  string
	InvoiceTotal   string
	PaymentID      string
	PaymentDisplay string
	PaymentPicker  string
	Amount         string
}

// PostedPaymentRow holds one formatted invoice_paid_amounts row on PostedPaymentsPage.
type PostedPaymentRow struct {
	ID            string
	Amount        string
	PaymentNumber string
	PaymentHref   string
	CreatedAt     string
	EditHref      string
	DeleteHref    string
}

// PostedPaymentsView holds summary totals and payment rows for PostedPaymentsPage.
type PostedPaymentsView struct {
	Title            string
	InvoiceNumber    string
	Status           string
	StatusColor      string
	Total            string
	PaidAmount       string
	RemainingBalance string
	CreateHref       string
	Rows             []PostedPaymentRow
}

func itoa(n int) string { return strconv.Itoa(n) }

type qtyMeasureOption struct {
	Kind    string   `json:"kind"`
	Label   string   `json:"label"`
	Units   []string `json:"units"`
	Default string   `json:"default"`
}

// qtyMeasuresJSON lists every quantity kind with its units for the line editor.
func qtyMeasuresJSON() string {
	opts := make([]qtyMeasureOption, 0, len(formula.AllVariableTypes()))
	for _, ty := range formula.AllVariableTypes() {
		label := string(ty)
		if label != "" {
			label = strings.ToUpper(label[:1]) + label[1:]
		}
		opts = append(opts, qtyMeasureOption{
			Kind:    string(ty),
			Label:   label,
			Units:   formula.UnitsForType(ty),
			Default: formula.DefaultUnit(ty),
		})
	}
	b, err := json.Marshal(opts)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// pageSizeText is the page-size attribute value for the table, defaulting to the first choice.
func pageSizeText(n int) string {
	if n < 1 {
		n = financecommon.PageSizeChoices[0]
	}
	return strconv.Itoa(n)
}

func statusBadgeStyle(hex string) string {
	if hex == "" {
		return "display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.8125rem; font-weight: 600;"
	}
	return fmt.Sprintf(
		"display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.8125rem; font-weight: 600; background-color: color-mix(in srgb, %s 18%%, transparent); border: 1px solid color-mix(in srgb, %s 40%%, transparent);",
		hex, hex,
	)
}

func statusTableBadgeStyle(hex string) string {
	if hex == "" {
		return "display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; font-size: 0.8125rem; font-weight: 600;"
	}
	return fmt.Sprintf(
		"display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; font-size: 0.8125rem; font-weight: 600; background-color: color-mix(in srgb, %s 18%%, transparent);",
		hex,
	)
}

func statusDotStyle(hex string) string {
	if hex == "" {
		return "width: 0.5rem; height: 0.5rem; border-radius: 9999px; flex: none;"
	}
	return fmt.Sprintf("width: 0.5rem; height: 0.5rem; border-radius: 9999px; flex: none; background-color: %s;", hex)
}

func statusButtonStyle(hex string) string {
	if hex == "" {
		return ""
	}
	return fmt.Sprintf("--lariv-primary: %s;", hex)
}
