package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// routeOwner is the bus namespace under which filesystem mounts its routes. Pages resolve a route
// by name with routePath or routePathFor. The raw paths appear only in routeSpecs.
const routeOwner = "filesystem"

// Route names. A name covers one method and path. A "...Submit" name is the POST for the form
// that a GET name shows, and both share one path, so links use the GET name.
const (
	nameRoot                  = "root"
	nameRootQuery             = "root_query"
	nameCreate                = "create"
	nameCreateSubmit          = "create_submit"
	nameCreateIn              = "create_in"
	nameCreateInSubmit        = "create_in_submit"
	nameUpload                = "upload"
	nameUploadSubmit          = "upload_submit"
	nameUploadIn              = "upload_in"
	nameUploadInSubmit        = "upload_in_submit"
	nameSelect                = "select"
	nameSelectQuery           = "select_query"
	nameSelectIn              = "select_in"
	nameSelectInQuery         = "select_in_query"
	nameFileSelect            = "file_select"
	nameFileSelectQuery       = "file_select_query"
	nameFileSelectIn          = "file_select_in"
	nameFileSelectInQuery     = "file_select_in_query"
	nameFileSelected          = "file_selected"
	nameFileSelectedQuery     = "file_selected_query"
	nameNodeSelect            = "node_select"
	nameNodeSelectQuery       = "node_select_query"
	nameNodeSelectIn          = "node_select_in"
	nameNodeSelectInQuery     = "node_select_in_query"
	nameMoveSelect            = "move_select"
	nameMoveSelectQuery       = "move_select_query"
	nameMoveSelectIn          = "move_select_in"
	nameMoveSelectInQuery     = "move_select_in_query"
	nameDownloadRoot          = "download_root"
	nameBulkDelete            = "bulk_delete"
	nameBulkDeleteSubmit      = "bulk_delete_submit"
	nameBulkMove              = "bulk_move"
	nameBulkMoveSubmit        = "bulk_move_submit"
	nameBulkDownload          = "bulk_download"
	namePermissions           = "permissions"
	namePermissionsSubmit     = "permissions_submit"
	nameNode                  = "node"
	nameNodeQuery             = "node_query"
	nameEdit                  = "edit"
	nameEditSubmit            = "edit_submit"
	nameContent               = "content"
	nameDelete                = "delete"
	nameDeleteSubmit          = "delete_submit"
	nameMove                  = "move"
	nameMoveSubmit            = "move_submit"
	nameNodePermissions       = "node_permissions"
	nameNodePermissionsSubmit = "node_permissions_submit"
	nameDownload              = "download"
	namePDF                   = "pdf"
)

// adminRole is the users admin role name.
const adminRole = usersLib.RoleAdmin

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
	admin  bool
}

