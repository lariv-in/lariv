package lib_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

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
	for _, readName := range []string{"account_balance", "get_account", "search_accounts", "get_accounting_preferences", "preview_delete_journal_entry"} {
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

func TestJournalEntryDeletePreviewAndHITL(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}

	ts := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	sample := financeaccounts.JournalEntryDeletePreview{
		ID:                42,
		Datetime:          ts,
		JournalID:         3,
		JournalName:       "Sales",
		JournalIsMutable:  true,
		SourceDocRecordID: 100,
		SourceDocType:     "p_finance_invoices.PostedInvoice",
		SourceDocID:       7,
		SourceDisplayName: "Posted Invoice",
		SourceLabel:       "INV/26-27/7",
		SourceHref:        "/dashboard/finance-invoices/posted/7",
		HasDeleteHandler:  true,
		Lines: []financeaccounts.JournalEntryLineInfo{
			{ID: 1, AccountID: 11, AccountCode: 10200, AccountName: "Accounts Receivable", Amount: formula.DecimalFromInt(1000)},
			{ID: 2, AccountID: 21, AccountCode: 40100, AccountName: "Sales Revenue", Amount: formula.DecimalFromInt(-1000)},
		},
		DependentDocs: []financeaccounts.DependentDoc{
			{Label: "Cancelled Invoice (will be deleted)", Value: "INV/26-27/7 (#8)", Href: "/dashboard/finance-invoices/cancelled/8"},
		},
	}

	var deletedID int64
	app.SetItem(financeaccounts.DeleteMutableJournalEntryFunc(func(_ context.Context, id int64) error {
		deletedID = id
		return nil
	}), "finance_accounts", "services", "delete_mutable_journal_entry")

	if err := financeaccountsenv.Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	// Without preview service installed, confirm_delete_journal_entry still works and returns { deleted, id }.
	delBinding := hitlByName(app, "confirm_delete_journal_entry")
	if delBinding == nil {
		t.Fatal("missing HITL binding confirm_delete_journal_entry")
	}
	out, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(42)}})
	if err != nil {
		t.Fatalf("confirm_delete_journal_entry without preview: %v", err)
	}
	if deletedID != 42 || !reflect.DeepEqual(out, map[string]any{"deleted": true, "id": int64(42)}) {
		t.Fatalf("unexpected delete without preview: id=%d out=%#v", deletedID, out)
	}

	// Register preview service and verify preview_delete_journal_entry output.
	var previewErr error
	app.SetItem(financeaccounts.PreviewDeleteJournalEntryFunc(func(_ context.Context, id int64) (financeaccounts.JournalEntryDeletePreview, error) {
		if previewErr != nil {
			return financeaccounts.JournalEntryDeletePreview{}, previewErr
		}
		p := sample
		p.ID = id
		return p, nil
	}), "finance_accounts", "services", "preview_delete_journal_entry")

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	ctx := scriptenv.Ctx{Context: context.Background(), App: app}

	res, err := scriptenv.Run(ctx, reg, `return lariv.preview_delete_journal_entry({ id = 42 })`, scriptenv.DefaultLimits)
	if err != nil {
		t.Fatalf("preview_delete_journal_entry: %v", err)
	}
	wantPreview := map[string]any{
		"id":                 int64(42),
		"datetime":           ts.In(time.Local).Format(time.RFC3339),
		"journal_id":         int64(3),
		"journal_name":       "Sales",
		"journal_is_mutable": true,
		"can_delete":         true,
		"source_doc": map[string]any{
			"record_id":          int64(100),
			"type":               "p_finance_invoices.PostedInvoice",
			"doc_id":             int64(7),
			"display_name":       "Posted Invoice",
			"label":              "INV/26-27/7",
			"href":               "/dashboard/finance-invoices/posted/7",
			"has_delete_handler": true,
		},
		"lines": []any{
			map[string]any{"id": int64(1), "account_id": int64(11), "account_code": int64(10200), "account_name": "Accounts Receivable", "amount": "1000"},
			map[string]any{"id": int64(2), "account_id": int64(21), "account_code": int64(40100), "account_name": "Sales Revenue", "amount": "-1000"},
		},
		"dependent_docs": []any{
			map[string]any{"label": "Cancelled Invoice (will be deleted)", "value": "INV/26-27/7 (#8)", "href": "/dashboard/finance-invoices/cancelled/8"},
		},
	}
	if !reflect.DeepEqual(res, wantPreview) {
		t.Fatalf("preview_delete_journal_entry = %#v\nwant %#v", res, wantPreview)
	}

	// confirm_delete_journal_entry includes deleted_entry when preview service is available.
	deletedID = 0
	out, err = delBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(42)}})
	if err != nil {
		t.Fatalf("confirm_delete_journal_entry with preview: %v", err)
	}
	outMap, ok := out.(map[string]any)
	if !ok || deletedID != 42 || outMap["deleted"] != true || outMap["id"] != int64(42) {
		t.Fatalf("unexpected delete with preview: id=%d out=%#v", deletedID, out)
	}
	deletedEntry, ok := outMap["deleted_entry"].(map[string]any)
	if !ok || deletedEntry["journal_name"] != "Sales" || len(deletedEntry["lines"].([]map[string]any)) != 2 || len(deletedEntry["dependent_docs"].([]map[string]any)) != 1 {
		t.Fatalf("unexpected deleted_entry: %#v", outMap["deleted_entry"])
	}

	// Verify confirm_delete_journal_entry.Format renders preview details with escaping.
	comp, err := delBinding.Format(context.Background(), app, []any{map[string]any{"id": int64(42)}})
	if err != nil {
		t.Fatalf("confirm_delete_journal_entry.Format: %v", err)
	}
	var htmlBuf strings.Builder
	if err := comp.Render(context.Background(), &htmlBuf); err != nil {
		t.Fatalf("render confirm_delete_journal_entry HTML: %v", err)
	}
	rendered := htmlBuf.String()
	for _, want := range []string{"Delete journal entry #42", "Sales", "Source doc to delete", "source_docs #100", "Accounts Receivable", "1000", "INV/26-27/7", "Cancelled Invoice (will be deleted)"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("formatted HTML missing %q:\n%s", want, rendered)
		}
	}

	// Immutable entry preview reports can_delete=false and empty slices (not nil).
	sample.JournalIsMutable = false
	sample.HasDeleteHandler = false
	sample.Lines = nil
	sample.DependentDocs = nil
	comp, err = delBinding.Format(context.Background(), app, []any{map[string]any{"id": int64(42)}})
	if err != nil {
		t.Fatalf("confirm_delete_journal_entry.Format (no handler/deps): %v", err)
	}
	htmlBuf.Reset()
	if err := comp.Render(context.Background(), &htmlBuf); err != nil {
		t.Fatalf("render confirm_delete_journal_entry HTML (no handler/deps): %v", err)
	}
	for _, want := range []string{"Source doc (no delete handler)", "Dependent items to delete", "None", "immutable"} {
		if !strings.Contains(htmlBuf.String(), want) {
			t.Fatalf("formatted HTML missing %q:\n%s", want, htmlBuf.String())
		}
	}
	res, err = scriptenv.Run(ctx, reg, `return lariv.preview_delete_journal_entry({ id = 42 })`, scriptenv.DefaultLimits)
	if err != nil {
		t.Fatalf("preview immutable: %v", err)
	}
	immMap := res.(map[string]any)
	if immMap["can_delete"] != false || immMap["journal_is_mutable"] != false {
		t.Fatalf("expected can_delete=false, got %#v", immMap)
	}
	if lines, ok := immMap["lines"].([]any); !ok || len(lines) != 0 {
		t.Fatalf("expected empty lines slice, got %#v", immMap["lines"])
	}
	if deps, ok := immMap["dependent_docs"].([]any); !ok || len(deps) != 0 {
		t.Fatalf("expected empty dependent_docs slice, got %#v", immMap["dependent_docs"])
	}

	// If preview fails, confirm_delete_journal_entry fails closed without deleting.
	deletedID = 0
	previewErr = errors.New("journal entry 42 not found")
	if _, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(42)}}); err == nil {
		t.Fatal("expected error when preview fails")
	}
	if deletedID != 0 {
		t.Fatalf("delete must not be called when preview fails, got id=%d", deletedID)
	}

	// Validation error on missing/invalid id.
	if _, err := scriptenv.Run(ctx, reg, `return lariv.preview_delete_journal_entry({})`, scriptenv.DefaultLimits); err == nil {
		t.Fatal("expected error for missing id")
	}
}
