package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers contact CRUD and search bindings in script_env and the
// HITL-gated delete_contact binding in script_env. Missing registrar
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

// installScriptBindings registers create_contact, update_contact, get_contact,
// and search_contacts when script_env.services.register_contextual is present.
func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("create_contact", `create_contact({ name, company_id?, email?, phone?, is_primary? }) -> int  // new contact id. name is required. company_id, when set, must exist.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_contact", args)
			if err != nil {
				return nil, err
			}
			input, err := parseContactWrite(obj)
			if err != nil {
				return nil, err
			}
			createFn, ok := c.App.GetItem[contacts.CreateContactFunc]("contacts", "services", "create_contact")
			if !ok || createFn == nil {
				return nil, errors.New("contacts.services.create_contact not available")
			}
			saved, err := createFn(c.Context, input)
			if err != nil {
				return nil, err
			}
			return saved.ID, nil
		})
	})

	regCtx("update_contact", `update_contact({ id, name, company_id?, email?, phone?, is_primary? }) -> int  // updated contact id (full replace)`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_contact", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_contact requires a positive contact id")
			}
			input, err := parseContactWrite(obj)
			if err != nil {
				return nil, err
			}
			updateFn, ok := c.App.GetItem[contacts.UpdateContactFunc]("contacts", "services", "update_contact")
			if !ok || updateFn == nil {
				return nil, errors.New("contacts.services.update_contact not available")
			}
			saved, err := updateFn(c.Context, id, input)
			if err != nil {
				return nil, err
			}
			return saved.ID, nil
		})
	})

	regCtx("get_contact", `get_contact({ id }) -> { id, company_id, name, email, phone, is_primary }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_contact", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("get_contact requires a positive contact id")
			}
			getFn, ok := c.App.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact")
			if !ok || getFn == nil {
				return nil, errors.New("contacts.services.get_contact not available")
			}
			row, err := getFn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return contactMap(row), nil
		})
	})

	regCtx("search_contacts", `search_contacts({ query?, limit? }) -> { results: [{ id, company_id, name, email, phone, is_primary }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var query string
			limit := 20
			if len(args) > 0 && args[0] != nil {
				obj, err := requireObjectArg("search_contacts", args)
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
			searchFn, ok := c.App.GetItem[contacts.SearchContactsFunc]("contacts", "services", "search_contacts")
			if !ok || searchFn == nil {
				return nil, errors.New("contacts.services.search_contacts not available")
			}
			rows, err := searchFn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				results = append(results, contactMap(r))
			}
			return map[string]any{"results": results}, nil
		})
	})
}

// installHITLBindings registers delete_contact when script_env.services.register_hitl is present.
func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}
	return regHITL(scriptenv.HITLBinding{
		Name:   "delete_contact",
		Doc:    "delete_contact({ id }) -> { deleted, id }  // requires human approval",
		Format: formatDeleteContactHITL,
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("delete_contact", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("delete_contact requires a positive contact id")
			}
			delFn, ok := app.GetItem[contacts.DeleteContactFunc]("contacts", "services", "delete_contact")
			if !ok || delFn == nil {
				return nil, errors.New("contacts.services.delete_contact not available")
			}
			if err := delFn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

// parseContactWrite validates required name and optional phone number, and
// coerces positive company_id values (ignoring non-positive or non-numeric ones).
func parseContactWrite(obj map[string]any) (contacts.ContactWrite, error) {
	name, _ := obj["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return contacts.ContactWrite{}, errors.New("name is required")
	}
	var companyID *int64
	if v, exists := obj["company_id"]; exists && v != nil {
		if id, ok := asInt64(v); ok && id > 0 {
			companyID = &id
		}
	}
	isPrimary, _ := obj["is_primary"].(bool)
	phone, err := optPhone(obj["phone"])
	if err != nil {
		return contacts.ContactWrite{}, err
	}
	return contacts.ContactWrite{
		CompanyID: companyID,
		Name:      name,
		Email:     optStr(obj["email"]),
		Phone:     phone,
		IsPrimary: isPrimary,
	}, nil
}

// contactMap converts a contacts.Contact into a JSON-subset map with dereferenced optional fields.
func contactMap(c contacts.Contact) map[string]any {
	var companyID any
	if c.CompanyID != nil {
		companyID = *c.CompanyID
	}
	return map[string]any{
		"id":         c.ID,
		"company_id": companyID,
		"name":       c.Name,
		"email":      derefStr(c.Email),
		"phone":      derefPhone(c.Phone),
		"is_primary": c.IsPrimary,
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
