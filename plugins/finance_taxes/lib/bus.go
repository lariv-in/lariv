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
//	dashboard.apps                               launchpad tile collection.
//	users.guards.auth                            RequireAuth middleware.
//	users.current_user                           effective principal lookup.
//	finance_accounts.sidebar_items               shared Accounting sidebar items.
//	finance_accounts.preferences_addons          shared Accounting preferences addons.
//	finance_accounts.services.ensure_leaf_accounts
//	finance_accounts.services.default_journal_id
//
// Published:
//
//	routes                                       finance_taxes routes in routes.go.
//	html_frags                                   "lariv.finance_taxes.document", "lariv.finance_taxes.nav", "lariv.finance_taxes.body".
//	dashboard.apps["lariv.finance_taxes"]        Finance Taxes addon tile.
//	migrations["finance_taxes"]                  schema migration.
//	models.finance_taxes.tax                     *pgdb.Model for finance_taxes.taxes.
//	finance_taxes.services.load_taxes_by_ids     LoadTaxesByIDsFunc
//	finance_taxes.services.load_all_taxes        LoadAllTaxesFunc
//	finance_taxes.services.evaluate_tax          EvaluateTaxFunc
//	finance_taxes.services.evaluate_withholding  EvaluateWithholdingFunc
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

// Service function types published under finance_taxes.services.*
type LoadTaxesByIDsFunc = func(ctx context.Context, ids []int64) (map[int64]Tax, error)
type LoadAllTaxesFunc = func(ctx context.Context) ([]Tax, error)
type EvaluateTaxFunc = func(ctx context.Context, taxID int64, base formula.Decimal) (int64, []financecommon.EvaluatedTemplateLine, error)
type EvaluateWithholdingFunc = func(ctx context.Context, taxIDs []int64, base formula.Decimal) (map[int64][]financecommon.EvaluatedTemplateLine, error)

func ensureLeafAccounts(app *core.App, ctx context.Context, accountIDs []int64) error {
	fn, ok := app.GetItem[financeaccounts.EnsureLeafAccountsFunc]("finance_accounts", "services", "ensure_leaf_accounts")
	if !ok || fn == nil {
		return nil
	}
	return fn(ctx, accountIDs)
}
