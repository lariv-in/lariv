package lib

import (
	"context"
	"sort"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

// SidebarItem is one navigation entry in the shared HR sidebar. Addon plugins
// write SidebarItem values into the "hr","sidebar_items" map keyed by Key.
type SidebarItem struct {
	Key     string
	Section string
	Label   string
	URL     string
	Order   uint16
	Icon    string
	// MatchPrefixes marks extra active-state path prefixes.
	MatchPrefixes []string
	// Visible hides the link at render time when it returns false.
	Visible func() bool
	// VisibleFor hides the link when it returns false. It sees the request, unlike Visible.
	VisibleFor func(app *core.App, ctx context.Context) bool
	// Roles restricts visibility to these roles; nil means not role-gated.
	Roles []string
	// Allow is a users allowlist checked at render time. Superuser always passes.
	// An empty Allow falls through to Roles.
	Allow string
	// URLResolver overrides URL at render time.
	URLResolver func(app *core.App, ctx context.Context) string
}

// EmployeeDetailLink is an extra sidebar entry on an employee detail page.
type EmployeeDetailLink struct {
	Key   string
	Title string
	URL   func(app *core.App, ctx context.Context, employeeID int64) (string, error)
	Order uint16
}

// PreferencesAddon contributes a preferences section.
type PreferencesAddon struct {
	ID    string
	Order uint16
	Title string
	// Render returns the section body; Save persists submitted fields.
	Render func(app *core.App, ctx context.Context) templ.Component
	Save   func(app *core.App, ctx context.Context, values map[string][]string) error
}

// extension key constants.
const (
	SidebarItemsKey        = "sidebar_items"
	EmployeeDetailLinksKey = "employee_detail_links"
	PreferencesAddonsKey   = "preferences_addons"
	RouteOwner             = "hr"
)

// SeedExtensions creates the seeded bus maps in Provide.
func SeedExtensions(app *core.App) {
	app.SetItem(&map[string]any{}, RouteOwner, SidebarItemsKey)
	app.SetItem(&map[string]any{}, RouteOwner, EmployeeDetailLinksKey)
	app.SetItem(&map[string]any{}, RouteOwner, PreferencesAddonsKey)
}

func mapOf(app *core.App, key string) *map[string]any {
	m, ok := app.GetItem[*map[string]any](RouteOwner, key)
	if !ok || m == nil {
		return nil
	}
	return m
}

// RegisterSidebarItem writes a sidebar link keyed by item.Key.
func RegisterSidebarItem(app *core.App, item SidebarItem) {
	if m := mapOf(app, SidebarItemsKey); m != nil && item.Key != "" {
		(*m)[item.Key] = item
	}
}

// SidebarItems returns sidebar links sorted by (Order, Key).
func SidebarItems(app *core.App) []SidebarItem {
	m := mapOf(app, SidebarItemsKey)
	if m == nil {
		return nil
	}
	items := make([]SidebarItem, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(SidebarItem); ok {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Order != items[j].Order {
			return items[i].Order < items[j].Order
		}
		return items[i].Key < items[j].Key
	})
	return items
}

// RegisterEmployeeDetailLink adds an employee-detail sidebar link.
func RegisterEmployeeDetailLink(app *core.App, link EmployeeDetailLink) {
	if m := mapOf(app, EmployeeDetailLinksKey); m != nil && link.Key != "" {
		(*m)[link.Key] = link
	}
}

// EmployeeDetailLinks returns links sorted by (Order, Key).
func EmployeeDetailLinks(app *core.App) []EmployeeDetailLink {
	m := mapOf(app, EmployeeDetailLinksKey)
	if m == nil {
		return nil
	}
	items := make([]EmployeeDetailLink, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(EmployeeDetailLink); ok {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Order != items[j].Order {
			return items[i].Order < items[j].Order
		}
		return items[i].Key < items[j].Key
	})
	return items
}

// RegisterPreferencesAddon adds a preferences section keyed by addon ID.
func RegisterPreferencesAddon(app *core.App, addon PreferencesAddon) {
	if m := mapOf(app, PreferencesAddonsKey); m != nil && addon.ID != "" {
		(*m)[addon.ID] = addon
	}
}

// PreferencesAddons returns preference sections sorted by (Order, ID).
func PreferencesAddons(app *core.App) []PreferencesAddon {
	m := mapOf(app, PreferencesAddonsKey)
	if m == nil {
		return nil
	}
	items := make([]PreferencesAddon, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(PreferencesAddon); ok {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Order != items[j].Order {
			return items[i].Order < items[j].Order
		}
		return items[i].ID < items[j].ID
	})
	return items
}
