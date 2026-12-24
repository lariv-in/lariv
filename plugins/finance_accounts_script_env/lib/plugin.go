// Package lib implements the lariv.finance_accounts_script_env plugin, which
// registers read-only finance account and preferences bindings in lariv.script_env
// and HITL-gated account CRUD, preferences update, and journal entry deletion
// bindings in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	finance_accounts.services.account_balance                financeaccounts.AccountBalanceFunc              (from lariv.finance_accounts)
//	finance_accounts.services.get_account                    financeaccounts.GetAccountFunc                  (from lariv.finance_accounts)
//	finance_accounts.services.search_accounts                financeaccounts.SearchAccountsFunc              (from lariv.finance_accounts)
//	finance_accounts.services.create_account                 financeaccounts.CreateAccountFunc               (from lariv.finance_accounts)
//	finance_accounts.services.update_account                 financeaccounts.UpdateAccountFunc               (from lariv.finance_accounts)
//	finance_accounts.services.delete_account                 financeaccounts.DeleteAccountFunc               (from lariv.finance_accounts)
//	finance_accounts.services.get_accounting_preferences     financeaccounts.GetAccountingPreferencesFunc    (from lariv.finance_accounts)
//	finance_accounts.services.update_accounting_preferences  financeaccounts.UpdateAccountingPreferencesFunc (from lariv.finance_accounts)
//	finance_accounts.services.preview_delete_journal_entry   financeaccounts.PreviewDeleteJournalEntryFunc   (from lariv.finance_accounts)
//	finance_accounts.services.delete_mutable_journal_entry   financeaccounts.DeleteMutableJournalEntryFunc   (from lariv.finance_accounts)
//
// Timestamp formatting also resolves the user's timezone via usersLib.Location.
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financeaccountslib "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs finance account script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_accounts_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3bc9322f-33ea-4859-bb18-4c804936e676"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_accounts_script_env",
	}
)

// GetPlugin returns the lariv.finance_accounts_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.finance_accounts_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("6915cc53-7be5-4674-b189-73ae292a3116"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_accounts_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.finance_accounts", Version: "v0.0.1", Fingerprint: uuid.MustParse("aead75db-d96a-4b23-aa6b-258a52e758b9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_accounts"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					financeaccountslib.ProvidePhaseMeta,
					financeaccountslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
