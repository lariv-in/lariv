// Package lib implements the lariv.finance_invoices plugin: quotations, draft
// invoices, posted invoices, cancelled invoices, payment-term materialization,
// journal-entry posting and settlement integration, Typst PDF rendering, XLSX
// export, Lucene search models, and extension hooks on core.App.
package lib

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The finance_invoices plugin publishes these extension points on core.App, in addition to
// detail_menu_items, transition_hooks and pdf_extensions seeded by SeedExtensions.
// Collections are *map[string]any seeded in Provide. Consumers write in their Register phase
// with app.SetItem(value, "finance_invoices", "<collection>", key) and must list
// lariv.finance_invoices in Dependencies. Entries are read at request time and sorted by
// (Order, Key). With nothing registered, behaviour and rendered output are unchanged.
//
//	finance_invoices.hub_addons               map[string]any of HubAddon, keyed by HubAddon.Key.
//	    Adds a column (and optionally a Lucene search field) to every invoice hub table: the
//	    quotation, draft, posted and cancelled lists and the transacting-party invoices table.
//	finance_invoices.form_addons              map[string]any of FormAddon, keyed by FormAddon.Key.
//	    Adds a section to the draft invoice create and edit forms and saves it with the draft.
//	finance_invoices.services.load_invoice_rows  LoadInvoiceRowsFunc: load list-style rows
//	    (amounts, status, settlement) for draft or posted invoice refs.

const (
	busNamespace = "finance_invoices"
	// PostedInvoiceSourceDocType is the source document type key registered with
	// finance_accounts.source_docs for posted invoices.
	PostedInvoiceSourceDocType = "p_finance_invoices.PostedInvoice"
	defaultInvoiceNumFmt       = "INV/{{FISCAL_CODE}}/{{POSTED_SEQ}}"
	defaultQuotationNumFmt     = "QT/{{FISCAL_CODE}}/{{POSTED_SEQ}}"
)

type currentUserFunc = func(context.Context) (int64, string, bool, bool)

// actorFromBus resolves the effective user from users.current_user on the app
// bus without importing users session internals.
func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

// DetailKind identifies an invoice lifecycle document kind for detail menu / log integrations.
type DetailKind string

// Invoice lifecycle document kinds used by DetailKind.
const (
	// KindQuotation identifies a quotation document (quotation_invoices).
	KindQuotation DetailKind = "quotation"
	// KindDraft identifies an editable draft invoice (draft_invoices).
	KindDraft DetailKind = "draft"
	// KindPosted identifies an issued posted invoice (posted_invoices).
	KindPosted DetailKind = "posted"
	// KindCancelled identifies a cancelled invoice linked to a credit note (cancelled_invoices).
	KindCancelled DetailKind = "cancelled"
)

// DetailMenuItem registers a sidebar link on invoice detail pages (consumed by finance_invoices_log).
type DetailMenuItem struct {
	Key   string
	Title string
	Order int
	Href  func(app *core.App, kind DetailKind, id int64) string
}

// TransitionHook is called inside the DB transaction when an invoice transitions state.
type TransitionHook struct {
	ID           string
	OnTransition func(ctx context.Context, tx pgx.Tx, fromKind DetailKind, fromID int64, toKind DetailKind, toID int64) error
}

// SeedExtensions initializes the five *map[string]any extension registries
// under the "finance_invoices" bus namespace: detail_menu_items,
// transition_hooks, pdf_extensions, hub_addons, and form_addons.
func SeedExtensions(app *core.App) {
	if app == nil {
		return
	}
	app.SetItem(&map[string]any{}, busNamespace, "detail_menu_items")
	app.SetItem(&map[string]any{}, busNamespace, "transition_hooks")
	app.SetItem(&map[string]any{}, busNamespace, "pdf_extensions")
	app.SetItem(&map[string]any{}, busNamespace, "hub_addons")
	app.SetItem(&map[string]any{}, busNamespace, "form_addons")
}

