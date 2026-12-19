package lib

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

const (
	busNamespace                  = "documents"
	busDetailAddonsKey            = "detail_addons"
	busTemplateDetailAddonsKey    = "template_detail_addons"
	busTemplateDefaultsPatchesKey = "template_defaults_patches"
)

// DetailAddonFunc renders an extra templ component for a document or document template detail page.
type DetailAddonFunc func(ctx context.Context, app *core.App, id int64) (templ.Component, error)

// TemplateDefaultsPatchFunc transforms the default Lua script when loading defaults for a template.
type TemplateDefaultsPatchFunc func(ctx context.Context, app *core.App, templateID *int64, luaScript string) (string, error)

type detailAddonEntry struct {
	key   string
	order int
	fn    DetailAddonFunc
}

type templateDefaultsPatchEntry struct {
	key string
	fn  TemplateDefaultsPatchFunc
}

func seedDetailExtensions(app *core.App) {
	if app == nil {
		return
	}
	if existing, ok := app.GetItem[*map[string]any](busNamespace, busDetailAddonsKey); !ok || existing == nil {
		app.SetItem(&map[string]any{}, busNamespace, busDetailAddonsKey)
	}
	if existing, ok := app.GetItem[*map[string]any](busNamespace, busTemplateDetailAddonsKey); !ok || existing == nil {
		app.SetItem(&map[string]any{}, busNamespace, busTemplateDetailAddonsKey)
	}
	if existing, ok := app.GetItem[*map[string]any](busNamespace, busTemplateDefaultsPatchesKey); !ok || existing == nil {
		app.SetItem(&map[string]any{}, busNamespace, busTemplateDefaultsPatchesKey)
	}
}

// RegisterDetailAddon registers an extra component to render on document detail pages.
// Addons are rendered in ascending order, breaking ties by lexical key order.
func RegisterDetailAddon(app *core.App, key string, order int, fn DetailAddonFunc) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if key == "" || fn == nil {
		return errors.New("detail addon key and fn are required")
	}
	seedDetailExtensions(app)
	app.SetItem(detailAddonEntry{key: key, order: order, fn: fn}, busNamespace, busDetailAddonsKey, key)
	return nil
}

// RegisterTemplateDetailAddon registers an extra component to render on document template detail pages.
// Addons are rendered in ascending order, breaking ties by lexical key order.
func RegisterTemplateDetailAddon(app *core.App, key string, order int, fn DetailAddonFunc) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if key == "" || fn == nil {
		return errors.New("template detail addon key and fn are required")
	}
	seedDetailExtensions(app)
	app.SetItem(detailAddonEntry{key: key, order: order, fn: fn}, busNamespace, busTemplateDetailAddonsKey, key)
	return nil
}

// RegisterTemplateDefaultsPatch registers a patcher for template default Lua scripts.
// Patchers run in lexical key order.
func RegisterTemplateDefaultsPatch(app *core.App, key string, fn TemplateDefaultsPatchFunc) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if key == "" || fn == nil {
		return errors.New("template defaults patch key and fn are required")
	}
	seedDetailExtensions(app)
	app.SetItem(templateDefaultsPatchEntry{key: key, fn: fn}, busNamespace, busTemplateDefaultsPatchesKey, key)
	return nil
}

func renderDetailAddons(ctx context.Context, app *core.App, busKey string, id int64) (templ.Component, error) {
	if app == nil {
		return nil, nil
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, busKey)
	if !ok || m == nil || len(*m) == 0 {
		return nil, nil
	}
	entries := make([]detailAddonEntry, 0, len(*m))
	for _, v := range *m {
		if e, ok := v.(detailAddonEntry); ok && e.fn != nil {
			entries = append(entries, e)
		}
	}
	slices.SortFunc(entries, func(a, b detailAddonEntry) int {
		return cmp.Or(cmp.Compare(a.order, b.order), cmp.Compare(a.key, b.key))
	})
	var parts []templ.Component
	for _, e := range entries {
		comp, err := e.fn(ctx, app, id)
		if err != nil {
			return nil, err
		}
		if comp != nil {
			parts = append(parts, comp)
		}
	}
	if len(parts) == 0 {
		return nil, nil
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	return templ.Join(parts...), nil
}

func applyTemplateDefaultsPatches(ctx context.Context, app *core.App, templateID *int64, luaScript string) (string, error) {
	if app == nil {
		return luaScript, nil
	}
	m, ok := app.GetItem[*map[string]any](busNamespace, busTemplateDefaultsPatchesKey)
	if !ok || m == nil || len(*m) == 0 {
		return luaScript, nil
	}
	entries := make([]templateDefaultsPatchEntry, 0, len(*m))
	for _, v := range *m {
		if e, ok := v.(templateDefaultsPatchEntry); ok && e.fn != nil {
			entries = append(entries, e)
		}
	}
	slices.SortFunc(entries, func(a, b templateDefaultsPatchEntry) int {
		return cmp.Compare(a.key, b.key)
	})
	out := luaScript
	for _, e := range entries {
		next, err := e.fn(ctx, app, templateID, out)
		if err != nil {
			return "", err
		}
		out = next
	}
	return out, nil
}
