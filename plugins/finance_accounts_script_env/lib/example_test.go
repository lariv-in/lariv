package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financeaccountsenv "github.com/lariv-in/lariv/plugins/finance_accounts_script_env/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	app.SetItem(financeaccounts.AccountBalanceFunc(func(_ context.Context, id int64) (formula.Decimal, error) {
		return formula.DecimalFromInt(1250), nil
	}), "finance_accounts", "services", "account_balance")
	app.SetItem(financeaccounts.DeleteMutableJournalEntryFunc(func(_ context.Context, id int64) error {
		fmt.Println("deleted journal entry:", id)
		return nil
	}), "finance_accounts", "services", "delete_mutable_journal_entry")

	_ = financeaccountsenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	bal, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.account_balance({ id = 7 })`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("balance:", bal, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "confirm_delete_journal_entry" {
			res, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(9)}})
			fmt.Println("hitl:", res, "err:", err)
		}
	}
	// Output:
	// balance: 1250 err: <nil>
	// deleted journal entry: 9
	// hitl: map[deleted:true id:9] err: <nil>
}
