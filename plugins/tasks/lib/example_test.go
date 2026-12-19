package lib_test

import (
	"errors"
	"fmt"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	taskslib "github.com/lariv-in/lariv/plugins/tasks/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/spf13/cobra"
)

func ExampleGetPlugin() {
	plugin := taskslib.GetPlugin()
	fmt.Println("name:", plugin.Name)
	fmt.Println("version:", plugin.Version)
	fmt.Println("fingerprint:", plugin.Fingerprint)
	fmt.Println("deps:", len(plugin.Dependencies))
	fmt.Println("phase:", taskslib.RegisterPhaseMeta.Name, taskslib.RegisterPhaseMeta.Fingerprint)

	// Output:
	// name: lariv.tasks
	// version: v0.0.1
	// fingerprint: 845d7fba-8407-42af-b1f1-8d6de384af56
	// deps: 11
	// phase: lariv.tasks.register 97ba0650-65a1-4050-bb17-63db6dc7126c
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]*cobra.Command{}, "commands")
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	webcomponents.SeedHeadNodes(app)
	app.SetItem(func(path, source string, order int) error {
		app.SetItem(source, "pwa", "sw_modules", path)
		return nil
	}, "pwa", "services", "register_sw")

	if err := userslib.Install(app); err != nil {
		fmt.Println("users error:", err)
		return
	}
	if err := taskslib.Install(app); err != nil {
		fmt.Println("tasks error:", err)
		return
	}

	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_tasks")
	_, hasTaskModel := app.GetItem[*pgdb.Model]("models", "lariv", "task")
	_, hasSW := app.GetItem[string]("pwa", "sw_modules", "/sw/tasks.js")
	_, hasPushFrag := frags["lariv.tasks.push_head"]

	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
	fmt.Println("routes:", len(routes) > 0, "task model:", hasTaskModel)
	fmt.Println("sw registered:", hasSW, "push head frag:", hasPushFrag)
	fmt.Println("view admin:", userslib.Allowed(app, taskslib.AllowView, userslib.RoleAdmin))
	fmt.Println("view unassigned:", userslib.Allowed(app, taskslib.AllowView, userslib.RoleUnassigned))
	fmt.Println("mutate admin:", userslib.Allowed(app, taskslib.AllowMutate, userslib.RoleAdmin))
	fmt.Println("mutate superuser:", userslib.Allowed(app, taskslib.AllowMutate, userslib.RoleSuperuser))

	// Output:
	// tile: p_tasks Tasks clipboard-list GET /dashboard/tasks
	// routes: true task model: true
	// sw registered: true push head frag: true
	// view admin: true
	// view unassigned: false
	// mutate admin: false
	// mutate superuser: true
}

func ExampleValidationError() {
	var err error = taskslib.ValidationError{Message: "title is required"}
	var verr taskslib.ValidationError
	fmt.Println("validation:", errors.As(err, &verr), verr.Error())

	err = taskslib.NotFoundError{Message: "task not found"}
	var nerr taskslib.NotFoundError
	fmt.Println("not found:", errors.As(err, &nerr), nerr.Error())

	// Output:
	// validation: true title is required
	// not found: true task not found
}

func ExampleTasksConfig() {
	app := &core.App{}
	app.SetItem(&taskslib.TasksConfig{
		VapidPublicKey:  "pub-key",
		VapidPrivateKey: "priv-key",
		VapidSubject:    "mailto:ops@example.com",
	}, "config", "tasks")

	cfg, ok := app.GetItem[*taskslib.TasksConfig]("config", "tasks")
	fmt.Println("ok:", ok, "subject:", cfg.VapidSubject)
	fmt.Println("allowlists:", taskslib.AllowView, taskslib.AllowMutate)

	// Output:
	// ok: true subject: mailto:ops@example.com
	// allowlists: tasks.view tasks.mutate
}

func ExampleRegisterPhase() {
	var phase taskslib.RegisterPhase
	fmt.Println("end err:", phase.End(&core.App{}))

	// Output:
	// end err: <nil>
}
