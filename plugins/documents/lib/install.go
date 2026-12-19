package lib

import (
	_ "embed"
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/lariv-document-print.js
var printButtonSource string

//go:embed js/lariv-document-dirty-form.js
var dirtyFormSource string

//go:embed js/lariv-document-preview-tab.js
var previewTabSource string

//go:embed js/lariv-document-editor-layout.js
var editorLayoutSource string

//go:embed js/lariv-document-template-sync.js
var templateSyncSource string

//go:embed js/lariv-document-info-tooltip.js
var infoTooltipSource string

//go:embed js/lariv-document-content-editor.js
var contentEditorSource string

// Install seeds default config.documents settings (if absent) and registers the
// documents models, services, migrations, seven web components, HTML fragments,
// HTTP routes, and dashboard app tile.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if _, ok := app.GetItem[*Config]("config", BusNamespace); !ok {
		app.SetItem(&Config{
			LuaCacheTTL:        defaultLuaCacheTTL.String(),
			LuaCacheMaxEntries: defaultLuaCacheMaxEntries,
		}, "config", BusNamespace)
	}
	installModels(app)
	installServices(app)
	if err := installMigration(app); err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-document-print-button",
		Source: printButtonSource,
	}); err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-document-dirty-form",
		Source: dirtyFormSource,
	}); err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-document-preview-tab",
		Source: previewTabSource,
	}); err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-document-editor-layout",
		Source: editorLayoutSource,
	}); err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-document-template-sync",
		Source: templateSyncSource,
	}); err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-document-info-tooltip",
		Source: infoTooltipSource,
	}); err != nil {
		return err
	}
	if err := webcomponents.Register(app, webcomponents.Component{
		Tag:    "lariv-document-content-editor",
		Source: contentEditorSource,
	}); err != nil {
		return err
	}
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	return installAppTile(app)
}

// installAppTile exposes Documents in the dashboard launcher for admin users.
func installAppTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.documents",
		VerboseName: "Documents",
		Route:       key,
		Icon:        "file-text",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}, "dashboard", "apps", "lariv.documents")
	return nil
}
