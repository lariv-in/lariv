package lib

import (
	"context"

	"fmt"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// AppTileKey is the dashboard tile key.
const AppTileKey = "p_hr"

// Install wires models, migrations, services, fragments, routes, extensions, and tile.
func Install(app *core.App) error {
	installModels(app)
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	installAllowlists(app)
	installBaseExtensions(app)
	installAppTile(app)
	return nil
}

func installModels(app *core.App) {
	// People-hub models registered for Lucene search; schema-qualified.
	setModel(app, "employee", "hr", "hr_employees", "name")
	setModel(app, "applicant", "hr", "hr_applicants", "name")
	setModel(app, "ex_employee", "hr", "hr_ex_employees", "name")
	setModel(app, "holiday", "hr", "hr_holidays", "title")
	setModel(app, "attendance", "hr", "hr_attendances", "")
	setModel(app, "leave_application", "hr", "hr_leave_applications", "reason")
	setModel(app, "overtime_application", "hr", "hr_overtime_applications", "reason")
}

func setModel(app *core.App, name, schema, table, search string) {
	m := newModel(schema, table, search)
	if name == "employee" {
		m = employeeModel()
	}
	app.SetItem(m, "models", Namespace, name)
}

func installAllowlists(app *core.App) {
	_ = usersLib.SetAllowlist(app, AllowHrHome, []string{})
	_ = usersLib.SetAllowlist(app, AllowHrPeopleView, []string{})
	_ = usersLib.SetAllowlist(app, AllowEmployeeMutate, []string{})
	_ = usersLib.SetAllowlist(app, AllowExEmployeeMutate, []string{})
	_ = usersLib.SetAllowlist(app, AllowHrPrefsAdmin, []string{})
}

func installBaseExtensions(app *core.App) {
	peopleHref := routePath(app, namePeople)
	RegisterSidebarItem(app, SidebarItem{Key: "people", Section: "people", Label: "People", URL: peopleHref, Order: 10, Icon: "users", Allow: AllowHrPeopleView})
	RegisterSidebarItem(app, SidebarItem{
		Key: "preferences", Section: "preferences", Label: "Preferences", URL: routePath(app, namePrefs), Order: 1000, Icon: "settings",
		Allow: AllowHrPrefsAdmin, VisibleFor: func(app *core.App, ctx context.Context) bool { return !SelfService(app, ctx) },
	})
	RegisterEmployeeDetailLink(app, EmployeeDetailLink{Key: "detail", Title: "Detail", Order: 0, URL: func(app *core.App, ctx context.Context, id int64) (string, error) {
		return httplib.Path(app, routeOwner, nameEmpDetail, fmt.Sprint(id))
	}})
}

func installAppTile(app *core.App) {
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || apps == nil {
		return
	}
	key, err := httplib.Key(app, routeOwner, nameHrHome)
	if err != nil {
		key = routePath(app, nameHrHome)
	}
	(*apps)[AppTileKey] = dashboard.AppTile{
		Key:         AppTileKey,
		VerboseName: "HR",
		Route:       key,
		Icon:        "users-group",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{},
	}
}
