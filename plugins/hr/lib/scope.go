package lib

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func currentActor(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	get, ok := app.GetItem[CurrentUserFunc]("users", "current_user")
	if !ok || get == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := get(ctx)
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, ok
}

// CurrentActor pulls users.current_user from the bus for ctx.
func CurrentActor(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	return currentActor(app, ctx)
}

// RoleUnassigned re-exports the users role constant. New employee accounts use it and have no ERP access until another role is granted.
const RoleUnassigned = usersLib.RoleUnassigned

// RoleSuperuser re-exports the users role constant.
const RoleSuperuser = usersLib.RoleSuperuser

// IsSuperuser reports whether role is superuser.
func IsSuperuser(app *core.App, role string) bool { return usersLib.IsSuperuser(app, role) }

// Allowed reports whether role may call the named route; superuser always may.
func Allowed(app *core.App, name, role string) bool { return usersLib.Allowed(app, name, role) }

// SetAllowlist replaces roles allowed to call the named route.
func SetAllowlist(app *core.App, name string, roles []string) error {
	return usersLib.SetAllowlist(app, name, roles)
}

// findEmployeeScoped loads an employee enforcing scope.
func findEmployeeScoped(ctx context.Context, pool *pgxpool.Pool, id int64, actor usersLib.Actor) (Employee, bool, error) {
	emp, found, err := getEmployee(ctx, pool, id)
	if err != nil || !found {
		return Employee{}, found, err
	}
	if actor.Superuser || emp.UserID == actor.UserID {
		return emp, true, nil
	}
	return Employee{}, false, nil
}
