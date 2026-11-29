package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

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

// Service function types published under finance_products.services.*
type GetProductFunc = func(ctx context.Context, id int64) (Product, error)
type LoadProductsByIDsFunc = func(ctx context.Context, ids []int64) (map[int64]Product, error)
type LoadProductTaxIDsFunc = func(ctx context.Context, productIDs []int64) (map[int64][]int64, error)
type PriceLineFunc = func(ctx context.Context, productID int64, qty, rate formula.Decimal, varsJSON string) (unitRate formula.Decimal, preTax formula.Decimal, err error)
type EvaluateProductTemplateFunc = func(ctx context.Context, productID int64, qty, unitRate, preTax formula.Decimal, varsJSON string) (int64, []financecommon.EvaluatedTemplateLine, error)

func ensureLeafAccounts(app *core.App, ctx context.Context, accountIDs []int64) error {
	fn, ok := app.GetItem[financeaccounts.EnsureLeafAccountsFunc]("finance_accounts", "services", "ensure_leaf_accounts")
	if !ok || fn == nil {
		return nil
	}
	return fn(ctx, accountIDs)
}
