// Package lib implements the lariv.finance_products plugin, providing goods and
// services definitions, formula-driven line pricing and journal template evaluation
// services, the finance_products.products pgdb model and migration, guarded HTTP
// routes, HTML fragments, a dashboard addon tile, and Accounting sidebar and
// preferences addons.
package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The finance_products plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	db.pg                                        *pgxpool.Pool, set by lariv.pgdb.
//	routes                                       map of route name to getter.
//	html_frags                                   fragment registry.
//	migrations                                   *migration.Registry.
//	users.guards.auth                            RequireAuth middleware.
//	users.current_user                           effective principal lookup.
//	users.allowlists                             allowlist store (seeded empty for AllowAccess).
//	finance_accounts.sidebar_items               shared Accounting sidebar items.
//	finance_accounts.services.ensure_leaf_accounts
//	finance_accounts.services.account_labels     account ID to display label map.
//	finance_accounts.services.journal_labels     journal ID to display label map.
//
// Published:
//
//	routes                                       finance_products routes in routes.go.
//	html_frags                                   "lariv.finance_products.document", "lariv.finance_products.nav", "lariv.finance_products.body".
//	dashboard.apps["lariv.finance_products"]     Finance products addon tile.
//	finance_accounts.sidebar_items["products"]   Accounting sidebar entry (Order 60).
//	finance_accounts.preferences_addons["finance-products"]
//	                                             default product journal template preferences section (Order 60).
//	migrations["finance_products"]               schema migration v1 (create_finance_products).
//	models.finance_products.product              *pgdb.Model for finance_products.products.
//	finance_products.services.get_product        GetProductFunc.
//	finance_products.services.load_products_by_ids
//	                                             LoadProductsByIDsFunc.
//	finance_products.services.load_product_tax_ids
//	                                             LoadProductTaxIDsFunc.
//	finance_products.services.price_line         PriceLineFunc.
//	finance_products.services.evaluate_template_lines
//	                                             EvaluateProductTemplateFunc.
const busNamespace = "finance_products"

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

// GetProductFunc loads a single Product by ID, returning pgx.ErrNoRows if missing.
// Published under finance_products.services.get_product.
type GetProductFunc = func(ctx context.Context, id int64) (Product, error)

// LoadProductsByIDsFunc batch-loads products keyed by ID.
// Published under finance_products.services.load_products_by_ids.
type LoadProductsByIDsFunc = func(ctx context.Context, ids []int64) (map[int64]Product, error)

// LoadProductTaxIDsFunc returns the tax IDs associated with each product ID.
// Published under finance_products.services.load_product_tax_ids.
type LoadProductTaxIDsFunc = func(ctx context.Context, productIDs []int64) (map[int64][]int64, error)

// PriceLineFunc computes the unit rate and pre-tax line total (qty * unitRate) for a
// product. If the product defines a SalesPriceFormula, rate is ignored and the formula
// is evaluated against varsJSON (with quantity injected if absent from the schema).
// Published under finance_products.services.price_line.
type PriceLineFunc = func(ctx context.Context, productID int64, qty, rate formula.Decimal, varsJSON string) (unitRate formula.Decimal, preTax formula.Decimal, err error)

// EvaluateProductTemplateFunc evaluates a product's journal entry template lines
// against quantity, unit_rate, pre_tax, sales_price (aliased to unit_rate), and
// product variables parsed from varsJSON. Lines must balance to zero and share a
// single journal ID.
// Published under finance_products.services.evaluate_template_lines.
type EvaluateProductTemplateFunc = func(ctx context.Context, productID int64, qty, unitRate, preTax formula.Decimal, varsJSON string) (int64, []financecommon.EvaluatedTemplateLine, error)

// ensureLeafAccounts delegates to finance_accounts.services.ensure_leaf_accounts when
// registered; it is a no-op if the service is absent (for example in isolated unit tests).
func ensureLeafAccounts(app *core.App, ctx context.Context, accountIDs []int64) error {
	fn, ok := app.GetItem[financeaccounts.EnsureLeafAccountsFunc]("finance_accounts", "services", "ensure_leaf_accounts")
	if !ok || fn == nil {
		return nil
	}
	return fn(ctx, accountIDs)
}
