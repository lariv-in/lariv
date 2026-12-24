package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers company CRUD and search bindings in script_env and the
// HITL-gated delete_company binding in script_env. Missing registrar
// services are silently skipped; a nil app returns an error.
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

// installScriptBindings registers create_company, update_company, get_company,
// and search_companies when script_env.services.register_contextual is present.
func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("create_company", `create_company({ name, address_line_1?, address_line_2?, city?, pincode?, state?, website?, gstin?, cin?, pan?, phone?, email? }) -> int  // new company id. name is required. state is a GST code such as "27" or state name such as "Maharashtra"; blank clears it.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_company", args)
			if err != nil {
				return nil, err
			}
			input, err := parseCompanyWrite(obj)
			if err != nil {
				return nil, err
			}
			createFn, ok := c.App.GetItem[companies.CreateCompanyFunc]("companies", "services", "create_company")
			if !ok || createFn == nil {
				return nil, errors.New("companies.services.create_company not available")
			}
			saved, err := createFn(c.Context, input)
			if err != nil {
				return nil, err
			}
			return saved.ID, nil
		})
	})

	regCtx("update_company", `update_company({ id, name, address_line_1?, address_line_2?, city?, pincode?, state?, website?, gstin?, cin?, pan?, phone?, email? }) -> int  // updated company id (full replace). state is a GST code or state name; blank clears it.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_company", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_company requires a positive company id")
			}
			input, err := parseCompanyWrite(obj)
			if err != nil {
				return nil, err
			}
			updateFn, ok := c.App.GetItem[companies.UpdateCompanyFunc]("companies", "services", "update_company")
			if !ok || updateFn == nil {
				return nil, errors.New("companies.services.update_company not available")
			}
			saved, err := updateFn(c.Context, id, input)
			if err != nil {
				return nil, err
			}
			return saved.ID, nil
		})
	})

	regCtx("get_company", `get_company({ id }) -> { id, name, address_line_1, address_line_2, city, pincode, state, website, gstin, cin, pan, phone, email }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_company", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("get_company requires a positive company id")
			}
			getFn, ok := c.App.GetItem[companies.GetCompanyFunc]("companies", "services", "get_company")
			if !ok || getFn == nil {
				return nil, errors.New("companies.services.get_company not available")
			}
			row, err := getFn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return companyMap(row), nil
		})
	})

	regCtx("search_companies", `search_companies({ query?, limit? }) -> { results: [{ id, name, city, email, phone }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var query string
			limit := 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_companies", args)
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
			searchFn, ok := c.App.GetItem[companies.SearchCompaniesFunc]("companies", "services", "search_companies")
			if !ok || searchFn == nil {
				return nil, errors.New("companies.services.search_companies not available")
			}
			rows, err := searchFn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				results = append(results, map[string]any{
					"id":    r.ID,
					"name":  r.Name,
					"city":  derefStr(r.City),
					"email": derefStr(r.Email),
					"phone": derefPhone(r.Phone),
				})
			}
			return map[string]any{"results": results}, nil
		})
	})
}

// installHITLBindings registers delete_company when script_env.services.register_hitl is present.
func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}
	return regHITL(scriptenv.HITLBinding{
		Name:   "delete_company",
		Doc:    "delete_company({ id }) -> { deleted, id }  // requires human approval",
		Format: formatDeleteCompanyHITL,
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("delete_company", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("delete_company requires a positive company id")
			}
			delFn, ok := app.GetItem[companies.DeleteCompanyFunc]("companies", "services", "delete_company")
			if !ok || delFn == nil {
				return nil, errors.New("companies.services.delete_company not available")
			}
			if err := delFn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

// parseCompanyWrite validates required name, GST state code/name, and phone
// number before building a companies.CompanyWrite payload.
func parseCompanyWrite(obj map[string]any) (companies.CompanyWrite, error) {
	name, _ := obj["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return companies.CompanyWrite{}, errors.New("name is required")
	}
	rawState, _ := obj["state"].(string)
	state, err := parseStateCode(rawState)
	if err != nil {
		return companies.CompanyWrite{}, err
	}
	phone, err := optPhone(obj["phone"])
	if err != nil {
		return companies.CompanyWrite{}, err
	}
	return companies.CompanyWrite{
		Name:         name,
		AddressLine1: optStr(obj["address_line_1"]),
		AddressLine2: optStr(obj["address_line_2"]),
		City:         optStr(obj["city"]),
		Pincode:      optStr(obj["pincode"]),
		State:        state,
		Website:      optStr(obj["website"]),
		GSTIN:        optStr(obj["gstin"]),
		CIN:          optStr(obj["cin"]),
		PAN:          optStr(obj["pan"]),
		Phone:        phone,
		Email:        optStr(obj["email"]),
	}, nil
}

// parseStateCode validates state against companies.GSTStateChoices (types/constants only),
// accepting full labels, numeric codes with optional leading zeros, state names after
// " — ", and legacy spellings (Odisha, Pondicherry, Andaman and Nicobar Islands).
// Blank input returns nil to clear the field.
func parseStateCode(raw string) (*string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	for _, ch := range companies.GSTStateChoices {
		if strings.EqualFold(ch.Label, trimmed) || ch.Code == strings.TrimLeft(trimmed, "0") {
			code := ch.Code
			return &code, nil
		}
		if idx := strings.Index(ch.Label, " — "); idx >= 0 {
			stateName := ch.Label[idx+len(" — "):]
			if strings.EqualFold(stateName, trimmed) {
				code := ch.Code
				return &code, nil
			}
		}
	}
	switch strings.ToUpper(trimmed) {
	case "ODISHA":
		code := "21"
		return &code, nil
	case "PONDICHERRY":
		code := "34"
		return &code, nil
	case "ANDAMAN AND NICOBAR ISLANDS":
		code := "35"
		return &code, nil
	}
	return nil, errors.New("select a state from the list")
}

// companyMap converts a companies.Company into a JSON-subset map with dereferenced optional fields.
func companyMap(c companies.Company) map[string]any {
	return map[string]any{
		"id":             c.ID,
		"name":           c.Name,
		"address_line_1": derefStr(c.AddressLine1),
		"address_line_2": derefStr(c.AddressLine2),
		"city":           derefStr(c.City),
		"pincode":        derefStr(c.Pincode),
		"state":          derefStr(c.State),
		"website":        derefStr(c.Website),
		"gstin":          derefStr(c.GSTIN),
		"cin":            derefStr(c.CIN),
		"pan":            derefStr(c.PAN),
		"phone":          derefPhone(c.Phone),
		"email":          derefStr(c.Email),
	}
}

// optStr returns a trimmed non-empty string pointer, or nil for non-string or blank values.
func optStr(v any) *string {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// derefStr unwraps a string pointer for map output, returning nil when unset.
func derefStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// optPhone parses an optional phone string using pgdb.DefaultPhoneCountry (defaulting to "IN").
func optPhone(v any) (*pgdb.PhoneNumber, error) {
	s := optStr(v)
	if s == nil {
		return nil, nil
	}
	country := pgdb.DefaultPhoneCountry()
	if country == "" {
		country = "IN"
	}
	p, err := pgdb.ParsePhoneNumber(*s, country)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// derefPhone unwraps a PhoneNumber pointer to its string value, or nil when unset.
func derefPhone(p *pgdb.PhoneNumber) any {
	if p == nil {
		return nil
	}
	return string(*p)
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
