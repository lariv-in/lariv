package lib

import (
	"slices"
	"testing"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	inventory "github.com/lariv-in/lariv/plugins/inventory/lib"
	tasks "github.com/lariv-in/lariv/plugins/tasks/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestKDSRolesGrants(t *testing.T) {
	app := &core.App{}
	if err := usersLib.InstallRoleCatalog(app); err != nil {
		t.Fatal(err)
	}
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	tiles := append(append(accountantTiles(), "lariv.finance_creditnotes"), "lariv.logging")
	for _, key := range tiles {
		app.SetItem(dashboard.AppTile{
			Key:         key,
			VerboseName: key,
			Type:        dashboard.PluginTypeApp,
		}, "dashboard", "apps", key)
	}
	if err := usersLib.SetAllowlist(app, companiesBaseline, []string{usersLib.RoleUnassigned, usersLib.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	if err := Install(app); err != nil {
		t.Fatal(err)
	}

	names := map[string]string{}
	for _, role := range usersLib.Roles(app) {
		names[role.Name] = role.Title
	}
	if names[RoleAccountant] != "Accountant" || names[RoleLaserProgrammer] != "Laser Programmer" || names[RoleVMCProgrammer] != "VMC Programmer" {
		t.Fatalf("catalog = %#v", names)
	}

	if !usersLib.Allowed(app, financeinvoices.AllowAccess, RoleAccountant) {
		t.Fatal("accountant cannot open invoices")
	}
	if usersLib.Allowed(app, financeaccounts.AllowPreferences, RoleAccountant) {
		t.Fatal("accountant can open accounting preferences")
	}
	if usersLib.Allowed(app, hr.AllowHrPeopleView, RoleAccountant) {
		t.Fatal("accountant can open HR people")
	}
	if !usersLib.Allowed(app, tasks.AllowMutate, RoleLaserProgrammer) || !usersLib.Allowed(app, tasks.AllowMutate, RoleVMCProgrammer) {
		t.Fatal("programmers cannot change tasks")
	}
	if usersLib.Allowed(app, inventory.AllowView, RoleLaserProgrammer) {
		t.Fatal("laser programmer can open inventory")
	}
	if !usersLib.Allowed(app, companiesBaseline, usersLib.RoleAdmin) || !usersLib.Allowed(app, companiesBaseline, RoleAccountant) {
		t.Fatal("companies baseline was replaced")
	}

	accountant := tileRoles(t, app, tileAccounting)
	if !slices.Contains(accountant, RoleAccountant) || slices.Contains(accountant, RoleLaserProgrammer) {
		t.Fatalf("accounting tiles = %v", accountant)
	}
	for _, key := range programmerTiles() {
		roles := tileRoles(t, app, key)
		if !slices.Contains(roles, RoleAccountant) || !slices.Contains(roles, RoleLaserProgrammer) || !slices.Contains(roles, RoleVMCProgrammer) {
			t.Fatalf("%s roles = %v", key, roles)
		}
	}
	if roles := tileRoles(t, app, "lariv.finance_creditnotes"); len(roles) != 0 {
		t.Fatalf("credit notes tile roles = %v", roles)
	}
}

const companiesBaseline = "companies.access"

func tileRoles(t *testing.T, app *core.App, key string) []string {
	t.Helper()
	tile, ok := app.GetItem[dashboard.AppTile]("dashboard", "apps", key)
	if !ok {
		t.Fatalf("missing tile %s", key)
	}
	return tile.Roles
}
