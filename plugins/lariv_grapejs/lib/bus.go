// Package lib is the lariv.grapejs plugin. It provides the <lariv-grapejs> visual page
// builder element, its vendored GrapesJS CSS/JS assets, the bus registries for blocks,
// components, traits, and themes, and HTML publishing helpers.
//
// Bus keys published by this plugin:
//
//	grapejs.blocks      *map[string]any of Block, keyed by block ID. Seeded in Provide with
//	                    37 built-in layout/basic/media/interactive/counter blocks.
//	grapejs.components  *map[string]any of Component, keyed by component type ID. Seeded in
//	                    Provide with 42 built-in component types.
//	grapejs.traits      *map[string]any of Trait, keyed by trait type ID. Seeded in Provide
//	                    with 2 custom trait types (p_website.src-url, p_website.nav-links).
//	grapejs.themes      *map[string]any of Theme, keyed by theme ID. Seeded in Provide with
//	                    9 themes.
//	routes              "GET /grapejs/{file...}" (reverse-lookup key at
//	                    route_keys.lariv_grapejs.asset).
//	web_components      "lariv-grapejs" registered during Register after the asset route exists.
//
// ProvideGrapeJSPhase.End deletes the "grapejs" bus namespace.
package lib

import (
	"cmp"
	"encoding/json"
	"slices"

	"github.com/lariv-in/lariv/core"
)

const (
	// BusNamespace is the top-level bus key owned by lariv.grapejs during Provide.
	BusNamespace = "grapejs"
	// BlocksKey is the sub-key under BusNamespace holding registered Block definitions.
	BlocksKey = "blocks"
	// ComponentsKey is the sub-key under BusNamespace holding registered Component definitions.
	ComponentsKey = "components"
	// TraitsKey is the sub-key under BusNamespace holding registered Trait definitions.
	TraitsKey = "traits"
	// ThemesKey is the sub-key under BusNamespace holding registered Theme definitions.
	ThemesKey = "themes"
)

// Block corresponds to GrapesJS BlockManager.add props.
type Block struct {
	Label      string `json:"label"`
	Content    any    `json:"content"`
	Media      string `json:"media,omitempty"`
	Category   any    `json:"category,omitempty"`
	Attributes any    `json:"attributes,omitempty"`
	Activate   bool   `json:"activate,omitempty"`
	Select     bool   `json:"select,omitempty"`
	Disable    bool   `json:"disable,omitempty"`
	OnClick    any    `json:"onClick,omitempty"`
	// Order controls deterministic sorting; 0 preserves an existing entry's order on overwrite
	// or appends new entries at len(*coll)+1. Ties break by ID.
	Order      int    `json:"-"`
}

// HTMLBlock returns a convenience Block with HTML string content in a named category.
func HTMLBlock(label, category, html string) Block {
	return Block{
		Label:    label,
		Category: category,
		Content:  html,
	}
}

// Component corresponds to GrapesJS DomComponents.addType props.
type Component struct {
	Extend      string `json:"extend,omitempty"`
	IsComponent any    `json:"isComponent,omitempty"`
	Model       any    `json:"model,omitempty"`
	View        any    `json:"view,omitempty"`
	Order       int    `json:"-"`
}

// Trait corresponds to GrapesJS Traits.addType props.
type Trait struct {
	NoLabel       bool     `json:"noLabel,omitempty"`
	EventCapture  []string `json:"eventCapture,omitempty"`
	TemplateInput any      `json:"templateInput,omitempty"`
	CreateInput   any      `json:"createInput,omitempty"`
	CreateLabel   any      `json:"createLabel,omitempty"`
	OnEvent       any      `json:"onEvent,omitempty"`
	OnUpdate      any      `json:"onUpdate,omitempty"`
	Order         int      `json:"-"`
}

// Theme defines a named CSS/JS theme for the builder canvas and published pages.
type Theme struct {
	Label       string   `json:"label"`
	CSS         string   `json:"css,omitempty"`
	JS          string   `json:"js,omitempty"`
	CSSType     string   `json:"css_type,omitempty"`
	Stylesheets []string `json:"stylesheets,omitempty"`
	Scripts     []string `json:"scripts,omitempty"`
	Order       int      `json:"-"`
}

// SeedBus initializes the empty GrapesJS registries on app.
func SeedBus(app *core.App) {
	app.SetItem(&map[string]any{}, BusNamespace, BlocksKey)
	app.SetItem(&map[string]any{}, BusNamespace, ComponentsKey)
	app.SetItem(&map[string]any{}, BusNamespace, TraitsKey)
	app.SetItem(&map[string]any{}, BusNamespace, ThemesKey)
}

// RegisterBlock adds or replaces a block on the bus.
func RegisterBlock(app *core.App, id string, b Block) {
	if coll, ok := app.GetItem[*map[string]any](BusNamespace, BlocksKey); ok && coll != nil && b.Order == 0 {
		if existing, exists := (*coll)[id].(Block); exists {
			b.Order = existing.Order
		} else {
			b.Order = len(*coll) + 1
		}
	}
	app.SetItem(b, BusNamespace, BlocksKey, id)
}

