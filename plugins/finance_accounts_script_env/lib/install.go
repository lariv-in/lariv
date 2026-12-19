package lib

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers contextual read-only finance account and preferences bindings
// in script_env and HITL-gated account CRUD, preferences update, and journal entry
// deletion bindings in script_env. Missing registrar services are silently skipped;
// a nil app returns an error.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	installHITLBindings(app)
	return nil
}

func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("account_balance", `account_balance({ id }) -> string`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("account_balance", args)
			if err != nil {
				return nil, err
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

	regCtx("get_account", `get_account({ id }) -> { id, code, name, is_group, balance_type, parent_id }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_account", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[financeaccounts.GetAccountFunc]("finance_accounts", "services", "get_account")
			if !ok || fn == nil {
				return nil, errors.New("finance_accounts.services.get_account not available")
			}
			acct, err := fn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return accountMap(acct), nil
		})
	})

	regCtx("search_accounts", `search_accounts({ query?, parent_id?, is_group?, limit? }) -> { results: [{ id, code, name, is_group, balance_type, parent_id }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var filter financeaccounts.AccountSearch
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_accounts", args)
				if err != nil {
					return nil, err
				}
				if q, ok := obj["query"].(string); ok {
					filter.Query = q
				}
				parentID, err := parseOptPositiveInt64(obj, "parent_id")
				if err != nil {
					return nil, err
				}
				filter.ParentID = parentID
				isGroup, err := parseOptBool(obj, "is_group")
				if err != nil {
					return nil, err
				}
				filter.IsGroup = isGroup
				if v, exists := obj["limit"]; exists && v != nil {
					l, ok := asInt64(v)
					if !ok || l <= 0 {
						return nil, errors.New("limit must be a positive integer")
					}
					if l > 50 {
						l = 50
					}
					filter.Limit = int(l)
				}
			}
			fn, ok := c.App.GetItem[financeaccounts.SearchAccountsFunc]("finance_accounts", "services", "search_accounts")
			if !ok || fn == nil {
				return nil, errors.New("finance_accounts.services.search_accounts not available")
			}
			rows, err := fn(c.Context, filter)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, a := range rows {
				results = append(results, accountMap(a))
			}
			return map[string]any{"results": results}, nil
		})
	})

	regCtx("get_accounting_preferences", `get_accounting_preferences() -> { default_currency_id, default_currency_name, addons: { <addon_id>: { ... } } }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, _ ...any) (any, error) {
			fn, ok := c.App.GetItem[financeaccounts.GetAccountingPreferencesFunc]("finance_accounts", "services", "get_accounting_preferences")
			if !ok || fn == nil {
				return nil, errors.New("finance_accounts.services.get_accounting_preferences not available")
			}
			prefs, err := fn(c.Context)
			if err != nil {
				return nil, err
			}
			return preferencesMap(prefs), nil
		})
	})
}

func installHITLBindings(app *core.App) {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return
	}

	regHITL(scriptenv.HITLBinding{
		Name: "create_account",
		Doc:  "create_account({ name, code, balance_type, is_group?, parent_id? }) -> { id, code, name, is_group, balance_type, parent_id } // requires human approval",
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("create_account", args)
			if err != nil {
				return nil, err
			}
			input, err := parseAccountWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[financeaccounts.CreateAccountFunc]("finance_accounts", "services", "create_account")
			if !ok || fn == nil {
				return nil, errors.New("finance_accounts.services.create_account not available")
			}
			saved, err := fn(ctx, input)
			if err != nil {
				return nil, err
			}
			return accountMap(saved), nil
		},
	})

	regHITL(scriptenv.HITLBinding{
		Name: "update_account",
		Doc:  "update_account({ id, name, code, balance_type, is_group?, parent_id? }) -> { id, code, name, is_group, balance_type, parent_id } // requires human approval",
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("update_account", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_account requires a positive id")
			}
			input, err := parseAccountWrite(obj)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[financeaccounts.UpdateAccountFunc]("finance_accounts", "services", "update_account")
			if !ok || fn == nil {
				return nil, errors.New("finance_accounts.services.update_account not available")
			}
			saved, err := fn(ctx, id, input)
			if err != nil {
				return nil, err
			}
			return accountMap(saved), nil
		},
	})

	regHITL(scriptenv.HITLBinding{
		Name: "delete_account",
		Doc:  "delete_account({ id }) -> { deleted, id } // requires human approval",
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_account", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[financeaccounts.DeleteAccountFunc]("finance_accounts", "services", "delete_account")
			if !ok || fn == nil {
				return nil, errors.New("finance_accounts.services.delete_account not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})

	regHITL(scriptenv.HITLBinding{
		Name: "update_accounting_preferences",
		Doc:  "update_accounting_preferences({ default_currency_id?, addons?: { <addon_id>: { ... } } }) -> { default_currency_id, default_currency_name, addons } // partial update; omitted keys keep current values; call get_accounting_preferences() to see addon IDs and fields; requires human approval",
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			var update financeaccounts.AccountingPreferencesUpdate
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("update_accounting_preferences", args)
				if err != nil {
					return nil, err
				}
				if rawCur, exists := obj["default_currency_id"]; exists {
					update.SetDefaultCurrencyID = true
					if rawCur != nil {
						n, ok := asInt64(rawCur)
						if !ok || n < 0 {
							return nil, errors.New("default_currency_id must be a positive integer, 0, or null")
						}
						if n > 0 {
							update.DefaultCurrencyID = &n
						}
					}
				}
				if rawAddons, exists := obj["addons"]; exists && rawAddons != nil {
					addonsObj, ok := rawAddons.(map[string]any)
					if !ok {
						return nil, errors.New("addons must be an object mapping addon IDs to field objects")
					}
					update.Addons = make(map[string]map[string]any, len(addonsObj))
					for id, v := range addonsObj {
						fields, ok := v.(map[string]any)
						if !ok {
							return nil, fmt.Errorf("addons.%s must be an object", id)
						}
						update.Addons[id] = fields
					}
				}
			}
			fn, ok := a.GetItem[financeaccounts.UpdateAccountingPreferencesFunc]("finance_accounts", "services", "update_accounting_preferences")
			if !ok || fn == nil {
				return nil, errors.New("finance_accounts.services.update_accounting_preferences not available")
			}
			prefs, err := fn(ctx, update)
			if err != nil {
				return nil, err
			}
			return preferencesMap(prefs), nil
		},
	})

	regHITL(scriptenv.HITLBinding{
		Name: "confirm_delete_journal_entry",
		Doc:  "confirm_delete_journal_entry({ id }) -> { deleted, id } // requires human approval",
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("confirm_delete_journal_entry", args)
			if err != nil {
				return nil, err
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

func parseAccountWrite(obj map[string]any) (financeaccounts.AccountWrite, error) {
	name, _ := obj["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return financeaccounts.AccountWrite{}, errors.New("name is required")
	}
	codeVal, ok := asInt64(obj["code"])
	if !ok || codeVal <= 0 || codeVal > math.MaxInt32 {
		return financeaccounts.AccountWrite{}, errors.New("code must be a positive 32-bit integer")
	}
	rawBT, _ := obj["balance_type"].(string)
	bt, err := parseBalanceType(rawBT)
	if err != nil {
		return financeaccounts.AccountWrite{}, err
	}
	isGroup, err := parseOptBool(obj, "is_group")
	if err != nil {
		return financeaccounts.AccountWrite{}, err
	}
	parentID, err := parseOptPositiveInt64(obj, "parent_id")
	if err != nil {
		return financeaccounts.AccountWrite{}, err
	}
	return financeaccounts.AccountWrite{
		Name:        name,
		Code:        int32(codeVal),
		IsGroup:     isGroup != nil && *isGroup,
		BalanceType: bt,
		ParentID:    parentID,
	}, nil
}

func parseBalanceType(raw string) (financeaccounts.BalanceType, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debit":
		return financeaccounts.BalanceDebit, nil
	case "credit":
		return financeaccounts.BalanceCredit, nil
	default:
		return "", errors.New("balance_type must be Debit or Credit")
	}
}

func accountMap(a financeaccounts.Account) map[string]any {
	return map[string]any{
		"id":           a.ID,
		"code":         int64(a.Code),
		"name":         a.Name,
		"is_group":     a.IsGroup,
		"balance_type": string(a.BalanceType),
		"parent_id":    derefInt64(a.ParentID),
	}
}

func preferencesMap(p financeaccounts.AccountingPreferencesInfo) map[string]any {
	addons := make(map[string]any, len(p.Addons))
	for k, v := range p.Addons {
		addons[k] = v
	}
	return map[string]any{
		"default_currency_id":   derefInt64(p.DefaultCurrencyID),
		"default_currency_name": p.DefaultCurrencyName,
		"addons":                addons,
	}
}

func derefInt64(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func requireObjectArg(name string, args []any) (map[string]any, error) {
	if len(args) == 0 || args[0] == nil {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	obj, ok := args[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	return obj, nil
}

func parseIDArg(name string, args []any) (int64, error) {
	obj, err := requireObjectArg(name, args)
	if err != nil {
		return 0, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return 0, fmt.Errorf("%s requires a positive id", name)
	}
	return id, nil
}

func parseOptPositiveInt64(obj map[string]any, key string) (*int64, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	n, ok := asInt64(v)
	if !ok || n <= 0 {
		return nil, fmt.Errorf("%s must be a positive integer", key)
	}
	return &n, nil
}

func parseOptBool(obj map[string]any, key string) (*bool, error) {
	v, exists := obj[key]
	if !exists || v == nil {
		return nil, nil
	}
	b, ok := v.(bool)
	if !ok {
		return nil, fmt.Errorf("%s must be a boolean", key)
	}
	return &b, nil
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
