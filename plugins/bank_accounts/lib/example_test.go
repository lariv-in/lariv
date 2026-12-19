package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	bankaccountslib "github.com/lariv-in/lariv/plugins/bank_accounts/lib"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func ExampleBank_DisplayLabel() {
	bank := "HDFC Bank"
	branch := "Andheri"
	full := bankaccountslib.Bank{IFSC: "HDFC0001234", BankName: &bank, BranchName: &branch}
	bankOnly := bankaccountslib.Bank{IFSC: "HDFC0001234", BankName: &bank}
	branchOnly := bankaccountslib.Bank{IFSC: "HDFC0001234", BranchName: &branch}
	ifscOnly := bankaccountslib.Bank{IFSC: "HDFC0001234"}

	fmt.Println(full.DisplayLabel())
	fmt.Println(bankOnly.DisplayLabel())
	fmt.Println(branchOnly.DisplayLabel())
	fmt.Println(ifscOnly.DisplayLabel())
	// Output:
	// HDFC0001234 — HDFC Bank / Andheri
	// HDFC0001234 — HDFC Bank
	// HDFC0001234 — Andheri
	// HDFC0001234
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")

	if err := bankaccountslib.Install(app); err != nil {
		fmt.Println("error:", err)
		return
	}
	acctModel, err := bankaccountslib.BankAccountModel(app)
	if err != nil {
		fmt.Println("account model error:", err)
		return
	}
	bankModel, err := bankaccountslib.BankModel(app)
	if err != nil {
		fmt.Println("bank model error:", err)
		return
	}
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.bank_accounts")
	fmt.Printf("account model: %s.%s (search: %s)\n", acctModel.Schema, acctModel.Table, acctModel.DefaultSearchField)
	fmt.Printf("bank model: %s.%s (search: %s)\n", bankModel.Schema, bankModel.Table, bankModel.DefaultSearchField)
	fmt.Printf("tile: %s (%s) -> %s\n", tile.VerboseName, tile.Icon, tile.Route)
	fmt.Printf("routes: %d, fragments: %d\n", len(routes), len(frags))
	// Output:
	// account model: bank_accounts.bank_accounts (search: name)
	// bank model: bank_accounts.banks (search: ifsc)
	// tile: Bank Accounts (building-bank) -> GET /dashboard/bank-accounts
	// routes: 30, fragments: 3
}
