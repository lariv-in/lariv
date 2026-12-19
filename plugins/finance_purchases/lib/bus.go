// Package lib implements the lariv.finance_purchases plugin, providing draft,
// posted, and cancelled purchase workflows, product-less line items, Lucene
// search models, journal entry posting and reversal via finance_accounts,
// preferences addons, Typst PDF rendering, and HTML UI routes and fragments.
package lib

import (
	"context"
	"time"

	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	busNamespace = "finance_purchases"
	// PostedPurchaseSourceDocType is the finance_accounts source document type key for posted purchases.
	PostedPurchaseSourceDocType = "p_finance_purchases.PostedPurchase"
	// PurchaseReversalSourceDocType is the finance_accounts source document type key for cancelled purchase reversals.
	PurchaseReversalSourceDocType = "p_finance_purchases.PurchaseReversal"
	defaultPurchaseNumFmt         = "PUR/{{FISCAL_CODE}}/{{POSTED_SEQ}}"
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

// SeedExtensions initializes extension registries on app for draft form, hub filter,
// hub table, and PDF context addons under the finance_purchases namespace.
func SeedExtensions(app *core.App) {
	if app == nil {
		return
	}
	app.SetItem(&map[string]any{}, busNamespace, "draft_form_addons")
	app.SetItem(&map[string]any{}, busNamespace, "hub_filter_addons")
	app.SetItem(&map[string]any{}, busNamespace, "hub_table_addons")
	app.SetItem(&map[string]any{}, busNamespace, "pdf_context_addons")
}

// LineInput represents one purchase line in create/update payloads.
type LineInput struct {
	ProductID int64 `json:"product_id"`
	// ProductDisplay is the product's name, used only to label the line editor's product picker.
	ProductDisplay string `json:"product_display,omitempty"`
	// ProductName names the line. When ProductID > 0 and ProductName is empty, it defaults to
	// the catalogue product's name.
	ProductName    string          `json:"product_name,omitempty"`
	HSNCode        *int64          `json:"hsn_code,omitempty"`
	Rate           formula.Decimal `json:"rate"`
	Quantity       formula.Decimal `json:"quantity"`
	VariableValues string          `json:"variable_values"`
	Remarks        string          `json:"remarks"`
	TaxIDs         []int64         `json:"tax_ids"`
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
	// TaxType is the tax kind (for example "levied" or "withholding").
	TaxType string `json:"tax_type"`
}

// DraftPurchaseInput holds fields for creating or updating a draft purchase.
type DraftPurchaseInput struct {
	TransactingPartyID int64
	Datetime           time.Time
	DeliveryDate       *time.Time
	InternalNumber     string
	Number             string
	References         [][2]string
	PaymentReference   string
	BankAccountID      *int64
	VNodeID            *int64
	Remarks            string
	TaxIDs             []int64
	Lines              []LineInput
}

// PurchaseSummary is a list-view projection of a draft, posted, or cancelled purchase.
type PurchaseSummary struct {
	ID                 int64
	// Kind is "draft", "posted", or "cancelled".
	Kind               string
	InternalNumber     string
	Number             string
	TransactingPartyID int64
	Datetime           time.Time
	DeliveryDate       *time.Time
	References         [][2]string
	PaymentReference   string
	BankAccountID      *int64
	BankAccount        string
	VNodeID            *int64
	Remarks            string
	Total              formula.Decimal
}

// CreateDraftPurchaseFunc creates a draft purchase and returns its ID.
// Published at finance_purchases.services.create_draft.
type CreateDraftPurchaseFunc = func(ctx context.Context, in DraftPurchaseInput) (int64, error)

// UpdateDraftPurchaseFunc replaces an unposted draft purchase's fields, taxes, and lines.
// Published at finance_purchases.services.update_draft.
type UpdateDraftPurchaseFunc = func(ctx context.Context, id int64, in DraftPurchaseInput) error

// DeleteDraftPurchaseFunc deletes an unposted draft purchase by ID.
// Published at finance_purchases.services.delete_draft.
type DeleteDraftPurchaseFunc = func(ctx context.Context, id int64) error

// SearchPurchasesFunc searches purchases in tab ("drafts", "posted", or "cancelled").
// Published at finance_purchases.services.search_purchases.
type SearchPurchasesFunc = func(ctx context.Context, tab, query string, limit int) ([]PurchaseSummary, error)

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
