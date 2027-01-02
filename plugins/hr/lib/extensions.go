package lib

import (
	"context"
	"sort"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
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
	// VisibleFor hides the link when it returns false.
	VisibleFor func(app *core.App, ctx context.Context) bool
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

// EmployeeDetailAction contributes an action button to an employee detail header.
type EmployeeDetailAction struct {
	Key    string
	Order  uint16
	Render func(app *core.App, ctx context.Context, employeeID int64) templ.Component
}

// EmployeeBulkAction contributes a <lariv-selection-action> to the employees table.
type EmployeeBulkAction struct {
	Key     string
	Order   uint16
	Label   string
	Icon    string
	Mode    string
	Variant string
	Href    func(app *core.App, ctx context.Context) string
	Allowed func(app *core.App, ctx context.Context) bool
}

// EmployeeCreatedHook runs inside the employee creation transaction after the
// hr.hr_employees row has been inserted and initialized.
type EmployeeCreatedHook struct {
	Key   string
	Order uint16
	Run   func(app *core.App, ctx context.Context, tx pgx.Tx, employeeID int64) error
}

// Extension bus key constants under the RouteOwner ("hr") namespace.
const (
	// SidebarItemsKey stores *map[string]any of SidebarItem entries keyed by Key.
	SidebarItemsKey = "sidebar_items"
	// EmployeeDetailLinksKey stores *map[string]any of EmployeeDetailLink entries keyed by Key.
	EmployeeDetailLinksKey = "employee_detail_links"
	// EmployeeDetailActionsKey stores *map[string]any of EmployeeDetailAction entries keyed by Key.
	EmployeeDetailActionsKey = "employee_detail_actions"
	// EmployeeBulkActionsKey stores *map[string]any of EmployeeBulkAction entries keyed by Key.
	EmployeeBulkActionsKey = "employee_bulk_actions"
	// EmployeeCreatedHooksKey stores *map[string]any of EmployeeCreatedHook entries keyed by Key.
	EmployeeCreatedHooksKey = "employee_created_hooks"
	// PreferencesAddonsKey stores *map[string]any of PreferencesAddon entries keyed by ID.
	PreferencesAddonsKey = "preferences_addons"
	// RouteOwner is the httplib route owner and bus namespace for the HR plugin.
	RouteOwner = "hr"
)

// SeedExtensions creates the seeded bus maps in Provide.
func SeedExtensions(app *core.App) {
	app.SetItem(&map[string]any{}, RouteOwner, SidebarItemsKey)
	app.SetItem(&map[string]any{}, RouteOwner, EmployeeDetailLinksKey)
	app.SetItem(&map[string]any{}, RouteOwner, EmployeeDetailActionsKey)
	app.SetItem(&map[string]any{}, RouteOwner, EmployeeBulkActionsKey)
	app.SetItem(&map[string]any{}, RouteOwner, EmployeeCreatedHooksKey)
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

// RegisterEmployeeDetailAction adds an employee-detail header action button.
func RegisterEmployeeDetailAction(app *core.App, action EmployeeDetailAction) {
	if m := mapOf(app, EmployeeDetailActionsKey); m != nil && action.Key != "" {
		(*m)[action.Key] = action
	}
}

// EmployeeDetailActions returns header actions sorted by (Order, Key).
func EmployeeDetailActions(app *core.App) []EmployeeDetailAction {
	m := mapOf(app, EmployeeDetailActionsKey)
	if m == nil {
		return nil
	}
	items := make([]EmployeeDetailAction, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(EmployeeDetailAction); ok {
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

// RegisterEmployeeBulkAction adds a bulk selection action to the employees table.
func RegisterEmployeeBulkAction(app *core.App, action EmployeeBulkAction) {
	if m := mapOf(app, EmployeeBulkActionsKey); m != nil && action.Key != "" {
		(*m)[action.Key] = action
	}
}

// EmployeeBulkActions returns bulk actions sorted by (Order, Key).
func EmployeeBulkActions(app *core.App) []EmployeeBulkAction {
	m := mapOf(app, EmployeeBulkActionsKey)
	if m == nil {
		return nil
	}
	items := make([]EmployeeBulkAction, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(EmployeeBulkAction); ok {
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

// RegisterEmployeeCreatedHook registers a hook run inside the employee creation transaction.
func RegisterEmployeeCreatedHook(app *core.App, hook EmployeeCreatedHook) {
	if app == nil {
		return
	}
	if m := mapOf(app, EmployeeCreatedHooksKey); m != nil && hook.Key != "" {
		(*m)[hook.Key] = hook
	}
}

// EmployeeCreatedHooks returns employee creation hooks sorted by (Order, Key).
func EmployeeCreatedHooks(app *core.App) []EmployeeCreatedHook {
	if app == nil {
		return nil
	}
	m := mapOf(app, EmployeeCreatedHooksKey)
	if m == nil {
		return nil
	}
	items := make([]EmployeeCreatedHook, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(EmployeeCreatedHook); ok {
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
