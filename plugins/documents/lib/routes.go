package lib

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "documents"

const (
	nameList                    = "list"
	nameListQuery               = "list_query"
	nameSelect                  = "select"
	nameSelectQuery             = "select_query"
	nameCreate                  = "create"
	nameCreateSubmit            = "create_submit"
	nameDetail                  = "detail"
	nameDetailSubmit            = "detail_submit"
	nameAutosave                = "autosave"
	nameHistory                 = "history"
	nameHistoryDetail           = "history_detail"
	nameHistoryRestore          = "history_restore"
	nameHistoryPrune            = "history_prune"
	nameDelete                  = "delete"
	nameDeleteSubmit            = "delete_submit"
	nameDuplicate               = "duplicate"
	nameExportHTML              = "export_html"
	namePreview                 = "preview"
	namePrefsGet                = "preferences_get"
	namePrefsPost               = "preferences_post"
	nameTagList                 = "tags_list"
	nameTagListQuery            = "tags_list_query"
	nameTagCreate               = "tags_create"
	nameTagCreatePost           = "tags_create_submit"
	nameTagSelect               = "tags_select"
	nameTagSelectQuery          = "tags_select_query"
	nameTagDetail               = "tags_detail"
	nameTagEdit                 = "tags_edit"
	nameTagEditPost             = "tags_edit_submit"
	nameTagDelete               = "tags_delete"
	nameTagDeletePost           = "tags_delete_submit"
	nameTemplateList            = "templates_list"
	nameTemplateListQuery       = "templates_list_query"
	nameTemplateCreate          = "templates_create"
	nameTemplateCreatePost      = "templates_create_submit"
	nameTemplateSelect          = "templates_select"
	nameTemplateSelectQuery     = "templates_select_query"
	nameTemplateDetail          = "templates_detail"
	nameTemplateEdit            = "templates_edit"
	nameTemplateEditPost        = "templates_edit_submit"
	nameTemplateDelete          = "templates_delete"
	nameTemplateDeletePost      = "templates_delete_submit"
	nameTemplateDuplicate       = "templates_duplicate"
	nameTemplateDefaults        = "template_defaults"
	namePermissions             = "permissions"
	namePermissionsPost         = "permissions_submit"
	nameTemplatePermissions     = "templates_permissions"
	nameTemplatePermissionsPost = "templates_permissions_submit"
	nameDefaultsGet             = "defaults_get"
	nameDefaultsPost            = "defaults_post"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name    string
	method  string
	path    string
	handle  handlerFunc
	partial bool
}

