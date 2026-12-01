package lib

import (
	"net/http"
	"strconv"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routeOwner is the bus namespace under which users mounts its routes. Pages resolve a route by
// its name with httplib.Path or httplib.PathForKey. The raw paths appear only in routeTable.
const routeOwner = "users"

// Route names. Each one is unique per method and path, so it maps to exactly one route.
const (
	nameList            = "list"
	nameListQuery       = "list_query"
	nameNew             = "new"
	nameCreate          = "create"
	nameUser            = "user"
	nameUserEdit        = "user_edit"
	nameUserUpdate      = "user_update"
	nameUserDelete      = "user_delete"
	nameUserPassword    = "user_password"
	nameUserPasswordPut = "user_password_put"
	nameSelf            = "self"
	nameSelfUpdate      = "self_update"
	nameSelfEdit        = "self_edit"
	nameSelfPassword    = "self_password"
	nameSelfPasswordPut = "self_password_put"
	nameLogin           = "login"
	nameLoginPost       = "login_post"
	nameLogout          = "logout"
	nameUnauthenticated = "unauthenticated"
	nameSelect          = AllowSelect
	nameSelectQuery     = "select_query"
	nameEffective       = "effective"
	nameEffectiveQuery  = "effective_query"
	nameEffectivePost   = "effective_post"
	nameEffectiveDelete = "effective_delete"
)

type handlerFunc func(*core.App, http.ResponseWriter, *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
	// guard wraps the handler. Nil means no guard. roleGuard checks the allowlist named by the route.
	guard func(*core.App, http.Handler) http.Handler
}

// routeTable is the only place the users paths are written.
var routeTable = []routeSpec{
	{nameListQuery, httplib.MethodQuery, "/users", listUsersPage, roleGuard(nameList)},
	{nameList, http.MethodGet, "/users", listUsersPage, roleGuard(nameList)},
	{nameNew, http.MethodGet, "/users/new", createUserPage, roleGuard(nameNew)},
	{nameCreate, http.MethodPost, "/users", createUserPage, roleGuard(nameNew)},
	{nameUser, http.MethodGet, "/users/{id}", userDetail, roleGuard(nameUser)},
	{nameUserEdit, http.MethodGet, "/users/{id}/edit", editUserPage, roleGuard(nameUserEdit)},
	{nameUserUpdate, http.MethodPut, "/users/{id}", editUserPage, roleGuard(nameUser)},
	{nameUserDelete, http.MethodDelete, "/users/{id}", deleteUserPage, roleGuard(nameUser)},
	{nameUserPassword, http.MethodGet, "/users/{id}/password", passwordPage, RequireAuth},
	{nameUserPasswordPut, http.MethodPut, "/users/{id}/password", passwordPage, RequireAuth},
	{nameSelf, http.MethodGet, "/users/self", selfPage, RequireAuth},
	{nameSelfUpdate, http.MethodPut, "/users/self", selfPage, RequireAuth},
	{nameSelfEdit, http.MethodGet, "/users/self/edit", selfPage, RequireAuth},
	{nameSelfPassword, http.MethodGet, "/users/self/password", selfPasswordPage, RequireAuth},
	{nameSelfPasswordPut, http.MethodPut, "/users/self/password", selfPasswordPage, RequireAuth},
	{nameLogin, http.MethodGet, "/users/login", loginPage, nil},
	{nameLoginPost, http.MethodPost, "/users/login", loginPage, nil},
	{nameLogout, http.MethodDelete, "/users/logout", logoutPage, RequireAuth},
	{nameUnauthenticated, http.MethodGet, "/users/unauthenticated", unauthenticatedPage, nil},
	{nameSelectQuery, httplib.MethodQuery, "/users/select", selectPage, roleGuard(nameSelect)},
	{nameSelect, http.MethodGet, "/users/select", selectPage, roleGuard(nameSelect)},
	{nameEffectiveQuery, httplib.MethodQuery, "/users/effective-user", effectivePage, requireActualSuperuser},
	{nameEffective, http.MethodGet, "/users/effective-user", effectivePage, requireActualSuperuser},
	{nameEffectivePost, http.MethodPost, "/users/effective-user", effectivePage, requireActualSuperuser},
	{nameEffectiveDelete, http.MethodDelete, "/users/effective-user", effectivePage, requireActualSuperuser},
}

func installRoutes(app *core.App) error {
	for _, spec := range routeTable {
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec.handle, spec.guard)); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec.handle, spec.guard)); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec.handle, spec.guard)); err != nil {
				return err
			}
		}
	}
	return nil
}

// guardedHandler builds the handler when the route is resolved, so a guard is fetched from the bus then.
func guardedHandler(handle handlerFunc, guard func(*core.App, http.Handler) http.Handler) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handle(a, w, r)
		})
		if guard == nil {
			return next, nil
		}
		return guard(a, next), nil
	}
}

// roleGuard checks the allowlist named by name, which is the route name that the allowlist covers.
func roleGuard(name string) func(*core.App, http.Handler) http.Handler {
	return func(app *core.App, next http.Handler) http.Handler {
		return RequireRole(app, name, next)
	}
}

// installHome records the page opened after login and signup, as a route key. Another plugin can
// replace ("users", "home") with its own key. It runs after installRoutes, which mounts the key.
func installHome(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameList)
	if err != nil {
		return err
	}
	app.SetItem(key, "users", "home")
	return nil
}

// homePath returns the path of the page users open after login.
func homePath(app *core.App) (string, error) {
	key, ok := app.GetItem[string]("users", "home")
	if !ok || key == "" {
		return httplib.Path(app, routeOwner, nameList)
	}
	return httplib.PathForKey(app, key)
}

// userHref is the detail page of the user with id.
func userHref(app *core.App, id int64) (string, error) {
	return httplib.Path(app, routeOwner, nameUser, strconv.FormatInt(id, 10))
}

// pageLinks are the hrefs a users page can point at. resolveLinks fills every field from the
// routes map. The User fields are filled for the user id that resolveLinks was given.
type pageLinks struct {
	Home, Users, New, Login, Logout, Effective string
	Self, SelfEdit, SelfPassword               string
	User, UserEdit, UserPassword               string
}

func resolveLinks(app *core.App, userID int64) (pageLinks, error) {
	var l pageLinks
	var err error
	if l.Home, err = homePath(app); err != nil {
		return pageLinks{}, err
	}
	fixed := []struct {
		dst  *string
		name string
	}{
		{&l.Users, nameList},
		{&l.New, nameNew},
		{&l.Login, nameLogin},
		{&l.Logout, nameLogout},
		{&l.Effective, nameEffective},
		{&l.Self, nameSelf},
		{&l.SelfEdit, nameSelfEdit},
		{&l.SelfPassword, nameSelfPassword},
	}
	for _, f := range fixed {
		if *f.dst, err = httplib.Path(app, routeOwner, f.name); err != nil {
			return pageLinks{}, err
		}
	}
	id := strconv.FormatInt(userID, 10)
	perUser := []struct {
		dst  *string
		name string
	}{
		{&l.User, nameUser},
		{&l.UserEdit, nameUserEdit},
		{&l.UserPassword, nameUserPassword},
	}
	for _, f := range perUser {
		if *f.dst, err = httplib.Path(app, routeOwner, f.name, id); err != nil {
			return pageLinks{}, err
		}
	}
	return l, nil
}
