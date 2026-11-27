package lib

import (
	"context"
	_ "embed"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/dashboard/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const (
	fragDocument = "lariv.dashboard.document"
	fragNav      = "lariv.dashboard.nav"
	fragApps     = "lariv.dashboard.apps"

	// fragTopbar is users' topbar fragment, referenced by name.
	fragTopbar = "lariv.users.topbar"

	appGridTag = "lariv-app-grid"
)

//go:embed js/lariv-app-grid.js
var appGridSource string

func installAppGrid(app *core.App) error {
	return webcomponents.Register(app, webcomponents.Component{Tag: appGridTag, Source: appGridSource})
}

func installFragments(app *core.App) error {
	items := []struct {
		name string
		frag httplib.HTMLFrag
	}{
		{fragDocument, httplib.HTMLFragFunc(renderDocument)},
		{fragNav, httplib.HTMLFragFunc(renderNav)},
		{fragApps, httplib.HTMLFragFunc(renderApps)},
	}
	for _, item := range items {
		if err := httplib.Register(app, item.name, item.frag); err != nil {
			return err
		}
	}
	return nil
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Page(app, ctx, fragments.PageView{
		Title:      "Lariv",
		TopbarFrag: fragTopbar,
		AppsFrag:   fragApps,
	}))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Nav(app, ctx, fragments.PageView{
		Title:    "Lariv",
		AppsFrag: fragApps,
	}))
}

func renderApps(app *core.App, ctx context.Context) templ.Component {
	roleOf, err := usersRole(app)
	if err != nil {
		return fragments.Fail(err)
	}
	role, superuser, _ := roleOf(ctx)
	tiles, err := visibleApps(app, role, superuser)
	if err != nil {
		return fragments.Fail(err)
	}
	view := fragments.AppsView{}
	for _, tile := range tiles {
		href, err := httplib.PathForKey(app, tile.Route)
		if err != nil {
			return fragments.Fail(err)
		}
		view.Tiles = append(view.Tiles, fragments.Tile{Name: tile.VerboseName, Href: href, Icon: tile.Icon})
	}
	return fragments.Apps(view)
}
