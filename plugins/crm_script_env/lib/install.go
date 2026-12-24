package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	crm "github.com/lariv-in/lariv/plugins/crm/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers CRM lead, lead-update, and lead-tag bindings in script_env
// and HITL-gated delete bindings in script_env. Missing registrar services
// are silently skipped; a nil app returns an error.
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

// installScriptBindings registers the 18 CRM script_env bindings when
// script_env.services.register_contextual is present.
func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("create_lead", `create_lead({ transacting_party_id, source?, notes?, assigned_to_id?, order_expected_date?, tag_ids? }) -> int  // new lead id`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_lead", args)
			if err != nil {
				return nil, err
			}
			input, err := parseLeadWrite(obj, false)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.CreateLeadFunc]("crm", "services", "create_lead")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.create_lead not available")
			}
			return fn(c.Context, input)
		})
	})

	regCtx("update_lead", `update_lead({ id, transacting_party_id, source?, notes?, assigned_to_id?, order_expected_date?, tag_ids? }) -> int  // updated lead id`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_lead", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_lead requires a positive lead id")
			}
			input, err := parseLeadWrite(obj, true)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.UpdateLeadFunc]("crm", "services", "update_lead")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.update_lead not available")
			}
			return fn(c.Context, id, input)
		})
	})

	regCtx("get_lead", `get_lead({ id }) -> { id, transacting_party_id, status, source, notes, assigned_to_id, order_expected_date, tag_ids, updated_at }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_lead", "lead", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.GetLeadFunc]("crm", "services", "get_lead")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.get_lead not available")
			}
			rec, err := fn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return leadRecordMap(rec, usersLib.Location(app, c.Context)), nil
		})
	})

	registerSearchLeads := func(name, doc, fixedStatus string) {
		regCtx(name, doc, func(_ scriptenv.Ctx) scriptenv.Binding {
			return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
				query, limit := parseSearchArgs(args)
				status := fixedStatus
				if status == "" && len(args) > 0 && args[0] != nil {
					if obj, ok := args[0].(map[string]any); ok {
						if s, ok := obj["status"].(string); ok {
							status = strings.TrimSpace(s)
						}
					}
				}
				fn, ok := c.App.GetItem[crm.SearchLeadsFunc]("crm", "services", "search_leads")
				if !ok || fn == nil {
					return nil, errors.New("crm.services.search_leads not available")
				}
				rows, err := fn(c.Context, query, status, limit)
				if err != nil {
					return nil, err
				}
				results := make([]map[string]any, 0, len(rows))
				for _, r := range rows {
					results = append(results, map[string]any{
						"id":                   r.LeadID,
						"transacting_party_id": r.TransactingPartyID,
						"name":                 r.Name,
						"company":              r.Company,
						"email":                r.Email,
						"source":               r.Source,
						"status":               strings.ToLower(r.Status),
					})
				}
				return map[string]any{"results": results}, nil
			})
		})
	}

	registerSearchLeads("search_leads", `search_leads({ query?, limit?, status? }) -> { results: [{ id, transacting_party_id, status, ... }] }`, "")
	registerSearchLeads("search_active_leads", `search_active_leads({ query?, limit? }) -> { results: [{ id, transacting_party_id, status }] }`, crm.LeadStatusActive)
	registerSearchLeads("search_converted_leads", `search_converted_leads({ query?, limit? }) -> { results: [{ id, transacting_party_id, status }] }`, crm.LeadStatusConverted)
	registerSearchLeads("search_failed_leads", `search_failed_leads({ query?, limit? }) -> { results: [{ id, transacting_party_id, status }] }`, crm.LeadStatusFailed)

	regCtx("convert_lead", `convert_lead({ id }) -> int  // converted-lead id`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("convert_lead", "lead", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.ConvertLeadFunc]("crm", "services", "convert_lead")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.convert_lead not available")
			}
			return fn(c.Context, id)
		})
	})

	regCtx("fail_lead", `fail_lead({ id, reason? }) -> int  // failed-lead id`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("fail_lead", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("fail_lead requires a positive lead id")
			}
			var reasonPtr *string
			if r, ok := obj["reason"].(string); ok {
				reasonPtr = &r
			}
			fn, ok := c.App.GetItem[crm.FailLeadFunc]("crm", "services", "fail_lead")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.fail_lead not available")
			}
			return fn(c.Context, id, reasonPtr)
		})
	})

	regCtx("reactivate_lead", `reactivate_lead({ id }) -> int  // reactivated lead id`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("reactivate_lead", "lead", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.ReactivateLeadFunc]("crm", "services", "reactivate_lead")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.reactivate_lead not available")
			}
			if err := fn(c.Context, id); err != nil {
				return nil, err
			}
			return id, nil
		})
	})

	// Lead update bindings

	regCtx("create_lead_update", `create_lead_update({ lead_id, description, datetime?, created_by_id? }) -> int`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_lead_update", args)
			if err != nil {
				return nil, err
			}
			input, err := parseLeadUpdateWrite(c, obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.CreateLeadUpdateFunc]("crm", "services", "create_lead_update")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.create_lead_update not available")
			}
			u, err := fn(c.Context, input)
			if err != nil {
				return nil, err
			}
			return u.ID, nil
		})
	})

	regCtx("update_lead_update", `update_lead_update({ id, lead_id, description, datetime?, created_by_id? }) -> int`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_lead_update", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_lead_update requires a positive lead update id")
			}
			input, err := parseLeadUpdateWrite(c, obj)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.UpdateLeadUpdateFunc]("crm", "services", "update_lead_update")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.update_lead_update not available")
			}
			u, err := fn(c.Context, id, input)
			if err != nil {
				return nil, err
			}
			return u.ID, nil
		})
	})

	regCtx("get_lead_update", `get_lead_update({ id }) -> { id, lead_id, created_by_id, datetime, description }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_lead_update", "lead update", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.GetLeadUpdateFunc]("crm", "services", "get_lead_update")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.get_lead_update not available")
			}
			u, err := fn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return leadUpdateMap(u, usersLib.Location(app, c.Context)), nil
		})
	})

	regCtx("search_lead_updates", `search_lead_updates({ lead_id?, query?, limit? }) -> { results: [{ id, lead_id, created_by_id, datetime, description }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
			var leadID int64
			if len(args) > 0 && args[0] != nil {
				if obj, ok := args[0].(map[string]any); ok {
					leadID, _ = asInt64(obj["lead_id"])
				}
			}
			fn, ok := c.App.GetItem[crm.SearchLeadUpdatesFunc]("crm", "services", "search_lead_updates")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.search_lead_updates not available")
			}
			rows, err := fn(c.Context, leadID, query, limit)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(app, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, u := range rows {
				results = append(results, leadUpdateMap(u, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	// Lead tag bindings

	regCtx("create_lead_tag", `create_lead_tag({ name, color? }) -> int`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_lead_tag", args)
			if err != nil {
				return nil, err
			}
			name, _ := obj["name"].(string)
			color, _ := obj["color"].(string)
			fn, ok := c.App.GetItem[crm.CreateLeadTagFunc]("crm", "services", "create_lead_tag")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.create_lead_tag not available")
			}
			t, err := fn(c.Context, name, color)
			if err != nil {
				return nil, err
			}
			return t.ID, nil
		})
	})

	regCtx("update_lead_tag", `update_lead_tag({ id, name, color? }) -> int`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_lead_tag", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_lead_tag requires a positive lead tag id")
			}
			name, _ := obj["name"].(string)
			color, _ := obj["color"].(string)
			fn, ok := c.App.GetItem[crm.UpdateLeadTagFunc]("crm", "services", "update_lead_tag")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.update_lead_tag not available")
			}
			t, err := fn(c.Context, id, name, color)
			if err != nil {
				return nil, err
			}
			return t.ID, nil
		})
	})

	regCtx("get_lead_tag", `get_lead_tag({ id }) -> { id, name, color }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			id, err := parseIDArg("get_lead_tag", "lead tag", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[crm.GetLeadTagFunc]("crm", "services", "get_lead_tag")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.get_lead_tag not available")
			}
			t, err := fn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": t.ID, "name": t.Name, "color": t.Color}, nil
		})
	})

	regCtx("search_lead_tags", `search_lead_tags({ query?, limit? }) -> { results: [{ id, name, color }] }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, limit := parseSearchArgs(args)
			fn, ok := c.App.GetItem[crm.SearchLeadTagsFunc]("crm", "services", "search_lead_tags")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.search_lead_tags not available")
			}
			rows, err := fn(c.Context, query, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, t := range rows {
				results = append(results, map[string]any{"id": t.ID, "name": t.Name, "color": t.Color})
			}
			return map[string]any{"results": results}, nil
		})
	})
}

