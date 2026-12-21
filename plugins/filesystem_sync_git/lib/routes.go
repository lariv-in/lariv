package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "filesystem_sync_git"

const (
	nameList       = "list"
	nameListQuery  = "list_query"
	nameCreate     = "create"
	nameCreatePost = "create_post"
	nameCreateFor  = "create_for"
	nameDetail     = "detail"
	nameEdit       = "edit"
	nameEditPost   = "edit_post"
	nameDelete     = "delete"
	nameDeletePost = "delete_post"
	nameRun        = "run"
	nameRunPost    = "run_post"
	nameForce      = "force"
	nameForcePost  = "force_post"
)

type routeHandler func(*core.App, http.ResponseWriter, *http.Request)

func adminGuarded(fn routeHandler) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		checked := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := actorFromBus(a, r.Context())
			if !ok || (!actor.Superuser && !usersLib.Allowed(a, AllowAdmin, actor.Role)) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			fn(a, w, r)
		})
		return authGuard(a)(a, checked), nil
	}
}

func authOnly(fn routeHandler) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		return authGuard(a)(a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fn(a, w, r)
		})), nil
	}
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAdmin, nil); err != nil {
		return err
	}
	specs := []struct {
		name   string
		method string
		path   string
		fn     routeHandler
		admin  bool
	}{
		{nameList, http.MethodGet, "/dashboard/filesystem/git-sync", handleList, true},
		{nameListQuery, httplib.MethodQuery, "/dashboard/filesystem/git-sync", handleList, true},
		{nameCreate, http.MethodGet, "/dashboard/filesystem/git-sync/create", handleCreateGet, true},
		{nameCreatePost, http.MethodPost, "/dashboard/filesystem/git-sync/create", handleCreatePost, true},
		{nameCreateFor, http.MethodGet, "/dashboard/filesystem/{directory_id}/git-sync/create", handleCreateForGet, true},
		{nameRun, http.MethodGet, "/dashboard/filesystem/{directory_id}/git-sync/run", handleRunGet, false},
		{nameRunPost, http.MethodPost, "/dashboard/filesystem/{directory_id}/git-sync/run", handleRunPost, false},
		{nameForce, http.MethodGet, "/dashboard/filesystem/{directory_id}/git-sync/force", handleForceGet, false},
		{nameForcePost, http.MethodPost, "/dashboard/filesystem/{directory_id}/git-sync/force", handleForcePost, false},
		{nameDetail, http.MethodGet, "/dashboard/filesystem/{directory_id}/git-sync", handleDetail, true},
		{nameEdit, http.MethodGet, "/dashboard/filesystem/{directory_id}/git-sync/edit", handleEditGet, true},
		{nameEditPost, http.MethodPost, "/dashboard/filesystem/{directory_id}/git-sync/edit", handleEditPost, true},
		{nameDelete, http.MethodGet, "/dashboard/filesystem/{directory_id}/git-sync/delete", handleDeleteGet, true},
		{nameDeletePost, http.MethodPost, "/dashboard/filesystem/{directory_id}/git-sync/delete", handleDeletePost, true},
	}
	for _, s := range specs {
		var h func(*core.App) (http.Handler, error)
		if s.admin {
			h = adminGuarded(s.fn)
		} else {
			h = authOnly(s.fn)
		}
		if _, err := httplib.Mount(app, routeOwner, s.name, s.method, s.path, h); err != nil {
			return err
		}
		if s.method == http.MethodGet || s.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, s.name+"_partial", s.method, httplib.PartialPath(s.path), h); err != nil {
				return err
			}
		}
		if s.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, s.name+"_nav", s.method, httplib.NavPath(s.path), h); err != nil {
				return err
			}
		}
	}
	return nil
}
