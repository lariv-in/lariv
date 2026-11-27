package lib

import (
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers config defaults, models, bus services, tools, script_env bindings,
// schema migrations, routes, launchpad tile, and HTML fragments.
func Install(app *core.App) error {
	app.SetItem(defaultConfig(), "config", "llm_assistant")
	app.SetItem(NewTurnHub(), busNamespace, busTurnHub)
	app.SetItem(RegisterToolFunc(func(def ToolDefinition) { RegisterTool(app, def) }), busNamespace, "services", "register_tool")
	app.SetItem(RegisterHITLFunc(func(b HITLBinding) { RegisterHITL(app, b) }), busNamespace, "services", "register_hitl")

	installModels(app)
	installBuiltinTools(app)
	installScriptBindings(app)

	if err := installMigration(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installTile(app); err != nil {
		return err
	}
	if err := installTopbarButton(app); err != nil {
		return err
	}
	return installFragments(app)
}

func installTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameHistory)
	if err != nil {
		return err
	}
	tile := dashboard.AppTile{
		Key:         "lariv.llm_assistant",
		VerboseName: "Assistant",
		Route:       key,
		Icon:        "sparkles",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}
	app.SetItem(tile, "dashboard", "apps", tile.Key)
	return nil
}