// HubAddon adds one column to the invoice hub tables, and optionally one Lucene search field.
// Register it with app.SetItem(addon, "finance_invoices", "hub_addons", addon.Key).
//
// Column: the column is appended after the built-in columns, with Key as its column key (the
// value of data-column and of the "columns" query parameter, so the table's enabled-columns
// control and its persistence cover it) and Title as its header and picker label. An addon whose
// Key equals a built-in column key (number, transacting_party, date, delivery_date, references,
// payment_reference, bank_account, remarks, total) or an earlier addon's Key
// is ignored. The column is not sortable. Cells is called once per rendered table, after the
// page of invoices is chosen, with the kind of the table (KindQuotation, KindDraft, KindPosted
// or KindCancelled) and the ids of that page's rows. It returns the text of each id's cell; a
// missing id renders an empty cell. The text is HTML-escaped on render. A Cells error fails the
// request with 500.
//
// Search: SearchField, when set and returning non-nil for a kind, adds that read-only field to
// the Lucene search model of the kind's hub, so a query such as sites:Foo* filters the hub and
// the editor autocompletes the field. The field must be a *pgdb.Field[string] with Column
// (the Lucene name) and an Expression, which is trusted SQL that yields the value and refers to
// the invoice table by its qualified name: "finance_invoices"."draft_invoices"."id" for
// KindDraft, "finance_invoices"."posted_invoices"."id" for KindPosted,
// "finance_invoices"."quotation_invoices"."id" for KindQuotation and
// "finance_invoices"."cancelled_invoices"."id" for KindCancelled. Set SubstringSearch on the
// field for an ILIKE '%term%' match (also for quoted terms) instead of trigram similarity. A
// field whose Column collides with an invoice column is ignored. SearchField is called for each
// request that builds the hub's search model and must be cheap and side-effect free.
type HubAddon struct {
	Key         string
	Title       string
	Order       int
	Cells       func(ctx context.Context, pool *pgxpool.Pool, kind DetailKind, ids []int64) (map[int64]string, error)
	SearchField func(kind DetailKind) *pgdb.Field[string]
}

// FormAddon adds a section to the draft invoice create and edit forms.
// Register it with app.SetItem(addon, "finance_invoices", "form_addons", addon.Key).
//
// Render returns the section's markup, placed in the form's "addons" area below the line items
// editor. draftID is 0 when the create form is rendered, and the draft's id on the edit form.
// The section's inputs are posted with the rest of the form. Render is also called when a form
// is re-rendered after a validation error, with the same draftID the form had (0 on create,
// where no draft exists yet). A Render error is logged and the section is omitted.
//
// Save runs after the draft row and its lines are written and before the transaction commits,
// in the same transaction, once per addon in (Order, Key) order, with the posted form values.
// Create: the new draft's id is passed. Edit: the edited draft's id is passed. Save errors roll
// the whole draft write back and re-render the form with HTTP 422 and the error text as the form
// error. The tx has the default search_path, so qualify table names. Save must not commit or
// roll back tx.
type FormAddon struct {
	Key    string
	Order  int
	Render func(ctx context.Context, app *core.App, draftID int64) (templ.Component, error)
	Save   func(ctx context.Context, tx pgx.Tx, draftID int64, values url.Values) error
}

func collectHubAddons(app *core.App) []HubAddon {
	if app == nil {
		return nil
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, "hub_addons")
	if !ok || m == nil {
		return nil
	}
	out := make([]HubAddon, 0, len(*m))
	for _, v := range *m {
		if a, ok := v.(HubAddon); ok && a.Key != "" {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b HubAddon) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Key, b.Key))
	})
	return out
}

func collectFormAddons(app *core.App) []FormAddon {
	if app == nil {
		return nil
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, "form_addons")
	if !ok || m == nil {
		return nil
	}
	out := make([]FormAddon, 0, len(*m))
	for _, v := range *m {
		if a, ok := v.(FormAddon); ok && a.Key != "" {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b FormAddon) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Key, b.Key))
	})
	return out
}

// InvoiceRef names one invoice document. Kind is KindDraft or KindPosted.
type InvoiceRef struct {
	Kind DetailKind
	ID   int64
}

