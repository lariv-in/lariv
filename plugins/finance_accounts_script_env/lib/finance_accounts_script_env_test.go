package lib_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financeaccountsenv "github.com/lariv-in/lariv/plugins/finance_accounts_script_env/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func hitlByName(app *core.App, name string) *scriptenv.HITLBinding {
	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == name {
			copy := b
			return &copy
		}
	}
	return nil
}

func TestFinanceAccountsScriptEnvAndHITL(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}

	parentID := int64(10)
	curID := int64(5)
	var (
		gotSearch financeaccounts.AccountSearch
		gotCreate financeaccounts.AccountWrite
		gotUpdID  int64
		gotUpd    financeaccounts.AccountWrite
		gotDelID  int64
		gotPref   financeaccounts.AccountingPreferencesUpdate
	)

	app.SetItem(financeaccounts.AccountBalanceFunc(func(_ context.Context, id int64) (formula.Decimal, error) {
		return formula.DecimalFromInt(1250), nil
	}), "finance_accounts", "services", "account_balance")
	app.SetItem(financeaccounts.GetAccountFunc(func(_ context.Context, id int64) (financeaccounts.Account, error) {
		return financeaccounts.Account{ID: id, Code: 10101, Name: "Cash", IsGroup: false, BalanceType: financeaccounts.BalanceDebit, ParentID: &parentID}, nil
	}), "finance_accounts", "services", "get_account")
	app.SetItem(financeaccounts.SearchAccountsFunc(func(_ context.Context, f financeaccounts.AccountSearch) ([]financeaccounts.Account, error) {
		gotSearch = f
		return []financeaccounts.Account{
			{ID: 1, Code: 10000, Name: "Assets", IsGroup: true, BalanceType: financeaccounts.BalanceDebit},
		}, nil
	}), "finance_accounts", "services", "search_accounts")
	app.SetItem(financeaccounts.CreateAccountFunc(func(_ context.Context, input financeaccounts.AccountWrite) (financeaccounts.Account, error) {
		gotCreate = input
		return financeaccounts.Account{ID: 99, Code: input.Code, Name: input.Name, IsGroup: input.IsGroup, BalanceType: input.BalanceType, ParentID: input.ParentID}, nil
	}), "finance_accounts", "services", "create_account")
	app.SetItem(financeaccounts.UpdateAccountFunc(func(_ context.Context, id int64, input financeaccounts.AccountWrite) (financeaccounts.Account, error) {
		gotUpdID = id
		gotUpd = input
		return financeaccounts.Account{ID: id, Code: input.Code, Name: input.Name, IsGroup: input.IsGroup, BalanceType: input.BalanceType, ParentID: input.ParentID}, nil
	}), "finance_accounts", "services", "update_account")
	app.SetItem(financeaccounts.DeleteAccountFunc(func(_ context.Context, id int64) error {
		gotDelID = id
		return nil
	}), "finance_accounts", "services", "delete_account")
	app.SetItem(financeaccounts.GetAccountingPreferencesFunc(func(_ context.Context) (financeaccounts.AccountingPreferencesInfo, error) {
		return financeaccounts.AccountingPreferencesInfo{
			DefaultCurrencyID:   &curID,
			DefaultCurrencyName: "INR",
			Addons: map[string]map[string]any{
				"finance-creditnotes": {"credit_note_number_format": "CN/{FY}/{SEQ}"},
			},
		}, nil
	}), "finance_accounts", "services", "get_accounting_preferences")
	app.SetItem(financeaccounts.UpdateAccountingPreferencesFunc(func(_ context.Context, update financeaccounts.AccountingPreferencesUpdate) (financeaccounts.AccountingPreferencesInfo, error) {
		gotPref = update
		out := financeaccounts.AccountingPreferencesInfo{
			DefaultCurrencyID:   &curID,
			DefaultCurrencyName: "INR",
			Addons: map[string]map[string]any{
				"finance-creditnotes": {"credit_note_number_format": "CN/{FY}/{SEQ}"},
			},
		}
		if update.SetDefaultCurrencyID {
			out.DefaultCurrencyID = update.DefaultCurrencyID
			if update.DefaultCurrencyID != nil {
				out.DefaultCurrencyName = "USD"
			} else {
				out.DefaultCurrencyName = ""
			}
		}
		for id, fields := range update.Addons {
			out.Addons[id] = fields
		}
		return out, nil
	}), "finance_accounts", "services", "update_accounting_preferences")

	if err := financeaccountsenv.Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	// Read bindings must NOT be registered as HITL.
	for _, readName := range []string{"account_balance", "get_account", "search_accounts", "get_accounting_preferences"} {
		if hitlByName(app, readName) != nil {
			t.Fatalf("%s must not be a HITL binding", readName)
		}
	}

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	ctx := scriptenv.Ctx{Context: context.Background(), App: app}

	// get_account
	res, err := scriptenv.Run(ctx, reg, `return lariv.get_account({ id = 7 })`, scriptenv.DefaultLimits)
	if err != nil {
		t.Fatalf("get_account: %v", err)
	}
	wantAcct := map[string]any{"id": int64(7), "code": int64(10101), "name": "Cash", "is_group": false, "balance_type": "Debit", "parent_id": int64(10)}
	if !reflect.DeepEqual(res, wantAcct) {
		t.Fatalf("get_account = %#v, want %#v", res, wantAcct)
	}

	// search_accounts
	res, err = scriptenv.Run(ctx, reg, `return lariv.search_accounts({ query = "asset", is_group = true, parent_id = 1, limit = 10 })`, scriptenv.DefaultLimits)
	if err != nil {
		t.Fatalf("search_accounts: %v", err)
	}
	if gotSearch.Query != "asset" || gotSearch.IsGroup == nil || !*gotSearch.IsGroup || gotSearch.ParentID == nil || *gotSearch.ParentID != 1 || gotSearch.Limit != 10 {
		t.Fatalf("unexpected search filter: %+v", gotSearch)
	}
	if m, ok := res.(map[string]any); !ok || len(m["results"].([]any)) != 1 {
		t.Fatalf("unexpected search result: %#v", res)
	}

	// get_accounting_preferences
	res, err = scriptenv.Run(ctx, reg, `return lariv.get_accounting_preferences()`, scriptenv.DefaultLimits)
	if err != nil {
		t.Fatalf("get_accounting_preferences: %v", err)
	}
	wantPrefs := map[string]any{
		"default_currency_id":   int64(5),
		"default_currency_name": "INR",
		"addons": map[string]any{
			"finance-creditnotes": map[string]any{"credit_note_number_format": "CN/{FY}/{SEQ}"},
		},
	}
	if !reflect.DeepEqual(res, wantPrefs) {
		t.Fatalf("get_accounting_preferences = %#v, want %#v", res, wantPrefs)
	}

	// HITL: create_account
	b := hitlByName(app, "create_account")
	if b == nil {
		t.Fatal("missing HITL binding create_account")
	}
	out, err := b.Run(context.Background(), app, nil, []any{map[string]any{
		"name": "Petty Cash", "code": float64(10199), "balance_type": "debit", "is_group": false, "parent_id": int64(10),
	}})
	if err != nil {
		t.Fatalf("create_account: %v", err)
	}
	if gotCreate.Name != "Petty Cash" || gotCreate.Code != 10199 || gotCreate.BalanceType != financeaccounts.BalanceDebit || gotCreate.ParentID == nil || *gotCreate.ParentID != 10 {
		t.Fatalf("unexpected create input: %+v", gotCreate)
	}
	if m := out.(map[string]any); m["id"] != int64(99) {
		t.Fatalf("unexpected create output: %#v", out)
	}

	// HITL: update_account
	b = hitlByName(app, "update_account")
	if b == nil {
		t.Fatal("missing HITL binding update_account")
	}
	_, err = b.Run(context.Background(), app, nil, []any{map[string]any{
		"id": int64(99), "name": "Petty Cash Updated", "code": int(10198), "balance_type": "Credit", "is_group": true,
	}})
	if err != nil {
		t.Fatalf("update_account: %v", err)
	}
	if gotUpdID != 99 || gotUpd.Name != "Petty Cash Updated" || gotUpd.Code != 10198 || gotUpd.BalanceType != financeaccounts.BalanceCredit || !gotUpd.IsGroup || gotUpd.ParentID != nil {
		t.Fatalf("unexpected update call: id=%d input=%+v", gotUpdID, gotUpd)
	}

	// HITL: delete_account
	b = hitlByName(app, "delete_account")
	if b == nil {
		t.Fatal("missing HITL binding delete_account")
	}
	out, err = b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(99)}})
	if err != nil {
		t.Fatalf("delete_account: %v", err)
	}
	if gotDelID != 99 || !reflect.DeepEqual(out, map[string]any{"deleted": true, "id": int64(99)}) {
		t.Fatalf("unexpected delete result: id=%d out=%#v", gotDelID, out)
	}

	// HITL: update_accounting_preferences (set currency, clear currency, update addons only)
	b = hitlByName(app, "update_accounting_preferences")
	if b == nil {
		t.Fatal("missing HITL binding update_accounting_preferences")
	}
	out, err = b.Run(context.Background(), app, nil, []any{map[string]any{"default_currency_id": int64(8)}})
	if err != nil {
		t.Fatalf("update_accounting_preferences set: %v", err)
	}
	if !gotPref.SetDefaultCurrencyID || gotPref.DefaultCurrencyID == nil || *gotPref.DefaultCurrencyID != 8 {
		t.Fatalf("unexpected prefs set: %+v", gotPref)
	}
	if m := out.(map[string]any); m["default_currency_id"] != int64(8) || m["default_currency_name"] != "USD" {
		t.Fatalf("unexpected prefs set output: %#v", out)
	}
	out, err = b.Run(context.Background(), app, nil, []any{map[string]any{"default_currency_id": nil}})
	if err != nil {
		t.Fatalf("update_accounting_preferences clear: %v", err)
	}
	if !gotPref.SetDefaultCurrencyID || gotPref.DefaultCurrencyID != nil {
		t.Fatalf("unexpected prefs clear: %+v", gotPref)
	}
	if m := out.(map[string]any); m["default_currency_id"] != nil || m["default_currency_name"] != "" {
		t.Fatalf("unexpected prefs clear output: %#v", out)
	}
	out, err = b.Run(context.Background(), app, nil, []any{map[string]any{
		"addons": map[string]any{
			"finance-invoices": map[string]any{"invoice_number_format": "INV/{FY}/{SEQ}"},
		},
	}})
	if err != nil {
		t.Fatalf("update_accounting_preferences addons: %v", err)
	}
	if gotPref.SetDefaultCurrencyID {
		t.Fatalf("updating addons alone must not touch default_currency_id: %+v", gotPref)
	}
	if inv, ok := gotPref.Addons["finance-invoices"]; !ok || inv["invoice_number_format"] != "INV/{FY}/{SEQ}" {
		t.Fatalf("unexpected addon update: %#v", gotPref.Addons)
	}
	if addonsOut, ok := out.(map[string]any)["addons"].(map[string]any); !ok || addonsOut["finance-invoices"] == nil {
		t.Fatalf("unexpected addons output: %#v", out)
	}

	// Validation error on invalid balance_type
	if _, err := hitlByName(app, "create_account").Run(context.Background(), app, nil, []any{map[string]any{
		"name": "Bad", "code": 1, "balance_type": "Sideways",
	}}); err == nil {
		t.Fatal("expected error for invalid balance_type")
	}
}
