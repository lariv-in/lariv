package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The tasks plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	db.pg                    *pgxpool.Pool, set by lariv.pgdb.
//	routes                   route registry, set by lariv.http_server.
//	html_frags               fragment registry, set by lariv.http_server.
//	migrations               *migration.Registry, set by lariv.migration.
//	config.tasks             *TasksConfig, decoded from [tasks] by lariv.config.
//	dashboard.apps           launchpad tile collection.
//	head_nodes               full-page head contributors, set by lariv.web_components.
//	users.guards.auth        RequireAuth.
//	users.current_user       effective user id, role, and superuser flag.
//	users.allowlists         via users.SetAllowlist and users.Allowed. Allowlists are not a bus service.
//	pwa.services.register_sw func(path, source string, order int) error.
//
// Published:
//
//	config.tasks                         *TasksConfig defaults for [tasks].
//	models.lariv.task_status             *pgdb.Model for tasks.task_statuses.
//	models.lariv.task                    *pgdb.Model for tasks.tasks.
//	models.lariv.task_log                *pgdb.Model for tasks.task_logs.
//	models.lariv.periodic_task           *pgdb.Model for tasks.periodic_tasks.
//	routes                               task, status, periodic, log, and push routes in routes.go.
//	html_frags                           lariv.tasks.document, lariv.tasks.nav, lariv.tasks.body,
//	                                     lariv.tasks.push_head.
//	head_nodes["tasks.push"]             subscribe script. It subscribes once Notification
//	                                     permission is granted, including on the
//	                                     lariv:notifications-permission event from lariv.notifications.
//	dashboard.apps["p_tasks"]            launchpad tile.
//	migrations["tasks"]                  schema migration.
//	pwa.sw_modules["/sw/tasks.js"]       push handler, written through pwa.services.register_sw.
const busNamespace = "tasks"

const (
	// AllowView is the tasks read allowlist. Baseline is admin. Unassigned is excluded.
	AllowView = "tasks.view"
	// AllowMutate is the tasks write allowlist. Baseline is superuser only.
	AllowMutate = "tasks.mutate"

	allowView   = AllowView
	allowMutate = AllowMutate
)

// currentUserFunc is the unnamed type users publishes as users.current_user.
type currentUserFunc = func(context.Context) (int64, string, bool, bool)

func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok || id == 0 {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

func actorAllowed(app *core.App, name string, actor usersLib.Actor) bool {
	return usersLib.Allowed(app, name, actor.Role)
}

func fsGetNode(ctx context.Context, app *core.App, id int64) (fsLib.NodeInfo, error) {
	fn, ok := app.GetItem[fsLib.GetNodeFunc]("filesystem", "services", "get_node")
	if !ok || fn == nil {
		return fsLib.NodeInfo{}, errors.New("filesystem.services.get_node not found")
	}
	info, found, err := fn(ctx, id)
	if err != nil {
		return fsLib.NodeInfo{}, err
	}
	if !found {
		return fsLib.NodeInfo{}, errors.New("filesystem node not found")
	}
	return info, nil
}
