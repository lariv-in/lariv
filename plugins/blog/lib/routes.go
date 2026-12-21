package lib

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "blog"

const (
	namePostsList       = "list"
	namePostsListQuery  = "list_query"
	namePostCreate      = "create"
	namePostCreatePost  = "create_post"
	namePostDetail      = "detail"
	namePostEdit        = "edit"
	namePostEditPost    = "edit_post"
	namePostDelete      = "delete"
	namePostDeletePost  = "delete_post"
	nameTagsList        = "tags_list"
	nameTagsListQuery   = "tags_list_query"
	nameTagsSelect      = "tags_select"
	nameTagsSelectQuery = "tags_select_query"
	nameTagCreate       = "tags_create"
	nameTagCreatePost   = "tags_create_post"
	nameTagDetail       = "tags_detail"
	nameTagEdit         = "tags_edit"
	nameTagEditPost     = "tags_edit_post"
	nameTagDelete       = "tags_delete"
	nameTagDeletePost   = "tags_delete_post"
)

type routeHandler func(*core.App, http.ResponseWriter, *http.Request)

func guarded(fn routeHandler) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		checked := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := actorFromBus(a, r.Context())
			if !ok || (!actor.Superuser && !usersLib.Allowed(a, AllowAccess, actor.Role)) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			fn(a, w, r)
		})
		return authGuard(a)(a, checked), nil
	}
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAccess, nil); err != nil {
		return err
	}
	specs := []struct {
		name   string
		method string
		path   string
		fn     routeHandler
	}{
		{namePostsList, http.MethodGet, "/dashboard/blog", handlePostsList},
		{namePostsListQuery, httplib.MethodQuery, "/dashboard/blog", handlePostsList},
		{namePostCreate, http.MethodGet, "/dashboard/blog/create", handlePostCreateGet},
		{namePostCreatePost, http.MethodPost, "/dashboard/blog/create", handlePostCreatePost},
		{namePostDetail, http.MethodGet, "/dashboard/blog/p/{id}", handlePostDetail},
		{namePostEdit, http.MethodGet, "/dashboard/blog/p/{id}/edit", handlePostEditGet},
		{namePostEditPost, http.MethodPost, "/dashboard/blog/p/{id}/edit", handlePostEditPost},
		{namePostDelete, http.MethodGet, "/dashboard/blog/p/{id}/delete", handlePostDeleteGet},
		{namePostDeletePost, http.MethodPost, "/dashboard/blog/p/{id}/delete", handlePostDeletePost},
		{nameTagsList, http.MethodGet, "/dashboard/blog/tags", handleTagsList},
		{nameTagsListQuery, httplib.MethodQuery, "/dashboard/blog/tags", handleTagsList},
		{nameTagsSelect, http.MethodGet, "/dashboard/blog/tags/select", handleTagsSelect},
		{nameTagsSelectQuery, httplib.MethodQuery, "/dashboard/blog/tags/select", handleTagsSelect},
		{nameTagCreate, http.MethodGet, "/dashboard/blog/tags/create", handleTagCreateGet},
		{nameTagCreatePost, http.MethodPost, "/dashboard/blog/tags/create", handleTagCreatePost},
		{nameTagDetail, http.MethodGet, "/dashboard/blog/tags/{id}", handleTagDetail},
		{nameTagEdit, http.MethodGet, "/dashboard/blog/tags/{id}/edit", handleTagEditGet},
		{nameTagEditPost, http.MethodPost, "/dashboard/blog/tags/{id}/edit", handleTagEditPost},
		{nameTagDelete, http.MethodGet, "/dashboard/blog/tags/{id}/delete", handleTagDeleteGet},
		{nameTagDeletePost, http.MethodPost, "/dashboard/blog/tags/{id}/delete", handleTagDeletePost},
	}
	for _, s := range specs {
		h := guarded(s.fn)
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
