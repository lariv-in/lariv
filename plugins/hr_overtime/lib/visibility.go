package lib

import (
	"context"
	"sort"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	// Card visibility keys for the merged overtime page summary strip.
	CardApprovedOT      = "approved_ot"
	CardPendingOT       = "pending_ot"
	CardUndertime       = "undertime"
	CardRejectedCount   = "rejected_count"
	CardUnpaidLeaveDays = "unpaid_leave_days"

	// Table visibility keys for the merged overtime pages.
	TablePending  = "pending"
	TableApproved = "approved"
	TableRejected = "rejected"
	TablePayouts  = "payouts"
	TableLeaves   = "leaves"

	// Page scopes passed to visibility hooks.
	ScopeGlobal   = "global"
	ScopeEmployee = "employee"

	// Bus keys under the "hr_overtime" namespace.
	CardVisibilityHooksKey  = "card_visibility_hooks"
	TableVisibilityHooksKey = "table_visibility_hooks"
)

// SectionContext describes the card or table being evaluated for visibility.
type SectionContext struct {
	Actor        userslib.Actor
	Scope        string // ScopeGlobal or ScopeEmployee
	TargetUserID int64  // 0 for global page; employee's user_id for employee page
	EmployeeID   int64  // 0 for global page; employee's hr_employees.id for employee page
	Key          string // Card* or Table* constant
	Default      bool   // default visibility before hooks run
}

// VisibilityHook decides whether a single card or table is shown for a user.
// Returning handled=false abstains and preserves the default (or prior hook result).
type VisibilityHook struct {
	Key     string
	Order   uint16
	Visible func(app *core.App, ctx context.Context, sc SectionContext) (show bool, handled bool)
}

// SeedVisibilityHooks ensures the card and table visibility hook registries
// exist on app. It is idempotent so callers may register hooks before or after Install.
func SeedVisibilityHooks(app *core.App) {
	if app == nil {
		return
	}
	if m, ok := app.GetItem[*map[string]any](routeOwner, CardVisibilityHooksKey); !ok || m == nil {
		app.SetItem(&map[string]any{}, routeOwner, CardVisibilityHooksKey)
	}
	if m, ok := app.GetItem[*map[string]any](routeOwner, TableVisibilityHooksKey); !ok || m == nil {
		app.SetItem(&map[string]any{}, routeOwner, TableVisibilityHooksKey)
	}
}

func visibilityHookMap(app *core.App, busKey string) *map[string]any {
	if app == nil {
		return nil
	}
	m, ok := app.GetItem[*map[string]any](routeOwner, busKey)
	if !ok || m == nil {
		return nil
	}
	return m
}

func registerVisibilityHook(app *core.App, busKey string, hook VisibilityHook) {
	if app == nil || hook.Key == "" {
		return
	}
	SeedVisibilityHooks(app)
	if m := visibilityHookMap(app, busKey); m != nil {
		(*m)[hook.Key] = hook
	}
}

func sortedVisibilityHooks(app *core.App, busKey string) []VisibilityHook {
	m := visibilityHookMap(app, busKey)
	if m == nil {
		return nil
	}
	items := make([]VisibilityHook, 0, len(*m))
	for _, v := range *m {
		if h, ok := v.(VisibilityHook); ok {
			items = append(items, h)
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

// RegisterCardVisibilityHook registers a hook that can show or hide individual
// summary cards on the overtime pages for the current actor.
func RegisterCardVisibilityHook(app *core.App, hook VisibilityHook) {
	registerVisibilityHook(app, CardVisibilityHooksKey, hook)
}

// RegisterTableVisibilityHook registers a hook that can show or hide individual
// tables on the overtime pages for the current actor.
func RegisterTableVisibilityHook(app *core.App, hook VisibilityHook) {
	registerVisibilityHook(app, TableVisibilityHooksKey, hook)
}

// CardVisibilityHooks returns registered card visibility hooks sorted by (Order, Key).
func CardVisibilityHooks(app *core.App) []VisibilityHook {
	return sortedVisibilityHooks(app, CardVisibilityHooksKey)
}

// TableVisibilityHooks returns registered table visibility hooks sorted by (Order, Key).
func TableVisibilityHooks(app *core.App) []VisibilityHook {
	return sortedVisibilityHooks(app, TableVisibilityHooksKey)
}

func defaultCardVisible(_ *core.App, _ userslib.Actor, _ string) bool {
	return true
}

func defaultTableVisible(app *core.App, actor userslib.Actor, key string) bool {
	if key == TablePayouts {
		return actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role)
	}
	return true
}

func evalVisibility(app *core.App, ctx context.Context, hooks []VisibilityHook, sc SectionContext) bool {
	show := sc.Default
	for _, h := range hooks {
		if h.Visible == nil {
			continue
		}
		if next, handled := h.Visible(app, ctx, sc); handled {
			show = next
		}
	}
	return show
}

func newSectionContext(actor userslib.Actor, scope string, emp *hr.Employee, key string, def bool) SectionContext {
	sc := SectionContext{
		Actor:   actor,
		Scope:   scope,
		Key:     key,
		Default: def,
	}
	if emp != nil {
		sc.TargetUserID = emp.UserID
		sc.EmployeeID = emp.ID
	}
	return sc
}

func isCardVisible(app *core.App, ctx context.Context, actor userslib.Actor, scope string, emp *hr.Employee, key string) bool {
	def := defaultCardVisible(app, actor, key)
	return evalVisibility(app, ctx, CardVisibilityHooks(app), newSectionContext(actor, scope, emp, key, def))
}

func isTableVisible(app *core.App, ctx context.Context, actor userslib.Actor, scope string, emp *hr.Employee, key string) bool {
	def := defaultTableVisible(app, actor, key)
	return evalVisibility(app, ctx, TableVisibilityHooks(app), newSectionContext(actor, scope, emp, key, def))
}
