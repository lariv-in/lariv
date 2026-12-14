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

type StatusAction struct {
	Label   string
	Action  string
	Variant string
	Color   string
}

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

type DetailPaymentTermLine struct {
	DueDate string
	Amount  string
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

type PDFDoc struct {
	Title    string
	Filename string
	Source   string
	Assets   string
}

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
	PayHref              string
	CancelHref           string
	EntryHref            string
	EntryID              string
	CreditHref           string
	CreditID             string
}

type StatusOption struct {
	Value    string
	Label    string
	Selected bool
}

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
	Title       string
	Action      string
	Cancel      string
	Error       string
	Amount      string
	Datetime    string
	TaxIDs      string
	TaxDisplays string
	TaxPicker   string
	TaxCreate   string
	// TaxSelected renders the selected taxes as a table.
	TaxSelected    string
	JournalID      string
	JournalDisplay string
	JournalPicker  string
	LinesJSON      string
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
