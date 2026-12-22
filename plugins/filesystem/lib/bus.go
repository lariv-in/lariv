// Package lib implements the lariv.filesystem plugin, providing a virtual filesystem
// backed by PostgreSQL ltree paths, pluggable blob storage (local disk or GCS),
// Unix-style permissions, Lucene search, zip archiving, web UI fragments, and
// core.App bus services.
package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The filesystem plugin reads and publishes these keys on core.App. Other plugins never
// import its functions. They use the keys, route names, and html fragment names below.
//
// Consumed:
//
//	db.pg                             *pgxpool.Pool, set by lariv.pgdb.
//	routes                            map of "METHOD /path" route keys to getters, set by lariv.http_server.
//	html_frags                        fragment registry, set by lariv.http_server.
//	migrations                        *migration.Registry, set by lariv.migration. Migrations
//	                                  are added with Registry.Add("filesystem", ...).
//	config.filesystem                 *FilesystemConfig, read lazily on first use of filesystem.store.
//	dashboard.apps                    the launchpad tile collection.
//	users.guards.auth                 RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                effective user ID, role, and superuser flag.
//	roles.lariv.catalog               role catalog read via users.Roles and users.TitleOf.
//	users.RoleAdmin, users.RoleUnassigned (constants, read through the package import).
//
// Published:
//
//	routes                            "GET /dashboard/filesystem" and every other route in
//	                                  routes.go (plus _partial and _nav variants), keyed by
//	                                  "METHOD /path"; reverse lookups live at route_keys.filesystem.<name>.
//	html_frags                        "lariv.filesystem.<frag>" fragment names (document, nav, body).
//	dashboard.apps["lariv.filesystem"] the app tile.
//	migrations["filesystem"]          the v1 and v2 schema migrations (via the migration registry).
//	models.filesystem.node            *pgdb.Model for filesystem.filesystem_nodes.
//	config.filesystem                 *FilesystemConfig, with defaults before config.toml is read.
//	filesystem.store                  *storeHolder set in Register that builds the Filestore on
//	                                  first use (or a Filestore placed directly on the bus in tests).
//	filesystem.sidebar_items          *map[string]any of SidebarItem, keyed by Key. Seeded empty
//	                                  in Provide. Other plugins add entries in Register.
//	filesystem.detail_actions         *map[string]any of DetailAction, keyed by Key. Seeded empty
//	                                  in Provide. Other plugins add entries in Register.
//	filesystem.on_change              *map[string]any of OnNodeChangeFunc, keyed by plugin key.
//	                                  Seeded empty in Provide. Invoked in sorted key order after VNode mutations.
//	filesystem.services.get_node           GetNodeFunc: load one NodeInfo by ID.
//	filesystem.services.get_by_path        GetNodeByPathFunc: load one NodeInfo by slash path.
//	filesystem.services.open_node          OpenNodeFunc: open blob reader + NodeInfo by ID.
//	filesystem.services.replace_content    ReplaceContentFunc: replace a file node's blob bytes.
//	filesystem.services.create_file_at     CreateFileAtFunc: ensure directory path and create a file.
//	filesystem.services.ensure_directory   EnsureDirectoryFunc: ensure a directory path exists (creating missing
//	                                       folders with the given owner and role) and return the deepest NodeInfo.
//	                                       Idempotent; existing folders are not modified.
//	filesystem.services.list_descendants   ListDescendantsFunc: list every descendant NodeInfo below folderID.
//	filesystem.services.get_store          GetStoreFunc: resolve the configured Filestore.
//	filesystem.services.notify_change      NotifyChangeFunc: trigger filesystem.on_change listeners.
//	filesystem.services.encode_label       EncodeLabelFunc: encode a node name to an ltree label.
//	filesystem.services.decode_label       DecodeLabelFunc: decode an ltree label to a node name.
//	filesystem.services.sanitize_name      SanitizeNameFunc: sanitize a node name.
//	filesystem.services.authorize_create_in AuthorizeCreateInFunc: check create permission inside folderID (0 = root).
//	filesystem.services.authorize_change   AuthorizeChangeFunc: check write permission on a Node.
//	filesystem.services.folder_sidebar     FolderSidebarFunc: render the filesystem sidebar for folderID (0 = root).
//	filesystem.services.folder_crumbs      FolderCrumbsFunc: build breadcrumb trail for folderID (0 = root).
//
// Any plugin that writes to filesystem.sidebar_items, filesystem.detail_actions, or
// filesystem.on_change must list lariv.filesystem in its Dependencies, so the Provide phase runs first.
const (
	busNamespace    = "filesystem"
	busStore        = "store"
	busSidebarItems = "sidebar_items"
	busDetailActs   = "detail_actions"
	busOnChange     = "on_change"
)

// StoreFromBus returns the blob store. The bus holds a storeHolder that builds the backend
// on first use. A Filestore placed directly on the bus, as the tests do, is returned as is.
func StoreFromBus(app *core.App) (Filestore, error) {
	if store, ok := app.GetItem[Filestore](busNamespace, busStore); ok && store != nil {
		return store, nil
	}
	holder, ok := app.GetItem[*storeHolder](busNamespace, busStore)
	if !ok || holder == nil {
		return nil, errors.New("filesystem store is not installed; is lariv.filesystem installed?")
	}
	return holder.get()
}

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
