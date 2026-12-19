package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers the contextual account_balance Lua binding in script_env
// and the HITL-gated confirm_delete_journal_entry binding in script_env.
// Missing registrar services are silently skipped; a nil app returns an error.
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
	if regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl"); ok && regHITL != nil {
		regHITL(scriptenv.HITLBinding{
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

// asInt64 converts int64, int, or float64 (truncating any fractional part) to int64.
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
