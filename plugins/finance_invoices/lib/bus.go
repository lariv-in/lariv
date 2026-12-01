package lib

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	busNamespace               = "finance_invoices"
	PostedInvoiceSourceDocType = "p_finance_invoices.PostedInvoice"
	defaultInvoiceNumFmt       = "INV/{{FISCAL_CODE}}/{{POSTED_SEQ}}"
	defaultQuotationNumFmt     = "QT/{{FISCAL_CODE}}/{{POSTED_SEQ}}"
)

type currentUserFunc = func(context.Context) (int64, string, bool, bool)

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

const (
	KindQuotation DetailKind = "quotation"
	KindDraft     DetailKind = "draft"
	KindPosted    DetailKind = "posted"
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

func SeedExtensions(app *core.App) {
	if app == nil {
		return
	}
	app.SetItem(&map[string]any{}, busNamespace, "detail_menu_items")
	app.SetItem(&map[string]any{}, busNamespace, "transition_hooks")
	app.SetItem(&map[string]any{}, busNamespace, "pdf_extensions")
}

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

type LineInput struct {
	ProductID int64 `json:"product_id"`
	// ProductDisplay is the product's name. It only fills the line editor's product picker, so
	// the picker shows the name instead of the id. It is never stored.
	ProductDisplay string `json:"product_display,omitempty"`
	// ProductName names a line that has no product (ProductID 0). A line with a product takes
	// the catalogue name instead.
	ProductName string          `json:"product_name,omitempty"`
	Rate        formula.Decimal `json:"rate"`
	// Quantity is the magnitude of the line's quantity measure. It multiplies the rate.
	Quantity formula.Decimal `json:"quantity"`
	// QtyKind is the measure kind of Quantity (length, weight, quantity, ...). Empty means quantity.
	QtyKind string `json:"qty_kind"`
	// QtyUnit is the unit of Quantity for QtyKind. Empty means that kind's default unit.
	QtyUnit        string  `json:"qty_unit"`
	VariableValues string  `json:"variable_values"`
	Remarks        string  `json:"remarks"`
	TaxIDs         []int64 `json:"tax_ids"`
}

type InvoiceInput struct {
	TransactingPartyID int64
	Datetime           time.Time
	DeliveryDate       *time.Time
	Number             string
	Reference          string
	EwayBillNumber     string
	PaymentReference   string
	BankAccountID      *int64
	Remarks            string
	TaxIDs             []int64
	Lines              []LineInput
}

type InvoiceSummary struct {
	ID                 int64
	Kind               string
	Number             string
	TransactingPartyID int64
	Datetime           time.Time
	DeliveryDate       *time.Time
	Reference          string
	EWayBillNumber     string
	PaymentReference   string
	BankAccountID      *int64
	BankAccount        string
	Remarks            string
	Total              formula.Decimal
}

type CreateDraftInvoiceFunc = func(ctx context.Context, in InvoiceInput) (int64, error)
type UpdateDraftInvoiceFunc = func(ctx context.Context, id int64, in InvoiceInput) error
type DeleteDraftInvoiceFunc = func(ctx context.Context, id int64) error
type PostDraftInvoiceFunc = func(ctx context.Context, id int64) (int64, error)
type ResetPostedInvoiceFunc = func(ctx context.Context, postedID int64) (int64, error)
type CreateQuotationFunc = func(ctx context.Context, in InvoiceInput) (int64, error)
type UpdateQuotationFunc = func(ctx context.Context, id int64, in InvoiceInput) error
type DeleteQuotationFunc = func(ctx context.Context, id int64) error
type SearchInvoicesFunc = func(ctx context.Context, tab, query string, limit int) ([]InvoiceSummary, error)

// settleLineProduct keeps the product picker and the typed name apart when a stored line is
// loaded. A line without a product carries its name as ProductName, and ProductDisplay, which
// labels the picker, stays empty.
func settleLineProduct(l *LineInput) {
	if l.ProductID <= 0 {
		l.ProductName = l.ProductDisplay
		l.ProductDisplay = ""
	}
}
