// Package lib implements the lariv.users plugin: user accounts, scrypt
// password hashing, HS512 JWT sessions, superuser effective-user impersonation,
// role catalog and route allowlists, the "users"."users" pgdb model and
// migration, HTML UI routes/fragments, and CLI management commands.
//
// Bus keys published or populated by this plugin during Register:
//
//	config.users                       *Config: [users] TOML settings (signingKey,
//	                                   jwtIssuer, defaultTimezone).
//	users.auth_keys                    *keyBox: lazily decoded 64-byte signing and
//	                                   issuer keys (random ephemeral keys if unset).
//	users.guards.auth                  RequireAuth middleware.
//	users.guards.optional_auth         OptionalAuth middleware.
//	users.current_role                 func(context.Context) (role string, superuser, ok bool).
//	users.current_user                 func(context.Context) (id int64, role string, superuser, ok bool).
//	users.services.find_by_identifier  FindByIdentifierFunc.
//	users.services.set_password        SetPasswordFunc.
//	users.services.issue_session       IssueSessionFunc.
//	users.login_links                  *map[string]any of fragment names rendered
//	                                   inside the login form, sorted by key.
//	users.allowlists                   *allowlists: route name -> allowed role names.
//	users.detail_links                 *detailLinks: extra sidebar entries on user detail.
//	users.home                         string: route key opened after login (defaults to GET /users).
//	models.lariv.user                  *pgdb.Model for "users"."users".
//	roles.lariv.catalog                *catalog: registered Role entries.
//	dashboard.apps.lariv.users         dashboard.AppTile for the Users launchpad tile.
package lib

import (
	"context"
	"sort"

	"github.com/lariv-in/lariv/core"
)

// Actor identifies the effective signed-in user for a request or background task.
// Superuser is carried for callers that construct an Actor directly; WithActor
// stores only UserID and Role, and bus services always derive superuser status
// from the role catalog via IsSuperuser.
type Actor struct {
	UserID    int64
	Role      string
	Superuser bool
}

// installBus publishes the users entries other plugins read through core.App,
// so they never import this package:
//
//	users.guards.auth                 RequireAuth: redirects guests to the login page.
//	users.guards.optional_auth        OptionalAuth: attaches a session when one exists.
//	users.current_role                currentRole: effective role for a request context.
//	users.current_user                currentUser: effective user ID, role, and superuser flag
//	                                  for a request context. ok is false without a session.
//	users.services.find_by_identifier FindByIdentifierFunc: user by email or phone.
//	users.services.set_password       SetPasswordFunc: replace a password, return the user.
//	users.services.issue_session      IssueSessionFunc: record a login and set the cookie.
//	users.login_links                 map[string]any of html fragment names (value: the name)
//	                                  rendered under the login form, sorted by key.
//
// The guard values have the type func(*core.App, http.Handler) http.Handler. The service
// values are the unnamed func types named by FindByIdentifierFunc and friends. Consumers
// assert those unnamed types, so they need no import of this package for behavior.
func installBus(app *core.App) {
	app.SetItem(RequireAuth, "users", "guards", "auth")
	app.SetItem(OptionalAuth, "users", "guards", "optional_auth")
	app.SetItem(currentRoleService(app), "users", "current_role")
	app.SetItem(currentUserService(app), "users", "current_user")
	app.SetItem(findByIdentifierService(app), "users", "services", "find_by_identifier")
	app.SetItem(setPasswordService(app), "users", "services", "set_password")
	app.SetItem(issueSessionService(app), "users", "services", "issue_session")
	app.SetItem(&map[string]any{}, "users", "login_links")
}

// loginLinkFragments returns the html fragment names other plugins registered
// under users.login_links, sorted by key.
func loginLinkFragments(app *core.App) []string {
	links, ok := app.GetItem[*map[string]any]("users", "login_links")
	if !ok || links == nil {
		return nil
	}
	keys := make([]string, 0, len(*links))
	for key := range *links {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		if name, ok := (*links)[key].(string); ok && name != "" {
			names = append(names, name)
		}
	}
	return names
}

// currentRoleService returns a function reporting the effective role for ctx. ok is false without a session.
func currentRoleService(app *core.App) func(context.Context) (string, bool, bool) {
	return func(ctx context.Context) (role string, superuser bool, ok bool) {
		session, ok := sessionFrom(ctx)
		if !ok {
			return "", false, false
		}
		role = session.Effective.Role
		return role, IsSuperuser(app, role), true
	}
}

// currentUserService returns a function reporting the effective user's ID, role, and superuser flag for ctx.
// ok is false without a session. Consumers assert the unnamed func type.
func currentUserService(app *core.App) func(context.Context) (int64, string, bool, bool) {
	return func(ctx context.Context) (id int64, role string, superuser bool, ok bool) {
		session, ok := sessionFrom(ctx)
		if !ok {
			return 0, "", false, false
		}
		return session.Effective.ID, session.Effective.Role, IsSuperuser(app, session.Effective.Role), true
	}
}
