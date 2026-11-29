package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	syncLib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The filesystem_sync_archive plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	routes                                 map of route name to getter, set by lariv.http_server.
//	html_frags                             fragment registry, set by lariv.http_server.
//	web_components                         component registry, set by lariv.web_components.
//	users.guards.auth                      RequireAuth middleware.
//	users.current_user                     effective user ID, role, and superuser flag.
//	filesystem.sidebar_items               addon sidebar collection seeded by lariv.filesystem.
//	filesystem.services.get_node           fsLib.GetNodeFunc
//	filesystem.services.authorize_create_in fsLib.AuthorizeCreateInFunc
//	filesystem.services.folder_sidebar     fsLib.FolderSidebarFunc
//	filesystem.services.folder_crumbs      fsLib.FolderCrumbsFunc
//	filesystem_sync.services.sync_directory syncLib.SyncDirectoryFunc
//
// Published:
//
//	routes                                 archive sync form, submit, and progress SSE routes.
//	html_frags                             "lariv.filesystem_sync_archive.document",
//	                                       "lariv.filesystem_sync_archive.body".
//	web_components["lariv-zip-progress"]   progress bar web component.
//	filesystem.sidebar_items["lariv.filesystem_sync_archive"] sidebar modal trigger.
//	filesystem_sync_archive.progress       *progressHub for SSE progress events.
const (
	busNamespace = "filesystem_sync_archive"
	busProgress  = "progress"
)

type currentUserFunc = func(context.Context) (int64, string, bool, bool)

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

func syncDirectoryFromBus(app *core.App) (syncLib.SyncDirectoryFunc, error) {
	fn, ok := app.GetItem[syncLib.SyncDirectoryFunc]("filesystem_sync", "services", "sync_directory")
	if !ok || fn == nil {
		return nil, errors.New("filesystem_sync.services.sync_directory not found")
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

func folderSidebarFromBus(app *core.App) fsLib.FolderSidebarFunc {
	fn, _ := app.GetItem[fsLib.FolderSidebarFunc]("filesystem", "services", "folder_sidebar")
	return fn
}

func folderCrumbsFromBus(app *core.App) (fsLib.FolderCrumbsFunc, error) {
	fn, ok := app.GetItem[fsLib.FolderCrumbsFunc]("filesystem", "services", "folder_crumbs")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.folder_crumbs not found")
	}
	return fn, nil
}
