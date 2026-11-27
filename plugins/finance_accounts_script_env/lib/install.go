package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual"); ok && regCtx != nil {
		regCtx("account_balance", `account_balance({ id }) -> string`, func(_ scriptenv.Ctx) scriptenv.Binding {
			return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
				if len(args) == 0 {
					return nil, errors.New("account_balance requires { id }")
				}
				obj, ok := args[0].(map[string]any)
				if !ok {
					return nil, errors.New("account_balance requires an object argument")
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("account_balance requires a positive id")
				}
				fn, ok := c.App.GetItem[financeaccounts.AccountBalanceFunc]("finance_accounts", "services", "account_balance")
				if !ok || fn == nil {
					return nil, errors.New("finance_accounts.services.account_balance not available")
				}
				bal, err := fn(c.Context, id)
				if err != nil {
					return nil, err
				}
				return bal.String(), nil
			})
		})
	}
	if regHITL, ok := app.GetItem[llmassistant.RegisterHITLFunc]("llm_assistant", "services", "register_hitl"); ok && regHITL != nil {
		regHITL(llmassistant.HITLBinding{
			Name: "confirm_delete_journal_entry",
			Doc:  "confirm_delete_journal_entry({ id }) -> { deleted, id } // requires human approval",
			Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
				if len(args) == 0 {
					return nil, errors.New("confirm_delete_journal_entry requires { id }")
				}
				obj, ok := args[0].(map[string]any)
				if !ok {
					return nil, errors.New("confirm_delete_journal_entry requires an object argument")
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New("confirm_delete_journal_entry requires a positive id")
				}
				fn, ok := a.GetItem[financeaccounts.DeleteMutableJournalEntryFunc]("finance_accounts", "services", "delete_mutable_journal_entry")
				if !ok || fn == nil {
					return nil, errors.New("finance_accounts.services.delete_mutable_journal_entry not available")
				}
				if err := fn(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": id}, nil
			},
		})
	}
	return nil
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
