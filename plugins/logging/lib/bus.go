// Package lib implements the lariv.logging plugin, which records PostgreSQL
// row-level audit trails via triggers and serves a role-gated audit log UI.
//
// The logging plugin reads and publishes these keys on core.App. Other plugins never
// import its functions unless reusing types/bus contracts below.
//
// Consumed:
//
//	db.pg                             *pgxpool.Pool, set by lariv.pgdb.
//	pgdb.prepare_conn                 map[string]any of PrepareConnHook, seeded by lariv.pgdb.
//	routes                            map of route key to getter, set by lariv.http_server.
//	html_frags                        fragment registry, set by lariv.http_server.
//	migrations                        *migration.Registry, set by lariv.migration. Migrations
//	                                  are added with Registry.Add("logging", ...).
//	migration.after                   map[string]any of AfterHook, seeded by lariv.migration.
//	dashboard.apps                    the launchpad tile collection.
//	models.lariv.user                 *pgdb.Model for users.users, used for the user relation.
//	users.guards.auth                 RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                effective user ID, role, and superuser flag.
//	users.RoleAdmin, users.Location   imported from users/lib (display timezone & default role).
//
// Published:
//
//	routes                            "GET /dashboard/logs", "QUERY /dashboard/logs",
//	                                  "GET /dashboard/logs/{id}", plus auto-mounted /partials/...
//	                                  (GET/QUERY) and /nav/... (GET) variants owned by "logging"
//	                                  ("list", "list_query", "detail", and *_partial / *_nav).
//	html_frags                        "lariv.logging.document", "lariv.logging.nav", and
//	                                  "lariv.logging.body".
//	dashboard.apps["lariv.logging"]   the Logs launchpad tile.
//	migrations["logging"]             schema migrations create_logs (v1) and compact_logs (v2).
//	migration.after["logging"]        post-migration trigger attachment hook (AfterMigrate).
//	pgdb.prepare_conn["logging"]      PrepareConn hook stamping app.user_id on connections.
//	models.logging.log                *pgdb.Model for logging.logs.
//	models.logging.log_table          *pgdb.Model for logging.log_tables.
//	logging.allowed_roles             []string of role names permitted to view /dashboard/logs
//	                                  (superusers always have access).
package lib

import (
	"context"
	"slices"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	busNamespace    = "logging"
	busAllowedRoles = "allowed_roles"
)

// currentUserFunc is the unnamed type users publishes as users.current_user.
type currentUserFunc = func(context.Context) (int64, string, bool, bool)

// actorFromBus resolves the effective principal for ctx. ok is false without a session.
func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

// SetAllowedRoles replaces the role names allowed to view the global audit log.
// Superusers always have access.
func SetAllowedRoles(app *core.App, roles []string) {
	app.SetItem(slices.Clone(roles), busNamespace, busAllowedRoles)
}

func allowedRoles(app *core.App) []string {
	roles, ok := app.GetItem[[]string](busNamespace, busAllowedRoles)
	if !ok {
		return []string{usersLib.RoleAdmin}
	}
	return roles
}

func canViewLogs(app *core.App, actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	return slices.Contains(allowedRoles(app), actor.Role)
}
