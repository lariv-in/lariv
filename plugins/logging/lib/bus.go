package lib

import (
	"context"
	"slices"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The logging plugin reads and publishes these keys on core.App. Other plugins never
// import its functions unless reusing types/bus contracts below.
//
// Consumed:
//
//	db.pg                             *pgxpool.Pool, set by lariv.pgdb.
//	pgdb.prepare_conn                 map[string]any of PrepareConnHook, seeded by lariv.pgdb.
//	routes                            map of route name to getter, set by lariv.http_server.
//	html_frags                        fragment registry, set by lariv.http_server.
//	migrations                        *migration.Registry, set by lariv.migration. Migrations
//	                                  are added with Registry.Add("logging", ...).
//	migration.after                   map[string]any of AfterHook, seeded by lariv.migration.
//	dashboard.apps                    the launchpad tile collection.
//	models.lariv.user                 *pgdb.Model for users.users, used for the user relation.
//	users.guards.auth                 RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                effective user ID, role, and superuser flag.
//	users.RoleAdmin, users.CtxTZ      constants imported from users/lib.
//
// Published:
//
//	routes                            "GET /dashboard/logs", "QUERY /dashboard/logs", and
//	                                  "GET /dashboard/logs/{id}", keyed by route name
//	                                  ("logging.list", "logging.list_query", "logging.detail").
//	html_frags                        "lariv.logging.document" and "lariv.logging.body".
//	dashboard.apps["lariv.logging"]   the Logs launchpad tile.
//	migrations["logging"]             the schema migration (via migration.Registry).
//	migration.after["logging"]        post-migration trigger attachment hook.
//	pgdb.prepare_conn["logging"]      PrepareConn hook stamping app.user_id on connections.
//	models.logging.log                *pgdb.Model for logging.logs.
//	logging.allowed_roles             []string of role names permitted to view /dashboard/logs
//	                                  (superusers always have access).
const (
	busNamespace    = "logging"
	busAllowedRoles = "allowed_roles"
)

// Actor is the effective user making a request.
type Actor struct {
	UserID    int64
	Role      string
	Superuser bool
}

// currentUserFunc is the unnamed type users publishes as users.current_user.
type currentUserFunc = func(context.Context) (int64, string, bool, bool)

// actorFromBus resolves the effective principal for ctx. ok is false without a session.
func actorFromBus(app *core.App, ctx context.Context) (Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return Actor{}, false
	}
	return Actor{UserID: id, Role: role, Superuser: superuser}, true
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

func canViewLogs(app *core.App, actor Actor) bool {
	if actor.Superuser {
		return true
	}
	return slices.Contains(allowedRoles(app), actor.Role)
}
