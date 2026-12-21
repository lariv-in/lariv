// Package lib implements the lariv.filesystem_sync_git plugin, binding a filesystem
// directory to a git branch, tag, or commit + subpath using pure-Go go-git/v6
// and merging fetched trees via filesystem_sync.services.sync_directory.
//
// Consumed bus keys:
//
//	db.pg                                    *pgxpool.Pool
//	migrations                               *migration.Registry
//	routes                                   route registry (via httplib)
//	html_frags                               fragment registry (via httplib)
//	users.guards.auth                        func(*core.App, http.Handler) http.Handler
//	users.current_user                       func(context.Context) (int64, string, bool, bool)
//	users.allowlists                         via SetAllowlist / Allowed
//	filesystem.services.get_node             fsLib.GetNodeFunc
//	filesystem.services.authorize_create_in  fsLib.AuthorizeCreateInFunc
//	filesystem_sync.services.sync_directory  fssync.SyncDirectoryFunc
//	filesystem.select (route)                optional directory picker href
//	filesystem.node (route)                  optional directory detail link
//
// Published bus keys:
//
//	models.filesystem_sync_git.sync          *pgdb.Model for filesystem_sync_git.filesystem_git_syncs
//	migrations["filesystem_sync_git"]        schema migration v1
//	filesystem.sidebar_items["lariv.filesystem_sync_git"]
//	filesystem.detail_actions["lariv.filesystem_sync_git"]
//	routes                                   /dashboard/filesystem/git-sync* and /dashboard/filesystem/{directory_id}/git-sync*
//	html_frags                               "lariv.filesystem_sync_git.document", ".nav", ".body"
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
)

const (
	busNamespace = "filesystem_sync_git"
	// AllowAdmin gates git-sync configuration routes (CRUD). Empty means superuser-only.
	AllowAdmin = "filesystem_sync_git.admin"
)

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

func fsGetNodeFromBus(app *core.App) (fsLib.GetNodeFunc, error) {
	fn, ok := app.GetItem[fsLib.GetNodeFunc]("filesystem", "services", "get_node")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.get_node not found")
	}
	return fn, nil
}

func authorizeCreateInFromBus(app *core.App) (fsLib.AuthorizeCreateInFunc, error) {
	fn, ok := app.GetItem[fsLib.AuthorizeCreateInFunc]("filesystem", "services", "authorize_create_in")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.authorize_create_in not found")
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