// InvoiceRow is the list-style summary of one invoice, as shown on the invoice hub and a
// site-detail invoice table. See LoadInvoiceRowsFunc.
type InvoiceRow struct {
	// Ref is the ref the row was loaded for. A cancelled posted invoice keeps its posted ref.
	Ref InvoiceRef
	// Status is "Draft" for a draft; for a posted ref, by precedence, "Cancelled", "Paid",
	// "Partial" or "Posted".
	Status string
	// Number is the document number, or "#<id>" when the document has none. A cancelled row
	// uses the cancelled invoice's number when it has one.
	Number   string
	Datetime time.Time
	// DeliveryDate is nil when the document has none.
	DeliveryDate       *time.Time
	TransactingPartyID int64
	// Untaxed is the sum of the line pre-tax amounts. Tax is Total minus Untaxed. Total is the
	// post-tax grand total (finance_common.GrandTotalSQLExpr). A cancelled row carries the
	// cancelled invoice's own amounts.
	Untaxed, Tax, Total formula.Decimal
	// OpenBalance is Total minus the payments settled against the posted invoice, 0 when the
	// status is "Paid". It is 0 for "Draft" and "Cancelled".
	OpenBalance formula.Decimal
	// ProductIDs lists the product id of each line that has one, in line order (not
	// de-duplicated); lines without a product are skipped.
	ProductIDs []int64
	// PaymentDatetime is the datetime of the settling payment for "Paid" rows, and of the most
	// recent partial payment for "Partial" rows. It is nil otherwise.
	PaymentDatetime *time.Time
	// FinalDueDate is always nil: posted payment terms are not materialized in the Go port.
	FinalDueDate *time.Time
	// CancelledID, PaidID and PartialID are the ids of the cancelled_invoices, deprecated
	// paid_invoices and partially_paid_invoices / invoice_paid_amounts rows behind the status
	// (PartialID is the most recent partial payment row), nil when there is none. paid_invoices is
	// deprecated, so PaidID is always nil for status-driven paid rows.
	CancelledID, PaidID, PartialID *int64
}

// LoadInvoiceRowsFunc loads InvoiceRow values for refs, in input order. A ref whose document
// does not exist is skipped silently, so the result can be shorter than refs. A ref of a kind
// other than KindDraft or KindPosted is an error. Published as
// finance_invoices.services.load_invoice_rows. pool is the database pool (db.pg).
type LoadInvoiceRowsFunc = func(ctx context.Context, pool *pgxpool.Pool, refs []InvoiceRef) ([]InvoiceRow, error)

// collectDetailMenuItems returns registered DetailMenuItem entries sorted by (Order, Key).
func collectDetailMenuItems(app *core.App) []DetailMenuItem {
	m, ok := app.GetItem[*map[string]any](busNamespace, "detail_menu_items")
	if !ok || m == nil {
		return nil
	}
	out := make([]DetailMenuItem, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(DetailMenuItem); ok {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b DetailMenuItem) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Key, b.Key))
	})
	return out
}

// runTransitionHooks invokes every registered TransitionHook inside tx,
// aborting on the first error so lifecycle transitions remain atomic.
func runTransitionHooks(ctx context.Context, app *core.App, tx pgx.Tx, fromKind DetailKind, fromID int64, toKind DetailKind, toID int64) error {
	m, ok := app.GetItem[*map[string]any](busNamespace, "transition_hooks")
	if !ok || m == nil {
		return nil
	}
	for _, v := range *m {
		if h, ok := v.(TransitionHook); ok && h.OnTransition != nil {
			if err := h.OnTransition(ctx, tx, fromKind, fromID, toKind, toID); err != nil {
				return err
			}
		}
	}
	return nil
}