func routeTable() []routeSpec {
	return []routeSpec{
		{nameList, http.MethodGet, "/dashboard/documents", listPage, true},
		{nameListQuery, httplib.MethodQuery, "/dashboard/documents", listPage, true},
		{nameSelect, http.MethodGet, "/dashboard/documents/select", selectPage, true},
		{nameSelectQuery, httplib.MethodQuery, "/dashboard/documents/select", selectPage, true},
		{nameCreate, http.MethodGet, "/dashboard/documents/create", createForm, true},
		{nameCreateSubmit, http.MethodPost, "/dashboard/documents/create", createSubmit, false},
		{namePrefsGet, http.MethodGet, "/dashboard/documents/preferences", preferencesForm, true},
		{namePrefsPost, http.MethodPost, "/dashboard/documents/preferences", preferencesSubmit, false},
		{nameTagList, http.MethodGet, "/dashboard/document-tags", tagListPage, true},
		{nameTagListQuery, httplib.MethodQuery, "/dashboard/document-tags", tagListPage, true},
		{nameTagCreate, http.MethodGet, "/dashboard/document-tags/create", tagCreateForm, true},
		{nameTagCreatePost, http.MethodPost, "/dashboard/document-tags/create", tagCreateSubmit, false},
		{nameTagSelect, http.MethodGet, "/dashboard/document-tags/select", tagSelectPage, true},
		{nameTagSelectQuery, httplib.MethodQuery, "/dashboard/document-tags/select", tagSelectPage, true},
		{nameTagDetail, http.MethodGet, "/dashboard/document-tags/{id}", tagDetailPage, true},
		{nameTagEdit, http.MethodGet, "/dashboard/document-tags/{id}/edit", tagEditForm, true},
		{nameTagEditPost, http.MethodPost, "/dashboard/document-tags/{id}/edit", tagEditSubmit, false},
		{nameTagDelete, http.MethodGet, "/dashboard/document-tags/{id}/delete", tagDeleteForm, true},
		{nameTagDeletePost, http.MethodPost, "/dashboard/document-tags/{id}/delete", tagDeleteSubmit, false},
		{nameTemplateList, http.MethodGet, "/dashboard/document-templates", templateListPage, true},
		{nameTemplateListQuery, httplib.MethodQuery, "/dashboard/document-templates", templateListPage, true},
		{nameTemplateCreate, http.MethodGet, "/dashboard/document-templates/create", templateCreateForm, true},
		{nameTemplateCreatePost, http.MethodPost, "/dashboard/document-templates/create", templateCreateSubmit, false},
		{nameTemplateSelect, http.MethodGet, "/dashboard/document-templates/select", templateSelectPage, true},
		{nameTemplateSelectQuery, httplib.MethodQuery, "/dashboard/document-templates/select", templateSelectPage, true},
		{nameTemplateDetail, http.MethodGet, "/dashboard/document-templates/{id}", templateDetailPage, true},
		{nameTemplateEdit, http.MethodGet, "/dashboard/document-templates/{id}/edit", templateEditForm, true},
		{nameTemplateEditPost, http.MethodPost, "/dashboard/document-templates/{id}/edit", templateEditSubmit, false},
		{nameTemplateDelete, http.MethodGet, "/dashboard/document-templates/{id}/delete", templateDeleteForm, true},
		{nameTemplateDeletePost, http.MethodPost, "/dashboard/document-templates/{id}/delete", templateDeleteSubmit, false},
		{nameTemplateDuplicate, http.MethodPost, "/dashboard/document-templates/{id}/duplicate", templateDuplicateSubmit, false},
		{nameTemplateDefaults, http.MethodGet, "/dashboard/documents/template-defaults", templateDefaultsHandler, false},
		{nameDefaultsGet, http.MethodGet, "/dashboard/documents/preferences/access", defaultsForm, true},
		{nameDefaultsPost, http.MethodPost, "/dashboard/documents/preferences/access", defaultsSubmit, false},
		{namePermissions, http.MethodGet, "/dashboard/documents/{id}/permissions", accessFormHandler(kindDocument), true},
		{namePermissionsPost, http.MethodPost, "/dashboard/documents/{id}/permissions", accessSubmitHandler(kindDocument), false},
		{nameTemplatePermissions, http.MethodGet, "/dashboard/document-templates/{id}/permissions", accessFormHandler(kindTemplate), true},
		{nameTemplatePermissionsPost, http.MethodPost, "/dashboard/document-templates/{id}/permissions", accessSubmitHandler(kindTemplate), false},
		{namePreview, http.MethodPost, "/dashboard/documents/preview", previewHTMLHandler, false},
		{nameDetail, http.MethodGet, "/dashboard/documents/{id}", detailPage, true},
		{nameDetailSubmit, http.MethodPost, "/dashboard/documents/{id}", detailSubmit, false},
		{nameAutosave, http.MethodPost, "/dashboard/documents/{id}/autosave", autosaveSubmit, false},
		{nameHistory, http.MethodGet, "/dashboard/documents/{id}/history", historyPage, true},
		{nameHistoryPrune, http.MethodPost, "/dashboard/documents/{id}/history/prune", historyPruneSubmit, false},
		{nameHistoryDetail, http.MethodGet, "/dashboard/documents/{id}/history/{revId}", historyDetailPage, true},
		{nameHistoryRestore, http.MethodPost, "/dashboard/documents/{id}/history/{revId}/restore", historyRestoreSubmit, false},
		{nameDelete, http.MethodGet, "/dashboard/documents/{id}/delete", deleteForm, true},
		{nameDeleteSubmit, http.MethodPost, "/dashboard/documents/{id}/delete", deleteSubmit, false},
		{nameDuplicate, http.MethodPost, "/dashboard/documents/{id}/duplicate", duplicateSubmit, false},
		{nameExportHTML, http.MethodGet, "/dashboard/documents/{id}/export/html", exportHTMLHandler, false},
	}
}

// installRoutes mounts every route in routeTable behind users.guards.auth and users.current_user.
// Routes marked partial also mount _partial (GET/QUERY) and _nav (GET) variants.
func installRoutes(app *core.App) error {
	for _, spec := range routeTable() {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec.handle)); err != nil {
			return err
		}
		if !spec.partial {
			continue
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec.handle)); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec.handle)); err != nil {
				return err
			}
		}
	}
	return nil
}

// roleAllowed reports whether the actor may change global document settings.
func roleAllowed(actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	return actor.Role == usersLib.RoleAdmin
}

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

func guardedHandler(handle handlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, ok := actorFromBus(a, r.Context())
			if !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}
