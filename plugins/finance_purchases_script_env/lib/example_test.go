package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	financepurchases "github.com/lariv-in/lariv/plugins/finance_purchases/lib"
	financepurchasesenv "github.com/lariv-in/lariv/plugins/finance_purchases_script_env/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	app.SetItem(financepurchases.SearchPurchasesFunc(func(_ context.Context, tab, query string, limit int) ([]financepurchases.PurchaseSummary, error) {
		return []financepurchases.PurchaseSummary{
			{ID: 12, Kind: tab, InternalNumber: "PUR-1", Number: query, Total: formula.DecimalFromInt(590)},
		}, nil
	}), "finance_purchases", "services", "search_purchases")
	app.SetItem(financepurchases.DeleteDraftPurchaseFunc(func(_ context.Context, id int64) error {
		fmt.Println("deleted draft purchase:", id)
		return nil
	}), "finance_purchases", "services", "delete_draft")

	_ = financepurchasesenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local s = lariv.search_purchases({ tab = "posted", query = "VEND-9" })
		 return s.results[1].internal_number .. ":" .. s.results[1].total`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("purchase:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "delete_draft_purchase" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(12)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// purchase: PUR-1:590 err: <nil>
	// deleted draft purchase: 12
	// hitl: map[deleted:true id:12] err: <nil>
}