// LineInput represents a single editable quotation or draft invoice line item
// accepted by service calls and serialized for the line-items web component.
type LineInput struct {
	ProductID int64 `json:"product_id"`
	// ProductDisplay is the product's name. It only fills the line editor's product picker, so
	// the picker shows the name instead of the id. It is never stored.
	ProductDisplay string `json:"product_display,omitempty"`
	// ProductName names the line. When ProductID > 0 and ProductName is empty, it defaults to
	// the catalogue product's name.
	ProductName string          `json:"product_name,omitempty"`
	HSNCode     *int64          `json:"hsn_code,omitempty"`
	Rate        formula.Decimal `json:"rate"`
	// Quantity is the magnitude of the line's quantity measure. It multiplies the rate.
	Quantity formula.Decimal `json:"quantity"`
	// QtyKind is the measure kind of Quantity (length, weight, quantity, ...). Empty means quantity.
	QtyKind string `json:"qty_kind"`
	// QtyUnit is the unit of Quantity for QtyKind. Empty means that kind's default unit.
	QtyUnit           string  `json:"qty_unit"`
	VariableValues    string  `json:"variable_values"`
	VariableTypes     string  `json:"variable_types,omitempty"`
	SalesPriceFormula string  `json:"sales_price_formula,omitempty"`
	Remarks           string  `json:"remarks"`
	TaxIDs         []int64 `json:"tax_ids"`
	// TaxLabels names each id in TaxIDs for the line editor, as the tax picker shows it.
	// It is never stored.
	TaxLabels map[int64]string `json:"tax_labels,omitempty"`
	// TaxRates is the percentage and kind of each tax id, so the line editor can show
	// pre-tax, tax, and post-tax amounts. It is never stored.
	TaxRates map[int64]LineTaxRate `json:"tax_rates,omitempty"`
}

// LineTaxRate is how a line tax applies to that line's pre-tax amount.
type LineTaxRate struct {
	Percentage string `json:"percentage"`
	TaxType    string `json:"tax_type"`
}

// PaymentTermLineInput represents one installment rule on a quotation or draft
// invoice payment term. DateKind is "relative" or "absolute"; AmountKind is
// "percentage" or "absolute".
type PaymentTermLineInput struct {
	DateKind         string `json:"date_kind"`
	DueDate          string `json:"due_date,omitempty"`
	DueDays          string `json:"due_days,omitempty"`
	AmountKind       string `json:"amount_kind"`
	Amount           string `json:"amount,omitempty"`
	AmountPercentage string `json:"amount_percentage,omitempty"`
}

// InvoiceInput holds header fields, taxes, line items, and payment terms for
// creating or updating a quotation or draft invoice.
type InvoiceInput struct {
	TransactingPartyID int64
	Datetime           time.Time
	DeliveryDate       *time.Time
	Number             string
	Status             string
	References         [][2]string
	PaymentReference   string
	BankAccountID      *int64
	Remarks            string
	TaxIDs             []int64
	Lines              []LineInput
	PaymentTerm        []PaymentTermLineInput
}

// InvoiceSummary is a compact list-view projection returned by invoice search helpers.
type InvoiceSummary struct {
	ID                 int64
	Kind               string
	Number             string
	Status             string
	TransactingPartyID int64
	Datetime           time.Time
	DeliveryDate       *time.Time
	DueDate            *time.Time
	References         [][2]string
	PaymentReference   string
	BankAccountID      *int64
	BankAccount        string
	Remarks            string
	Total              formula.Decimal
}

// InvoiceTaxDetail describes a single tax applied to an invoice header or line,
// including its computed tax amount.
type InvoiceTaxDetail struct {
	ID         int64
	Name       string
	Percentage formula.Decimal
	TaxType    string
	Amount     formula.Decimal
}

// InvoiceLineDetail is a fully populated invoice line item returned by GetInvoiceFunc.
type InvoiceLineDetail struct {
	ID                 int64
	ProductID          *int64
	ProductName        string
	ProductRemarks     *string
	HSNCode            *int64
	VariableTypes      string
	SalesPriceFormula  string
	Rate               formula.Decimal
	Quantity           formula.Decimal
	QtyKind            string
	QtyUnit            string
	VariableValues     string
	PreTaxAmount       formula.Decimal
	TaxAmount          formula.Decimal
	PostTaxAmount      formula.Decimal
	Remarks            string
	JournalEntryItemID *int64
	TaxIDs             []int64
	Taxes              []InvoiceTaxDetail
}

// InvoicePaymentDetail summarizes one payment or paid-amount entry linked to a posted invoice via
// invoice_paid_amounts or legacy partially_paid_invoices. (paid_invoices is deprecated.)
type InvoicePaymentDetail struct {
	ID        int64
	PaymentID int64
	Number    string
	Amount    formula.Decimal
	Datetime  time.Time
	IsFinal   bool
}

