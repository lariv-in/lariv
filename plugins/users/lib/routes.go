package lib

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const (
	pathUsers           = "/users"
	pathNew             = "/users/new"
	pathUser            = "/users/{id}"
	pathEdit            = "/users/{id}/edit"
	pathPassword        = "/users/{id}/password"
	pathSelf            = "/users/self"
	pathSelfEdit        = "/users/self/edit"
	pathSelfPassword    = "/users/self/password"
	pathLogin           = "/users/login"
	pathLogout          = "/users/logout"
	pathUnauthenticated = "/users/unauthenticated"
	pathSelect          = "/users/select"
	pathEffective       = "/users/effective-user"
)

func userPath(id int64, suffix string) string {
	return "/users/" + strconv.FormatInt(id, 10) + suffix
}

// installHome records the page opened after login and signup.
// Another plugin can replace ("users", "home") with its own path.
func installHome(app *core.App) {
	app.SetItem(pathUsers, "users", "home")
}

func homePath(app *core.App) string {
	path, ok := app.GetItem[string]("users", "home")
	if !ok || path == "" {
		return pathUsers
	}
	return path
}

type handlerFunc func(*core.App, http.ResponseWriter, *http.Request)

func installRoutes(app *core.App) error {
	routes := []struct {
		method string
		path   string
		handle handlerFunc
		guard  func(*core.App, http.Handler) http.Handler
	}{
		{httplib.MethodQuery, pathUsers, listUsersPage, roleGuard(pathUsers)},
		{http.MethodGet, pathUsers, listUsersPage, roleGuard(pathUsers)},
		{http.MethodGet, pathNew, createUserPage, roleGuard(pathNew)},
		{http.MethodPost, pathUsers, createUserPage, roleGuard(pathNew)},
		{http.MethodGet, pathUser, userDetail, roleGuard(pathUser)},
		{http.MethodGet, pathEdit, editUserPage, roleGuard(pathEdit)},
		{http.MethodPut, pathUser, editUserPage, roleGuard(pathUser)},
		{http.MethodDelete, pathUser, deleteUserPage, roleGuard(pathUser)},
		{http.MethodGet, pathPassword, passwordPage, RequireAuth},
		{http.MethodPut, pathPassword, passwordPage, RequireAuth},
		{http.MethodGet, pathSelf, selfPage, RequireAuth},
		{http.MethodPut, pathSelf, selfPage, RequireAuth},
		{http.MethodGet, pathSelfEdit, selfPage, RequireAuth},
		{http.MethodGet, pathSelfPassword, selfPasswordPage, RequireAuth},
		{http.MethodPut, pathSelfPassword, selfPasswordPage, RequireAuth},
		{http.MethodGet, pathLogin, loginPage, nil},
		{http.MethodPost, pathLogin, loginPage, nil},
		{http.MethodDelete, pathLogout, logoutPage, RequireAuth},
		{http.MethodGet, pathUnauthenticated, unauthenticatedPage, nil},
		{httplib.MethodQuery, pathSelect, selectPage, roleGuard(pathSelect)},
		{http.MethodGet, pathSelect, selectPage, roleGuard(pathSelect)},
		{httplib.MethodQuery, pathEffective, effectivePage, requireActualSuperuser},
		{http.MethodGet, pathEffective, effectivePage, requireActualSuperuser},
		{http.MethodPost, pathEffective, effectivePage, requireActualSuperuser},
		{http.MethodDelete, pathEffective, effectivePage, requireActualSuperuser},
	}
	for _, route := range routes {
		if err := registerRoute(app, route.method, route.path, route.handle, route.guard); err != nil {
			return err
		}
	}
	return nil
}

func roleGuard(path string) func(*core.App, http.Handler) http.Handler {
	return func(app *core.App, next http.Handler) http.Handler {
		return RequireRole(app, path, next)
	}
}

func registerRoute(app *core.App, method, path string, handle handlerFunc, guard func(*core.App, http.Handler) http.Handler) error {
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		return errors.New("routes not found in the app bus; is lariv.http_server installed?")
	}
	name := routeName(method, path)
	if _, exists := (*routes)[name]; exists {
		return errors.New("route " + name + " is already registered")
	}
	(*routes)[name] = func(a *core.App) (httplib.Route, error) {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handle(a, w, r)
		})
		handler := http.Handler(next)
		if guard != nil {
			handler = guard(a, next)
		}
		return httplib.Route{Method: method, Path: path, Handler: handler}, nil
	}
	return nil
}

func routeName(method, path string) string {
	route := httplib.Route{Method: method, Path: path}
	return route.String()
}