// routeSpecs is the only place the filesystem paths are written.
func routeSpecs() []routeSpec {
	get, post := httplib.MethodGet, httplib.MethodPost
	const root = "/dashboard/filesystem"
	return []routeSpec{
		{nameRoot, get, root, rootPage, false},
		{nameRootQuery, httplib.MethodQuery, root, rootPage, false},
		{nameCreate, get, root + "/create", createForm, false},
		{nameCreateSubmit, post, root + "/create", createSubmit, false},
		{nameCreateIn, get, root + "/create/in/{parent_id}", createForm, false},
		{nameCreateInSubmit, post, root + "/create/in/{parent_id}", createSubmit, false},
		{nameUpload, get, root + "/upload", uploadForm, false},
		{nameUploadSubmit, post, root + "/upload", uploadSubmit, false},
		{nameUploadIn, get, root + "/upload/in/{parent_id}", uploadForm, false},
		{nameUploadInSubmit, post, root + "/upload/in/{parent_id}", uploadSubmit, false},
		{nameSelect, get, root + "/select", pickerHandler(pickFolders, pickerRoutes{nameSelect, nameSelectIn}), false},
		{nameSelectQuery, httplib.MethodQuery, root + "/select", pickerHandler(pickFolders, pickerRoutes{nameSelect, nameSelectIn}), false},
		{nameSelectIn, get, root + "/select/in/{parent_id}", pickerHandler(pickFolders, pickerRoutes{nameSelect, nameSelectIn}), false},
		{nameSelectInQuery, httplib.MethodQuery, root + "/select/in/{parent_id}", pickerHandler(pickFolders, pickerRoutes{nameSelect, nameSelectIn}), false},
		{nameFileSelect, get, root + "/file-select", pickerHandler(pickFiles, pickerRoutes{nameFileSelect, nameFileSelectIn}), false},
		{nameFileSelectQuery, httplib.MethodQuery, root + "/file-select", pickerHandler(pickFiles, pickerRoutes{nameFileSelect, nameFileSelectIn}), false},
		{nameFileSelectIn, get, root + "/file-select/in/{parent_id}", pickerHandler(pickFiles, pickerRoutes{nameFileSelect, nameFileSelectIn}), false},
		{nameFileSelectInQuery, httplib.MethodQuery, root + "/file-select/in/{parent_id}", pickerHandler(pickFiles, pickerRoutes{nameFileSelect, nameFileSelectIn}), false},
		{nameFileSelected, get, root + "/file-selected", fileSelectedPage, false},
		{nameFileSelectedQuery, httplib.MethodQuery, root + "/file-selected", fileSelectedPage, false},
		{nameNodeSelect, get, root + "/node-select", pickerHandler(pickAny, pickerRoutes{nameNodeSelect, nameNodeSelectIn}), false},
		{nameNodeSelectQuery, httplib.MethodQuery, root + "/node-select", pickerHandler(pickAny, pickerRoutes{nameNodeSelect, nameNodeSelectIn}), false},
		{nameNodeSelectIn, get, root + "/node-select/in/{parent_id}", pickerHandler(pickAny, pickerRoutes{nameNodeSelect, nameNodeSelectIn}), false},
		{nameNodeSelectInQuery, httplib.MethodQuery, root + "/node-select/in/{parent_id}", pickerHandler(pickAny, pickerRoutes{nameNodeSelect, nameNodeSelectIn}), false},
		{nameMoveSelect, get, root + "/move-select", pickerHandler(pickFolders, pickerRoutes{nameMoveSelect, nameMoveSelectIn}), false},
		{nameMoveSelectQuery, httplib.MethodQuery, root + "/move-select", pickerHandler(pickFolders, pickerRoutes{nameMoveSelect, nameMoveSelectIn}), false},
		{nameMoveSelectIn, get, root + "/move-select/in/{parent_id}", pickerHandler(pickFolders, pickerRoutes{nameMoveSelect, nameMoveSelectIn}), false},
		{nameMoveSelectInQuery, httplib.MethodQuery, root + "/move-select/in/{parent_id}", pickerHandler(pickFolders, pickerRoutes{nameMoveSelect, nameMoveSelectIn}), false},
		{nameDownloadRoot, get, root + "/download", downloadRoot, false},
		{nameBulkDelete, get, root + "/bulk-delete", bulkDeleteForm, false},
		{nameBulkDeleteSubmit, post, root + "/bulk-delete", bulkDeleteSubmit, false},
		{nameBulkMove, get, root + "/bulk-move", bulkMoveForm, false},
		{nameBulkMoveSubmit, post, root + "/bulk-move", bulkMoveSubmit, false},
		{nameBulkDownload, get, root + "/bulk-download", bulkDownload, false},
		{namePermissions, get, root + "/permissions", rootPermissionsForm, true},
		{namePermissionsSubmit, post, root + "/permissions", rootPermissionsSubmit, true},
		{nameNode, get, root + "/{id}", detailPage, false},
		{nameNodeQuery, httplib.MethodQuery, root + "/{id}", detailPage, false},
		{nameEdit, get, root + "/{id}/edit", editForm, false},
		{nameEditSubmit, post, root + "/{id}/edit", editSubmit, false},
		{nameContent, post, root + "/{id}/content", contentSubmit, false},
		{nameDelete, get, root + "/{id}/delete", deleteForm, false},
		{nameDeleteSubmit, post, root + "/{id}/delete", deleteSubmit, false},
		{nameMove, get, root + "/{id}/move", moveForm, false},
		{nameMoveSubmit, post, root + "/{id}/move", moveSubmit, false},
		{nameNodePermissions, get, root + "/{id}/permissions", nodePermissionsForm, true},
		{nameNodePermissionsSubmit, post, root + "/{id}/permissions", nodePermissionsSubmit, true},
		{nameDownload, get, root + "/{id}/download", downloadNode, false},
		{namePDF, get, root + "/{id}/pdf", pdfPage, false},
	}
}

func installRoutes(app *core.App) error {
	for _, spec := range routeSpecs() {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec)); err != nil {
			return fmt.Errorf("mount %s: %w", spec.name, err)
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec)); err != nil {
				return fmt.Errorf("mount %s partial: %w", spec.name, err)
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec)); err != nil {
				return fmt.Errorf("mount %s nav: %w", spec.name, err)
			}
		}
	}
	return nil
}

// guardedHandler wraps the handler in the users auth guard, and in an admin check for the
// permission routes. The guard is fetched from the bus when the route is resolved.
func guardedHandler(spec routeSpec) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, err := usersGuard(a, "auth")
		if err != nil {
			return nil, err
		}
		var next http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			spec.handle(a, w, r)
		})
		next = denyUnassigned(a, next)
		if spec.admin {
			next = requireAdmin(a, next)
		}
		return guard(a, next), nil
	}
}

// usersGuard fetches a users guard middleware from the bus under users.guards.<key>.
func usersGuard(app *core.App, key string) (func(*core.App, http.Handler) http.Handler, error) {
	guard, ok := app.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", key)
	if !ok || guard == nil {
		return nil, fmt.Errorf("users guard %q not found in the app bus; is lariv.users installed?", key)
	}
	return guard, nil
}

// denyUnassigned blocks the default role from every filesystem route. A superuser still passes.
// Other roles are decided by node access bits.
func denyUnassigned(app *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := actorFromBus(app, r.Context())
		if ok && !actor.Superuser && actor.Role == usersLib.RoleUnassigned {
			http.Error(w, "you do not have access to this page", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireAdmin restricts permission routes to admins and superusers; handlers additionally
// enforce AuthorizeSetAccess or AuthorizeSetRootAccess (owner or superuser).
func requireAdmin(app *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := actorFromBus(app, r.Context())
		if !ok || !canAdmin(actor) {
			http.Error(w, "you do not have access to this page", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