// RegisterComponent adds or replaces a component type on the bus.
func RegisterComponent(app *core.App, id string, c Component) {
	if coll, ok := app.GetItem[*map[string]any](BusNamespace, ComponentsKey); ok && coll != nil && c.Order == 0 {
		if existing, exists := (*coll)[id].(Component); exists {
			c.Order = existing.Order
		} else {
			c.Order = len(*coll) + 1
		}
	}
	app.SetItem(c, BusNamespace, ComponentsKey, id)
}

// RegisterTrait adds or replaces a custom trait type on the bus.
func RegisterTrait(app *core.App, id string, t Trait) {
	if coll, ok := app.GetItem[*map[string]any](BusNamespace, TraitsKey); ok && coll != nil && t.Order == 0 {
		if existing, exists := (*coll)[id].(Trait); exists {
			t.Order = existing.Order
		} else {
			t.Order = len(*coll) + 1
		}
	}
	app.SetItem(t, BusNamespace, TraitsKey, id)
}

// RegisterTheme adds or replaces a named theme on the bus.
func RegisterTheme(app *core.App, id string, t Theme) {
	if coll, ok := app.GetItem[*map[string]any](BusNamespace, ThemesKey); ok && coll != nil && t.Order == 0 {
		if existing, exists := (*coll)[id].(Theme); exists {
			t.Order = existing.Order
		} else {
			t.Order = len(*coll) + 1
		}
	}
	app.SetItem(t, BusNamespace, ThemesKey, id)
}

// Entry pairs a registry ID with its value.
type Entry[T any] struct {
	ID    string
	Value T
}

// collectEntries gathers all entries of type T from app and sorts them by (Order, ID).
func collectEntries[T any](app *core.App, key string, orderOf func(T) int) []Entry[T] {
	coll, ok := app.GetItem[*map[string]any](BusNamespace, key)
	if !ok || coll == nil {
		return nil
	}
	out := make([]Entry[T], 0, len(*coll))
	for id, raw := range *coll {
		if item, ok := raw.(T); ok {
			out = append(out, Entry[T]{ID: id, Value: item})
		}
	}
	slices.SortFunc(out, func(a, b Entry[T]) int {
		return cmp.Or(cmp.Compare(orderOf(a.Value), orderOf(b.Value)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// Blocks returns all registered blocks sorted deterministically by (Order, ID).
func Blocks(app *core.App) []Entry[Block] {
	return collectEntries(app, BlocksKey, func(b Block) int { return b.Order })
}

// Components returns all registered component types sorted deterministically by (Order, ID).
func Components(app *core.App) []Entry[Component] {
	return collectEntries(app, ComponentsKey, func(c Component) int { return c.Order })
}

// Traits returns all registered custom trait types sorted deterministically by (Order, ID).
func Traits(app *core.App) []Entry[Trait] {
	return collectEntries(app, TraitsKey, func(t Trait) int { return t.Order })
}

// Themes returns all registered themes sorted deterministically by (Order, ID).
func Themes(app *core.App) []Entry[Theme] {
	return collectEntries(app, ThemesKey, func(t Theme) int { return t.Order })
}

// ThemeByID looks up a registered theme by ID.
func ThemeByID(app *core.App, id string) (Theme, bool) {
	coll, ok := app.GetItem[*map[string]any](BusNamespace, ThemesKey)
	if !ok || coll == nil {
		return Theme{}, false
	}
	t, ok := (*coll)[id].(Theme)
	return t, ok
}

// encodeWithID round-trips each entry through JSON so its struct tags match GrapesJS props
// and injects the registry key as "id".
func encodeWithID[T any](entries []Entry[T]) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		raw, err := json.Marshal(entry.Value)
		if err != nil {
			continue
		}
		m := map[string]any{}
		if err := json.Unmarshal(raw, &m); err != nil {
			continue
		}
		m["id"] = entry.ID
		out = append(out, m)
	}
	return out
}

// BlocksJSON returns the serialized block catalog slice `[{id, ...}, ...]`.
func BlocksJSON(app *core.App) []map[string]any {
	return encodeWithID(Blocks(app))
}

// ComponentsJSON returns the serialized component catalog slice `[{id, ...}, ...]`.
func ComponentsJSON(app *core.App) []map[string]any {
	return encodeWithID(Components(app))
}

// TraitsJSON returns the serialized trait catalog slice `[{id, ...}, ...]`.
func TraitsJSON(app *core.App) []map[string]any {
	return encodeWithID(Traits(app))
}

// ThemesJSON returns the serialized theme catalog slice `[{id, ...}, ...]`.
func ThemesJSON(app *core.App) []map[string]any {
	return encodeWithID(Themes(app))
}
