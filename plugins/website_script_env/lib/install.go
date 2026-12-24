package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	websitelib "github.com/lariv-in/lariv/plugins/website/lib"
)

// Install registers website route bindings in script_env and the HITL-gated
// delete_website_route binding in script_env.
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

// installScriptBindings registers create_website_route, update_website_route,
// get_website_route, and search_website_routes when script_env.services.register_contextual is present.
func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("create_website_route", "create_website_route({ path, page_id, is_active?, theme?, reference_ids? }) -> int  // create a website route and return its ID", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_website_route", args)
			if err != nil {
				return nil, err
			}
			createFn, ok := c.App.GetItem[websitelib.CreateRouteFunc]("website", "services", "create_route")
			if !ok || createFn == nil {
				return nil, errors.New("website.services.create_route not available")
			}
			pathVal, _ := obj["path"].(string)
			pageID, ok := asInt64(obj["page_id"])
			if !ok || pageID <= 0 {
				return nil, errors.New("create_website_route requires a positive page_id")
			}
			var isActive *bool
			if v, exists := obj["is_active"]; exists && v != nil {
				b, ok := v.(bool)
				if !ok {
					return nil, errors.New("is_active must be a boolean")
				}
				isActive = &b
			}
			theme, _ := obj["theme"].(string)
			refIDs, err := parseIDSlice(obj["reference_ids"])
			if err != nil {
				return nil, err
			}
			return createFn(c.Context, websitelib.CreateRouteInput{
				Path:         pathVal,
				PageID:       pageID,
				IsActive:     isActive,
				Theme:        theme,
				ReferenceIDs: refIDs,
			})
		})
	})

	regCtx("update_website_route", "update_website_route({ id, path?, page_id?, is_active?, theme?, reference_ids? }) -> int  // update an existing website route", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_website_route", args)
			if err != nil {
				return nil, err
			}
			updateFn, ok := c.App.GetItem[websitelib.UpdateRouteFunc]("website", "services", "update_route")
			if !ok || updateFn == nil {
				return nil, errors.New("website.services.update_route not available")
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_website_route requires a positive route id")
			}
			in := websitelib.UpdateRouteInput{ID: id}
			if v, exists := obj["path"]; exists && v != nil {
				s, ok := v.(string)
				if !ok {
					return nil, errors.New("path must be a string")
				}
				in.Path = &s
			}
			if v, exists := obj["page_id"]; exists && v != nil {
				pid, ok := asInt64(v)
				if !ok || pid <= 0 {
					return nil, errors.New("update_website_route requires a positive page_id")
				}
				in.PageID = &pid
			}
			if v, exists := obj["is_active"]; exists && v != nil {
				b, ok := v.(bool)
				if !ok {
					return nil, errors.New("is_active must be a boolean")
				}
				in.IsActive = &b
			}
			if v, exists := obj["theme"]; exists && v != nil {
				s, ok := v.(string)
				if !ok {
					return nil, errors.New("theme must be a string")
				}
				in.Theme = &s
			}
			if v, exists := obj["reference_ids"]; exists && v != nil {
				refs, err := parseIDSlice(v)
				if err != nil {
					return nil, err
				}
				in.ReferenceIDs = &refs
			}
			return updateFn(c.Context, in)
		})
	})

	regCtx("get_website_route", "get_website_route({ id }) -> { id, path, page_id, is_active, theme, reference_ids }  // inspect a website route by ID", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_website_route", args)
			if err != nil {
				return nil, err
			}
			getFn, ok := c.App.GetItem[websitelib.GetRouteFunc]("website", "services", "get_route")
			if !ok || getFn == nil {
				return nil, errors.New("website.services.get_route not available")
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("get_website_route requires a positive route id")
			}
			info, err := getFn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"id":            info.ID,
				"path":          info.Path,
				"page_id":       info.PageID,
				"is_active":     info.IsActive,
				"theme":         info.Theme,
				"reference_ids": info.ReferenceIDs,
			}, nil
		})
	})

	regCtx("search_website_routes", "search_website_routes({ query, limit? }) -> { results: [{ id, path, page_id, is_active, theme }] }  // search website routes", func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("search_website_routes", args)
			if err != nil {
				return nil, err
			}
			searchFn, ok := c.App.GetItem[websitelib.SearchRoutesFunc]("website", "services", "search_routes")
			if !ok || searchFn == nil {
				return nil, errors.New("website.services.search_routes not available")
			}
			q, _ := obj["query"].(string)
			if strings.TrimSpace(q) == "" {
				return nil, errors.New("search_website_routes requires query")
			}
			limit := 20
			if v, exists := obj["limit"]; exists && v != nil {
				l, ok := asInt64(v)
				if !ok || l <= 0 {
					return nil, errors.New("limit must be a positive integer")
				}
				limit = int(l)
			}
			rows, err := searchFn(c.Context, q, limit)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				results = append(results, map[string]any{
					"id":        r.ID,
					"path":      r.Path,
					"page_id":   r.PageID,
					"is_active": r.IsActive,
					"theme":     r.Theme,
				})
			}
			return map[string]any{"results": results}, nil
		})
	})
}

// installHITLBindings registers delete_website_route when script_env.services.register_hitl is present.
func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}
	return regHITL(scriptenv.HITLBinding{
		Name:   "delete_website_route",
		Doc:    "delete_website_route({ id }) -> { deleted, id }  // remove a website route URL mapping without deleting the page VNode",
		Format: formatDeleteWebsiteRouteHITL,
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("delete_website_route", args)
			if err != nil {
				return nil, err
			}
			delFn, ok := app.GetItem[websitelib.DeleteRouteFunc]("website", "services", "delete_route")
			if !ok || delFn == nil {
				return nil, errors.New("website.services.delete_route not available")
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("delete_website_route requires a positive route id")
			}
			if err := delFn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

// requireObjectArg checks that args[0] is a non-nil map[string]any.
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

// parseIDSlice parses an optional slice of positive integers, returning nil for
// nil. []any elements (from Lua conversion) must be positive integers; []int64
// (from Go callers) is returned directly without element positivity checks.
func parseIDSlice(v any) ([]int64, error) {
	if v == nil {
		return nil, nil
	}
	rawSlice, ok := v.([]any)
	if !ok {
		if typed, ok := v.([]int64); ok {
			return typed, nil
		}
		return nil, errors.New("reference_ids must be an array of positive integers")
	}
	out := make([]int64, 0, len(rawSlice))
	for _, item := range rawSlice {
		id, ok := asInt64(item)
		if !ok || id <= 0 {
			return nil, errors.New("reference_ids must contain positive integers")
		}
		out = append(out, id)
	}
	return out, nil
}
