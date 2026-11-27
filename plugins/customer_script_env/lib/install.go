package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/lariv-in/lariv/core"
	customer "github.com/lariv-in/lariv/plugins/customer/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers customer bindings in script_env and the HITL-gated
// delete_customer binding in llm_assistant.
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

	regCtx("create_customer", `create_customer({ company_id?, individual_id? }) -> int  // new or existing customer id. Exactly one of company_id or individual_id is set. GST state lives on the company or the contact.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_customer", args)
			if err != nil {
				return nil, err
			}
			input, err := parsePartyWrite(obj)
			if err != nil {
				return nil, err
			}
			createFn, ok := c.App.GetItem[customer.CreateCustomerFunc]("customer", "services", "create_customer")
			if !ok || createFn == nil {
				return nil, errors.New("customer.services.create_customer not available")
			}
			return createFn(c.Context, input)
		})
	})

	regCtx("update_customer", `update_customer({ id, company_id?, individual_id? }) -> int  // updated customer id. Exactly one of company_id or individual_id is set. GST state lives on the company or the contact.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_customer", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_customer requires a positive customer id")
			}
			input, err := parsePartyWrite(obj)
			if err != nil {
				return nil, err
			}
			updateFn, ok := c.App.GetItem[customer.UpdateCustomerFunc]("customer", "services", "update_customer")
			if !ok || updateFn == nil {
				return nil, errors.New("customer.services.update_customer not available")
			}
			return updateFn(c.Context, id, input)
		})
	})

	regCtx("get_customer", `get_customer({ id }) -> { id, name, is_individual, company_id, individual_id }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_customer", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("get_customer requires a positive customer id")
			}
			getFn, ok := c.App.GetItem[customer.GetCustomerFunc]("customer", "services", "get_customer")
			if !ok || getFn == nil {
				return nil, errors.New("customer.services.get_customer not available")
			}
			row, err := getFn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return customerMap(row), nil
		})
	})

	regCtx("search_customers", `search_customers({ query?, limit? }) -> { results: [{ id, name }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var query string
			limit := 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_customers", args)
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
			searchFn, ok := c.App.GetItem[customer.SearchCustomersFunc]("customer", "services", "search_customers")
			if !ok || searchFn == nil {
				return nil, errors.New("customer.services.search_customers not available")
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

func installHITLBindings(app *core.App) {
	regHITL, ok := app.GetItem[llmassistant.RegisterHITLFunc]("llm_assistant", "services", "register_hitl")
	if !ok || regHITL == nil {
		return
	}
	regHITL(llmassistant.HITLBinding{
		Name: "delete_customer",
		Doc:  "delete_customer({ id }) -> { deleted, id }  // requires human approval",
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("delete_customer", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("delete_customer requires a positive customer id")
			}
			delFn, ok := app.GetItem[customer.DeleteCustomerFunc]("customer", "services", "delete_customer")
			if !ok || delFn == nil {
				return nil, errors.New("customer.services.delete_customer not available")
			}
			if err := delFn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

func parsePartyWrite(obj map[string]any) (customer.CustomerWrite, error) {
	companyID, _ := asInt64(obj["company_id"])
	individualID, _ := asInt64(obj["individual_id"])
	hasCompany := companyID > 0
	hasIndividual := individualID > 0
	if hasCompany == hasIndividual {
		return customer.CustomerWrite{}, errors.New("select a company or a contact")
	}
	return customer.CustomerWrite{
		CompanyID:    companyID,
		IndividualID: individualID,
	}, nil
}

func customerMap(c customer.CustomerRecord) map[string]any {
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
