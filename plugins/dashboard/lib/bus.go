// Package lib implements the lariv.dashboard plugin, which provides the
// post-login launchpad page, role-filtered app tile grid, root redirect, and
// relocates lariv.users routes under /dashboard.
//
// Bus keys published or modified:
//
//	dashboard.apps  *map[string]any  (seeded in Provide, deleted on End; values are AppTile)
//	users.home      string           (overwritten in Register with the dashboard.launchpad route key)
//
// Bus keys read from lariv.users (no Go import dependency):
//
//	users.guards.auth           func(*core.App, http.Handler) http.Handler
//	users.guards.optional_auth  func(*core.App, http.Handler) http.Handler
//	users.current_role          func(context.Context) (role string, superuser bool, loggedIn bool)
package lib

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
)

// guard wraps a handler with an auth check. It is the type users publishes on the bus.
type guard = func(*core.App, http.Handler) http.Handler

// roleFunc returns the effective role for ctx, its superuser flag, and whether a session exists.
type roleFunc = func(context.Context) (string, bool, bool)

// usersGuard fetches a users guard by key ("auth" or "optional_auth").
func usersGuard(app *core.App, key string) (guard, error) {
	g, ok := app.GetItem[guard]("users", "guards", key)
	if !ok || g == nil {
		return nil, fmt.Errorf("users guard %q not found in the app bus; is lariv.users installed?", key)
	}
	return g, nil
}

// usersRole fetches the users current-role accessor.
func usersRole(app *core.App) (roleFunc, error) {
	fn, ok := app.GetItem[roleFunc]("users", "current_role")
	if !ok || fn == nil {
		return nil, errors.New("users current_role not found in the app bus; is lariv.users installed?")
	}
	return fn, nil
}
