// Package lib implements the lariv.filesystem_sync_archive plugin, which lets
// authorized users upload an archive (zip, tar, compressed tar, 7z, rar, or
// single compressed stream), extract it into a temporary directory, sync the
// resulting tree into a filesystem folder via lariv.filesystem_sync, and follow
// progress over Server-Sent Events (SSE).
//
// Bus keys consumed:
//
//	routes                                   *map[string]core.AppGetter[httplib.Route] (lariv.http_server)
//	html_frags                               *map[string]httplib.HTMLFrag (lariv.http_server)
//	web_components                           *map[string]webcomponents.Component (lariv.web_components)
//	users.guards.auth                        func(*core.App, http.Handler) http.Handler
//	users.current_user                       func(context.Context) (int64, string, bool, bool)
//	filesystem.sidebar_items                 *map[string]any (lariv.filesystem)
//	filesystem.services.authorize_create_in  fsLib.AuthorizeCreateInFunc
//	filesystem.services.folder_sidebar       fsLib.FolderSidebarFunc (optional)
//	filesystem.services.folder_crumbs        fsLib.FolderCrumbsFunc (optional)
//	filesystem_sync.services.sync_directory  syncLib.SyncDirectoryFunc
//
// Bus keys published or modified:
//
//	routes                                          archive sync form, submit, and progress SSE routes
//	                                                (plus _partial and _nav variants for GET routes)
//	html_frags                                      "lariv.filesystem_sync_archive.document",
//	                                                "lariv.filesystem_sync_archive.nav",
//	                                                "lariv.filesystem_sync_archive.body"
//	web_components["lariv-zip-progress"]            progress bar web component (in Provide)
//	filesystem.sidebar_items["lariv.filesystem_sync_archive"]  sidebar modal trigger
//	filesystem_sync_archive.progress                *progressHub for SSE progress events
package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	syncLib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	busNamespace = "filesystem_sync_archive"
	busProgress  = "progress"
)

// currentUserFunc matches the function signature published at users.current_user.
type currentUserFunc = func(context.Context) (int64, string, bool, bool)

// actorFromBus resolves the authenticated usersLib.Actor from users.current_user on the bus.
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

// syncDirectoryFromBus fetches filesystem_sync.services.sync_directory from the bus.
func syncDirectoryFromBus(app *core.App) (syncLib.SyncDirectoryFunc, error) {
	fn, ok := app.GetItem[syncLib.SyncDirectoryFunc]("filesystem_sync", "services", "sync_directory")
	if !ok || fn == nil {
		return nil, errors.New("filesystem_sync.services.sync_directory not found")
	}
	return fn, nil
}

// authorizeCreateInFromBus fetches filesystem.services.authorize_create_in from the bus.
func authorizeCreateInFromBus(app *core.App) (fsLib.AuthorizeCreateInFunc, error) {
	fn, ok := app.GetItem[fsLib.AuthorizeCreateInFunc]("filesystem", "services", "authorize_create_in")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.authorize_create_in not found")
	}
	return fn, nil
}

// folderSidebarFromBus fetches the optional filesystem.services.folder_sidebar renderer.
func folderSidebarFromBus(app *core.App) fsLib.FolderSidebarFunc {
	fn, _ := app.GetItem[fsLib.FolderSidebarFunc]("filesystem", "services", "folder_sidebar")
	return fn
}

// folderCrumbsFromBus fetches filesystem.services.folder_crumbs from the bus.
func folderCrumbsFromBus(app *core.App) (fsLib.FolderCrumbsFunc, error) {
	fn, ok := app.GetItem[fsLib.FolderCrumbsFunc]("filesystem", "services", "folder_crumbs")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.folder_crumbs not found")
	}
	return fn, nil
}
