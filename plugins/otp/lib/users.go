package lib

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// guardFunc and currentRoleFunc match the unnamed types users publishes on the bus.
type guardFunc = func(*core.App, http.Handler) http.Handler
type currentRoleFunc = func(context.Context) (string, bool, bool)

func usersGuard(app *core.App, key string) (guardFunc, error) {
	guard, ok := app.GetItem[guardFunc]("users", "guards", key)
	if !ok || guard == nil {
		return nil, fmt.Errorf("users guard %q not found in the app bus; is lariv.users installed?", key)
	}
	return guard, nil
}

func usersCurrentRole(app *core.App) (currentRoleFunc, error) {
	fn, ok := app.GetItem[currentRoleFunc]("users", "current_role")
	if !ok || fn == nil {
		return nil, errors.New("users current_role not found in the app bus; is lariv.users installed?")
	}
	return fn, nil
}

func usersFindByIdentifier(app *core.App) (usersLib.FindByIdentifierFunc, error) {
	fn, ok := app.GetItem[usersLib.FindByIdentifierFunc]("users", "services", "find_by_identifier")
	if !ok || fn == nil {
		return nil, errors.New("users find_by_identifier service not found in the app bus; is lariv.users installed?")
	}
	return fn, nil
}

func usersSetPassword(app *core.App) (usersLib.SetPasswordFunc, error) {
	fn, ok := app.GetItem[usersLib.SetPasswordFunc]("users", "services", "set_password")
	if !ok || fn == nil {
		return nil, errors.New("users set_password service not found in the app bus; is lariv.users installed?")
	}
	return fn, nil
}

func usersIssueSession(app *core.App) (usersLib.IssueSessionFunc, error) {
	fn, ok := app.GetItem[usersLib.IssueSessionFunc]("users", "services", "issue_session")
	if !ok || fn == nil {
		return nil, errors.New("users issue_session service not found in the app bus; is lariv.users installed?")
	}
	return fn, nil
}

// usersLoginPath returns the users login page. users mounts it under ("users", "login").
func usersLoginPath(app *core.App) (string, error) {
	return httplib.Path(app, "users", "login")
}

// usersHome returns the path users sends a signed-in user to after login. Users stores that page
// as a route key, which is resolved through the routes map.
func usersHome(app *core.App) (string, error) {
	key, ok := app.GetItem[string]("users", "home")
	if !ok || key == "" {
		return "", errors.New("users home not found in the app bus; is lariv.users installed?")
	}
	return httplib.PathForKey(app, key)
}
