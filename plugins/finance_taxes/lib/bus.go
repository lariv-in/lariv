// Package lib implements the lariv.finance_taxes plugin, providing levied and
// withholding tax definitions, journal entry template evaluation services, the
// finance_taxes.taxes pgdb model and migration, guarded HTTP routes, HTML
// fragments, and Accounting sidebar and preferences addons.
package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The finance_taxes plugin reads and publishes these keys on core.App.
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
//	routes                                       finance_taxes routes in routes.go.
//	html_frags                                   "lariv.finance_taxes.document", "lariv.finance_taxes.nav", "lariv.finance_taxes.body".
//	dashboard.apps["lariv.finance_taxes"]        Finance taxes addon tile.
//	finance_accounts.sidebar_items["taxes"]      Accounting sidebar entry (Order 70).
//	finance_accounts.preferences_addons["finance-taxes"]
//	                                             default tax journal template preferences section (Order 70).
//	migrations["finance_taxes"]                  schema migration v1 (create_finance_taxes).
//	models.finance_taxes.tax                     *pgdb.Model for finance_taxes.taxes.
//	finance_taxes.services.load_taxes_by_ids     LoadTaxesByIDsFunc.
//	finance_taxes.services.load_all_taxes        LoadAllTaxesFunc.
//	finance_taxes.services.evaluate_tax          EvaluateTaxFunc.
//	finance_taxes.services.evaluate_withholding  EvaluateWithholdingFunc.
const busNamespace = "finance_taxes"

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

// LoadTaxesByIDsFunc loads tax definitions keyed by ID for the given slice of IDs.
// Published under finance_taxes.services.load_taxes_by_ids.
type LoadTaxesByIDsFunc = func(ctx context.Context, ids []int64) (map[int64]Tax, error)

// LoadAllTaxesFunc returns all tax definitions ordered by name and ID.
// Published under finance_taxes.services.load_all_taxes.
type LoadAllTaxesFunc = func(ctx context.Context) ([]Tax, error)

// EvaluateTaxFunc evaluates a tax's journal template against base and returns the
// shared journal ID and evaluated template lines. Levied taxes must balance to zero.
// Published under finance_taxes.services.evaluate_tax.
type EvaluateTaxFunc = func(ctx context.Context, taxID int64, base formula.Decimal) (int64, []financecommon.EvaluatedTemplateLine, error)

// EvaluateWithholdingFunc evaluates journal templates for all withholding taxes
// among taxIDs against base, silently skipping non-withholding taxes.
// Published under finance_taxes.services.evaluate_withholding.
type EvaluateWithholdingFunc = func(ctx context.Context, taxIDs []int64, base formula.Decimal) (map[int64][]financecommon.EvaluatedTemplateLine, error)

// ensureLeafAccounts delegates to finance_accounts.services.ensure_leaf_accounts when
// registered; it is a no-op if the service is absent (for example in isolated unit tests).
func ensureLeafAccounts(app *core.App, ctx context.Context, accountIDs []int64) error {
	fn, ok := app.GetItem[financeaccounts.EnsureLeafAccountsFunc]("finance_accounts", "services", "ensure_leaf_accounts")
	if !ok || fn == nil {
		return nil
	}
	return fn(ctx, accountIDs)
}
