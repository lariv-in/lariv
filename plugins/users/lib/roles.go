package lib

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/lariv-in/lariv/core"
)

// Built-in role names registered by InstallRoleCatalog.
const (
	// RoleSuperuser grants full access to every allowlist and administration tool.
	RoleSuperuser = "superuser"
	// RoleUnassigned is the default role assigned to newly created users.
	RoleUnassigned = "unassigned"
	// RoleAdmin is the built-in administrator role for shared operational tools.
	RoleAdmin = "admin"
)

// Role is a catalog entry. Postgres stores only Name on the user row.
type Role struct {
	Name        string
	Title       string
	Description string
	IsSuperuser bool // When true, the role bypasses all route allowlists and impersonation targets.
}

type catalog struct {
	mu    sync.Mutex
	roles []Role
}

// InstallRoleCatalog initializes the role catalog on app with the built-in roles.
func InstallRoleCatalog(app *core.App) error {
	app.SetItem(&catalog{}, "roles", "lariv", "catalog")
	builtins := []Role{
		{Name: RoleSuperuser, Title: "Superuser", Description: "Full access to every app and administration tool.", IsSuperuser: true},
		{Name: RoleUnassigned, Title: "Unassigned", Description: "Default role. Can sign in and manage their own account, and has no access to ERP apps until another role is granted."},
		{Name: RoleAdmin, Title: "Admin", Description: "Administrator with access to shared operational tools."},
	}
	for _, role := range builtins {
		if err := RegisterRole(app, role); err != nil {
			return err
		}
	}
	return nil
}

func catalogFrom(app *core.App) (*catalog, error) {
	if app == nil {
		return nil, errors.New("app is nil")
	}
	cat, ok := app.GetItem[*catalog]("roles", "lariv", "catalog")
	if !ok || cat == nil {
		return nil, errors.New("role catalog not found")
	}
	return cat, nil
}

// RegisterRole appends role. A duplicate name is an error.
func RegisterRole(app *core.App, role Role) error {
	if role.Name == "" {
		return errors.New("role name is empty")
	}
	cat, err := catalogFrom(app)
	if err != nil {
		return err
	}
	cat.mu.Lock()
	defer cat.mu.Unlock()
	for _, existing := range cat.roles {
		if existing.Name == role.Name {
			return fmt.Errorf("role %q is already registered", role.Name)
		}
	}
	cat.roles = append(cat.roles, role)
	return nil
}

// RemoveRole deletes the role named name from the catalog if present.
func RemoveRole(app *core.App, name string) error {
	if name == "" {
		return errors.New("role name is empty")
	}
	cat, err := catalogFrom(app)
	if err != nil {
		return err
	}
	cat.mu.Lock()
	defer cat.mu.Unlock()
	cat.roles = slices.DeleteFunc(cat.roles, func(role Role) bool {
		return role.Name == name
	})
	return nil
}

// Roles returns a copy of the catalog in registration order.
func Roles(app *core.App) []Role {
	cat, err := catalogFrom(app)
	if err != nil {
		return nil
	}
	cat.mu.Lock()
	defer cat.mu.Unlock()
	return slices.Clone(cat.roles)
}

// TitleOf returns the catalog title, or name when the catalog has no such role.
func TitleOf(app *core.App, name string) string {
	for _, role := range Roles(app) {
		if role.Name == name {
			return role.Title
		}
	}
	return name
}

// IsSuperuser reports whether role is marked as a superuser in app's role catalog.
func IsSuperuser(app *core.App, role string) bool {
	if app == nil {
		return false
	}
	for _, r := range Roles(app) {
		if r.Name == role {
			return r.IsSuperuser
		}
	}
	return false
}

func knownRole(app *core.App, name string) error {
	if name == "" {
		return errors.New("choose a role")
	}
	for _, role := range Roles(app) {
		if role.Name == name {
			return nil
		}
	}
	return fmt.Errorf("unknown role %q", name)
}

// assignableRole rejects granting or revoking any superuser role unless actualRole is a superuser.
// Keeping an existing superuser role unchanged is allowed so non-superusers can edit other fields.
func assignableRole(app *core.App, actualRole, requested, current string) error {
	if IsSuperuser(app, actualRole) {
		return nil
	}
	if IsSuperuser(app, requested) && !IsSuperuser(app, current) {
		return errors.New("only a superuser can assign the Superuser role")
	}
	if IsSuperuser(app, current) && requested != current {
		return errors.New("only a superuser can change the Superuser role")
	}
	return nil
}
