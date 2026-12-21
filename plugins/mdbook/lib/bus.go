// Package lib implements the lariv.mdbook plugin: singleton preferences for a
// virtual-filesystem mdBook source/output pair, pure-Go builds via lariv_mdbook,
// VNode-preserving sync via filesystem_sync, raw-file route publishing via website,
// the mdbook-build CLI command, and non-blocking serve-startup publishing.
//
// Consumed bus keys:
//
//	db.pg                                    *pgxpool.Pool
//	migrations                               *migration.Registry
//	routes                                   route registry (via httplib)
//	html_frags                               fragment registry (via httplib)
//	dashboard.apps                           launchpad tile map
//	users.guards.auth                        func(*core.App, http.Handler) http.Handler
//	users.current_user                       func(context.Context) (int64, string, bool, bool)
//	users.allowlists                         via SetAllowlist / Allowed
//	filesystem.services.ensure_directory     fsLib.EnsureDirectoryFunc
//	filesystem.services.get_node             fsLib.GetNodeFunc
//	filesystem.services.get_by_path          fsLib.GetNodeByPathFunc
//	filesystem.services.open_node            fsLib.OpenNodeFunc
//	filesystem_sync.services.sync_directory  fssync.SyncDirectoryFunc
//	website.services.create_route            websiteLib.CreateRouteFunc
//	website.services.update_route            websiteLib.UpdateRouteFunc
//	website.services.delete_route            websiteLib.DeleteRouteFunc
//	filesystem.select (route)                optional directory picker href
//
// Published bus keys:
//
//	migrations["mdbook"]                     schema migration v1 (create_mdbook_preferences)
//	dashboard.apps["lariv.mdbook"]           mdBook launchpad tile (superuser-only)
//	http_server.serve_startup                build-on-serve hook
//	routes                                   /dashboard/mdbook/preferences, /dashboard/mdbook/build
//	html_frags                               "lariv.mdbook.document", ".nav", ".body"
package lib

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	fssync "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	websiteLib "github.com/lariv-in/lariv/plugins/website/lib"
)

// AllowAdmin gates mdBook preferences and manual builds. Empty means superuser-only.
const AllowAdmin = "mdbook.admin"

type (
	currentUserFunc = func(context.Context) (int64, string, bool, bool)
	guardMiddleware = func(*core.App, http.Handler) http.Handler
)

func dbPool(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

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

func authGuard(app *core.App) guardMiddleware {
	mw, ok := app.GetItem[guardMiddleware]("users", "guards", "auth")
	if !ok || mw == nil {
		return func(_ *core.App, next http.Handler) http.Handler { return next }
	}
	return mw
}

func fsEnsureDirFromBus(app *core.App) (fsLib.EnsureDirectoryFunc, error) {
	fn, ok := app.GetItem[fsLib.EnsureDirectoryFunc]("filesystem", "services", "ensure_directory")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.ensure_directory not found")
	}
	return fn, nil
}

func fsGetNodeFromBus(app *core.App) (fsLib.GetNodeFunc, error) {
	fn, ok := app.GetItem[fsLib.GetNodeFunc]("filesystem", "services", "get_node")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.get_node not found")
	}
	return fn, nil
}

func fsGetByPathFromBus(app *core.App) (fsLib.GetNodeByPathFunc, error) {
	fn, ok := app.GetItem[fsLib.GetNodeByPathFunc]("filesystem", "services", "get_by_path")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.get_by_path not found")
	}
	return fn, nil
}

func fsOpenNodeFromBus(app *core.App) (fsLib.OpenNodeFunc, error) {
	fn, ok := app.GetItem[fsLib.OpenNodeFunc]("filesystem", "services", "open_node")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.open_node not found")
	}
	return fn, nil
}

func syncDirFromBus(app *core.App) (fssync.SyncDirectoryFunc, error) {
	fn, ok := app.GetItem[fssync.SyncDirectoryFunc]("filesystem_sync", "services", "sync_directory")
	if !ok || fn == nil {
		return nil, errors.New("filesystem_sync.services.sync_directory not found")
	}
	return fn, nil
}

func websiteCreateRouteFromBus(app *core.App) (websiteLib.CreateRouteFunc, error) {
	fn, ok := app.GetItem[websiteLib.CreateRouteFunc]("website", "services", "create_route")
	if !ok || fn == nil {
		return nil, errors.New("website.services.create_route not found")
	}
	return fn, nil
}

func websiteUpdateRouteFromBus(app *core.App) (websiteLib.UpdateRouteFunc, error) {
	fn, ok := app.GetItem[websiteLib.UpdateRouteFunc]("website", "services", "update_route")
	if !ok || fn == nil {
		return nil, errors.New("website.services.update_route not found")
	}
	return fn, nil
}

func websiteDeleteRouteFromBus(app *core.App) (websiteLib.DeleteRouteFunc, error) {
	fn, ok := app.GetItem[websiteLib.DeleteRouteFunc]("website", "services", "delete_route")
	if !ok || fn == nil {
		return nil, errors.New("website.services.delete_route not found")
	}
	return fn, nil
}