// installHITLBindings registers delete_lead, delete_lead_update, and
// delete_lead_tag when script_env.services.register_hitl is present.
func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}

	if err := regHITL(scriptenv.HITLBinding{
		Name:   "delete_lead",
		Doc:    "delete_lead({ id }) -> { deleted, id }  // requires human approval. Converted and failed leads cannot be deleted.",
		Format: formatDeleteLeadHITL,
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_lead", "lead", args)
			if err != nil {
				return nil, err
			}
			fn, ok := app.GetItem[crm.DeleteLeadFunc]("crm", "services", "delete_lead")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.delete_lead not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	}); err != nil {
		return err
	}

	if err := regHITL(scriptenv.HITLBinding{
		Name:   "delete_lead_update",
		Doc:    "delete_lead_update({ id }) -> { deleted, id }  // requires human approval",
		Format: formatDeleteLeadUpdateHITL,
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_lead_update", "lead update", args)
			if err != nil {
				return nil, err
			}
			fn, ok := app.GetItem[crm.DeleteLeadUpdateFunc]("crm", "services", "delete_lead_update")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.delete_lead_update not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	}); err != nil {
		return err
	}

	return regHITL(scriptenv.HITLBinding{
		Name:   "delete_lead_tag",
		Doc:    "delete_lead_tag({ id }) -> { deleted, id }  // requires human approval. Removes the tag from leads.",
		Format: formatDeleteLeadTagHITL,
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			id, err := parseIDArg("delete_lead_tag", "lead tag", args)
			if err != nil {
				return nil, err
			}
			fn, ok := app.GetItem[crm.DeleteLeadTagFunc]("crm", "services", "delete_lead_tag")
			if !ok || fn == nil {
				return nil, errors.New("crm.services.delete_lead_tag not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

// parseLeadWrite validates transacting_party_id, optional source enum, optional
// YYYY-MM-DD order_expected_date, and tag_ids. On updates, omitting tag_ids (or
// passing a non-slice value) leaves ReplaceTags false so existing tags are kept.
func parseLeadWrite(obj map[string]any, isUpdate bool) (crm.LeadWrite, error) {
	customerID, _ := asInt64(obj["transacting_party_id"])
	if customerID <= 0 {
		return crm.LeadWrite{}, errors.New("transacting_party_id must be a positive integer")
	}
	var srcPtr *string
	if s, ok := obj["source"].(string); ok && strings.TrimSpace(s) != "" {
		trimmed := strings.TrimSpace(s)
		switch trimmed {
		case crm.LeadSourceWebForm, crm.LeadSourceColdOutreach, crm.LeadSourceScrapeList, crm.LeadSourceReferral, crm.LeadSourceOther:
			srcPtr = &trimmed
		default:
			return crm.LeadWrite{}, fmt.Errorf("invalid source %q", s)
		}
	}
	var notesPtr *string
	if n, ok := obj["notes"].(string); ok && strings.TrimSpace(n) != "" {
		notesPtr = &n
	}
	var assignedPtr *int64
	if a, ok := asInt64(obj["assigned_to_id"]); ok && a > 0 {
		assignedPtr = &a
	}
	var expectedPtr *time.Time
	if d, ok := obj["order_expected_date"].(string); ok && strings.TrimSpace(d) != "" {
		dt, err := time.Parse("2006-01-02", strings.TrimSpace(d))
		if err != nil {
			return crm.LeadWrite{}, errors.New("order_expected_date must be YYYY-MM-DD")
		}
		expectedPtr = &dt
	}

	tagIDs, hasTags := parseInt64Slice(obj["tag_ids"])
	return crm.LeadWrite{
		TransactingPartyID: customerID,
		Source:             srcPtr,
		Notes:              notesPtr,
		AssignedToID:       assignedPtr,
		OrderExpectedDate:  expectedPtr,
		TagIDs:             tagIDs,
		ReplaceTags:        !isUpdate || hasTags,
	}, nil
}

// parseLeadUpdateWrite validates lead_id, description, optional datetime
// (RFC3339, YYYY-MM-DDTHH:MM:SS, or YYYY-MM-DDTHH:MM; defaults to now UTC), and
// created_by_id (falling back to the users.current_user bus key).
func parseLeadUpdateWrite(c scriptenv.Ctx, obj map[string]any) (crm.LeadUpdateWrite, error) {
	leadID, ok := asInt64(obj["lead_id"])
	if !ok || leadID <= 0 {
		return crm.LeadUpdateWrite{}, errors.New("lead_id must be a positive integer")
	}
	desc, _ := obj["description"].(string)
	if strings.TrimSpace(desc) == "" {
		return crm.LeadUpdateWrite{}, errors.New("description is required")
	}
	dt := time.Now().UTC()
	if raw, ok := obj["datetime"].(string); ok && strings.TrimSpace(raw) != "" {
		var parsed bool
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
			if t, err := time.Parse(layout, strings.TrimSpace(raw)); err == nil {
				dt = t.UTC()
				parsed = true
				break
			}
		}
		if !parsed {
			return crm.LeadUpdateWrite{}, errors.New("datetime must be RFC3339 or YYYY-MM-DDTHH:MM")
		}
	}
	createdByID, _ := asInt64(obj["created_by_id"])
	if createdByID <= 0 {
		if fn, ok := c.App.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user"); ok && fn != nil {
			if uid, _, _, ok := fn(c.Context); ok && uid > 0 {
				createdByID = uid
			}
		}
	}
	if createdByID <= 0 {
		return crm.LeadUpdateWrite{}, errors.New("created_by_id is required outside an authenticated session")
	}
	return crm.LeadUpdateWrite{
		LeadID:      leadID,
		CreatedByID: createdByID,
		Datetime:    dt,
		Description: desc,
	}, nil
}

// leadRecordMap converts a crm.LeadRecord into a JSON-subset map, formatting
// order_expected_date as YYYY-MM-DD and updated_at as RFC3339 in loc (default UTC).
func leadRecordMap(r crm.LeadRecord, loc *time.Location) map[string]any {
	if loc == nil {
		loc = time.UTC
	}
	var src any
	if r.Source != nil {
		src = *r.Source
	}
	var notes any
	if r.Notes != nil {
		notes = *r.Notes
	}
	var assignedTo any
	if r.AssignedToID != nil {
		assignedTo = *r.AssignedToID
	}
	var expected any
	if r.OrderExpectedDate != nil {
		expected = r.OrderExpectedDate.Format("2006-01-02")
	}
	var updatedAt any
	if r.UpdatedAt != nil {
		updatedAt = r.UpdatedAt.In(loc).Format(time.RFC3339)
	}
	return map[string]any{
		"id":                   r.ID,
		"transacting_party_id": r.TransactingPartyID,
		"status":               r.Status,
		"source":               src,
		"notes":                notes,
		"assigned_to_id":       assignedTo,
		"order_expected_date":  expected,
		"tag_ids":              r.TagIDs,
		"updated_at":           updatedAt,
	}
}

// leadUpdateMap converts a crm.LeadUpdate into a JSON-subset map with RFC3339
// datetime in loc (default UTC).
func leadUpdateMap(u crm.LeadUpdate, loc *time.Location) map[string]any {
	if loc == nil {
		loc = time.UTC
	}
	return map[string]any{
		"id":            u.ID,
		"lead_id":       u.LeadID,
		"created_by_id": u.CreatedByID,
		"datetime":      u.Datetime.In(loc).Format(time.RFC3339),
		"description":   u.Description,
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

// parseIDArg extracts a required positive integer "id" field from args[0].
func parseIDArg(name, noun string, args []any) (int64, error) {
	obj, err := requireObjectArg(name, args)
	if err != nil {
		return 0, err
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return 0, fmt.Errorf("%s requires a positive %s id", name, noun)
	}
	return id, nil
}

// parseSearchArgs extracts optional query and limit (default 20, capped at 50),
// silently ignoring missing or non-object arguments.
func parseSearchArgs(args []any) (string, int) {
	var query string
	limit := 20
	if len(args) > 0 && args[0] != nil {
		if obj, ok := args[0].(map[string]any); ok {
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
	}
	return query, limit
}

// asInt64 converts int, int64, or float64 (truncating any fractional part) to int64.
func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}

// parseInt64Slice extracts positive integers from a []any slice. Non-slice values
// (including empty maps decoded from Lua {}) return (nil, false).
func parseInt64Slice(v any) ([]int64, bool) {
	if v == nil {
		return nil, false
	}
	raw, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]int64, 0, len(raw))
	for _, item := range raw {
		if n, ok := asInt64(item); ok && n > 0 {
			out = append(out, n)
		}
	}
	return out, true
}
