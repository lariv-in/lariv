package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/lariv-in/lariv/core"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

// Install registers transacting-party CRUD and search bindings in script_env
// and the HITL-gated delete_transacting_party binding in script_env. Missing
// registrar services are silently skipped; a nil app returns an error.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	if err := installHITLBindings(app); err != nil {
		return err
	}
	return nil
}

// installScriptBindings registers create_transacting_party, update_transacting_party,
// get_transacting_party, and search_transacting_parties when script_env.services.register_contextual is present.
func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("create_transacting_party", `create_transacting_party({ company_id?, individual_id? }) -> int  // new or existing transacting party id. Exactly one of company_id or individual_id is set. GST state lives on the company or the contact.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_transacting_party", args)
			if err != nil {
				return nil, err
			}
			input, err := parsePartyWrite(obj)
			if err != nil {
				return nil, err
			}
			createFn, ok := c.App.GetItem[party.CreateTransactingPartyFunc]("transacting_party", "services", "create_transacting_party")
			if !ok || createFn == nil {
				return nil, errors.New("transacting_party.services.create_transacting_party not available")
			}
			return createFn(c.Context, input)
		})
	})

	regCtx("update_transacting_party", `update_transacting_party({ id, company_id?, individual_id? }) -> int  // updated transacting party id. Exactly one of company_id or individual_id is set. GST state lives on the company or the contact.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_transacting_party", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_transacting_party requires a positive transacting party id")
			}
			input, err := parsePartyWrite(obj)
			if err != nil {
				return nil, err
			}
			updateFn, ok := c.App.GetItem[party.UpdateTransactingPartyFunc]("transacting_party", "services", "update_transacting_party")
			if !ok || updateFn == nil {
				return nil, errors.New("transacting_party.services.update_transacting_party not available")
			}
			return updateFn(c.Context, id, input)
		})
	})

	regCtx("get_transacting_party", `get_transacting_party({ id }) -> { id, name, is_individual, company_id, individual_id }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_transacting_party", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("get_transacting_party requires a positive transacting party id")
			}
			getFn, ok := c.App.GetItem[party.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
			if !ok || getFn == nil {
				return nil, errors.New("transacting_party.services.get_transacting_party not available")
			}
			row, err := getFn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return partyMap(row), nil
		})
	})

	regCtx("search_transacting_parties", `search_transacting_parties({ query?, limit? }) -> { results: [{ id, name }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var query string
			limit := 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_transacting_parties", args)
				if err != nil {
					return nil, err
				}
				query, _ = obj["query"].(string)
				if v, exists := obj["limit"]; exists && v != nil {
					if l, ok := asInt64(v); ok && l > 0 {
						if l > 50 {
							l = 50
						}
						limit = int(l)
					}
				}
			}
			searchFn, ok := c.App.GetItem[party.SearchTransactingPartiesFunc]("transacting_party", "services", "search_transacting_parties")
			if !ok || searchFn == nil {
				return nil, errors.New("transacting_party.services.search_transacting_parties not available")
			}
			rows, err := searchFn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				results = append(results, map[string]any{
					"id":   r.ID,
					"name": r.Name,
				})
			}
			return map[string]any{"results": results}, nil
		})
	})
}

// installHITLBindings registers delete_transacting_party when script_env.services.register_hitl is present.
func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}
	return regHITL(scriptenv.HITLBinding{
		Name:   "delete_transacting_party",
		Doc:    "delete_transacting_party({ id }) -> { deleted, id }  // requires human approval",
		Format: formatDeleteTransactingPartyHITL,
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("delete_transacting_party", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("delete_transacting_party requires a positive transacting party id")
			}
			delFn, ok := app.GetItem[party.DeleteTransactingPartyFunc]("transacting_party", "services", "delete_transacting_party")
			if !ok || delFn == nil {
				return nil, errors.New("transacting_party.services.delete_transacting_party not available")
			}
			if err := delFn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

// parsePartyWrite enforces that exactly one of company_id or individual_id is positive.
func parsePartyWrite(obj map[string]any) (party.TransactingPartyWrite, error) {
	companyID, _ := asInt64(obj["company_id"])
	individualID, _ := asInt64(obj["individual_id"])
	hasCompany := companyID > 0
	hasIndividual := individualID > 0
	if hasCompany == hasIndividual {
		return party.TransactingPartyWrite{}, errors.New("select a company or a contact")
	}
	return party.TransactingPartyWrite{
		CompanyID:    companyID,
		IndividualID: individualID,
	}, nil
}

// partyMap converts a TransactingPartyRecord into a JSON-subset map with dereferenced optional IDs.
func partyMap(c party.TransactingPartyRecord) map[string]any {
	var companyID any
	if c.CompanyID != nil {
		companyID = *c.CompanyID
	}
	var individualID any
	if c.IndividualID != nil {
		individualID = *c.IndividualID
	}
	return map[string]any{
		"id":            c.ID,
		"name":          c.Name,
		"is_individual": c.IsIndividual,
		"company_id":    companyID,
		"individual_id": individualID,
	}
}

// requireObjectArg asserts that args[0] is a non-nil map[string]any.
func requireObjectArg(name string, args []any) (map[string]any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	m, ok := args[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	return m, nil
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