// InvoiceDetail is the full document record, computed totals, taxes, lines,
// and payment history returned by GetInvoiceFunc.
type InvoiceDetail struct {
	ID                 int64
	Kind               DetailKind
	Status             string
	Number             string
	CreatedAt          *time.Time
	UpdatedAt          *time.Time
	PostedAt           *time.Time
	CancelledAt        *time.Time
	Datetime           time.Time
	DeliveryDate       *time.Time
	TransactingPartyID int64
	TransactingParty   string
	References         [][2]string
	PaymentReference   string
	BankAccountID      *int64
	BankAccount        string
	Remarks            string
	JournalID          *int64
	JournalEntryID     *int64
	PostedInvoiceID    *int64
	CreditNoteID       *int64
	CancelledID        *int64
	UntaxedTotal       formula.Decimal
	TaxTotal           formula.Decimal
	Total              formula.Decimal
	PaidAmount         formula.Decimal
	OpenBalance        formula.Decimal
	TaxIDs             []int64
	Taxes              []InvoiceTaxDetail
	Lines              []InvoiceLineDetail
	Payments           []InvoicePaymentDetail
}

// CreateDraftInvoiceFunc creates a draft invoice and returns its ID.
// Published as finance_invoices.services.create_draft.
type CreateDraftInvoiceFunc = func(ctx context.Context, in InvoiceInput) (int64, error)

// UpdateDraftInvoiceFunc replaces a draft invoice's header, taxes, lines, and payment term.
// Published as finance_invoices.services.update_draft.
type UpdateDraftInvoiceFunc = func(ctx context.Context, id int64, in InvoiceInput) error

// DeleteDraftInvoiceFunc deletes a draft invoice by ID, returning pgx.ErrNoRows if missing.
// Published as finance_invoices.services.delete_draft.
type DeleteDraftInvoiceFunc = func(ctx context.Context, id int64) error

// PostDraftInvoiceFunc posts a draft invoice, generating its journal entry and returning the posted ID.
// Published as finance_invoices.services.post_draft.
type PostDraftInvoiceFunc = func(ctx context.Context, id int64) (int64, error)

// ResetPostedInvoiceFunc moves a posted invoice back to draft, deletes the posted row,
// and best-effort deletes its journal entry if mutable.
// Published as finance_invoices.services.reset_posted_to_draft.
type ResetPostedInvoiceFunc = func(ctx context.Context, postedID int64) (int64, error)

// CreateQuotationFunc creates a quotation (auto-numbering when Number is blank) and returns its ID.
// Published as finance_invoices.services.create_quotation.
type CreateQuotationFunc = func(ctx context.Context, in InvoiceInput) (int64, error)

// UpdateQuotationFunc replaces a quotation's header, taxes, lines, and payment term.
// Published as finance_invoices.services.update_quotation.
type UpdateQuotationFunc = func(ctx context.Context, id int64, in InvoiceInput) error

// DeleteQuotationFunc deletes a quotation by ID, returning pgx.ErrNoRows if missing.
// Published as finance_invoices.services.delete_quotation.
type DeleteQuotationFunc = func(ctx context.Context, id int64) error

// SearchInvoicesFunc searches one invoice tab ("quotations", "drafts", "posted", "cancelled")
// using plain-text matching and returns up to limit summaries (default 20, capped at 100).
// Published as finance_invoices.services.search_invoices.
type SearchInvoicesFunc = func(ctx context.Context, tab, query string, limit int) ([]InvoiceSummary, error)

// GetInvoiceFunc loads a full InvoiceDetail record (including computed totals,
// taxes, lines, and for posted invoices cancellation/settlement state).
// Published as finance_invoices.services.get_invoice.
type GetInvoiceFunc = func(ctx context.Context, kind DetailKind, id int64) (InvoiceDetail, error)

// settleLineProduct keeps the product picker and the line's editable product name populated when
// a stored line is loaded. A line without a product carries its name as ProductName and clears
// ProductDisplay; a line with a product fills ProductName from ProductDisplay if needed.
func settleLineProduct(l *LineInput) {
	if l.ProductID <= 0 {
		if l.ProductName == "" {
			l.ProductName = l.ProductDisplay
		}
		l.ProductDisplay = ""
		return
	}
	if l.ProductName == "" {
		l.ProductName = l.ProductDisplay
	}
}
