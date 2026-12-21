package lib

import (
	"context"
	"strconv"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_git/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func isAdmin(app *core.App, ctx context.Context) bool {
	actor, ok := actorFromBus(app, ctx)
	if !ok {
		return false
	}
	return actor.Superuser || usersLib.Allowed(app, AllowAdmin, actor.Role)
}

func installExtensions(app *core.App) {
	rootURL, _ := httplib.Path(app, routeOwner, nameList)
	sidebar := fsLib.SidebarItem{
		Key:     "lariv.filesystem_sync_git",
		Order:   20,
		RootURL: rootURL,
		Root: func(a *core.App, ctx context.Context, currentPath string) templ.Component {
			if !isAdmin(a, ctx) {
				return nil
			}
			href, err := httplib.Path(a, routeOwner, nameList)
			if err != nil {
				return nil
			}
			pathOnly := currentPath
			if idx := len(pathOnly); idx > 0 {
				for i := 0; i < len(pathOnly); i++ {
					if pathOnly[i] == '?' {
						pathOnly = pathOnly[:i]
						break
					}
				}
			}
			return fragments.SidebarLink(href, "Git Sync", pathOnly == href)
		},
		Directory: func(a *core.App, ctx context.Context, directoryID int64, active string) templ.Component {
			if !isAdmin(a, ctx) {
				return nil
			}
			href, err := httplib.Path(a, routeOwner, nameDetail, strconv.FormatInt(directoryID, 10))
			if err != nil {
				return nil
			}
			return fragments.SidebarLink(href, "Git Sync", active == href)
		},
	}
	app.SetItem(sidebar, "filesystem", "sidebar_items", sidebar.Key)

	detail := fsLib.DetailAction{
		Key:   "lariv.filesystem_sync_git",
		Order: 20,
		Render: func(a *core.App, ctx context.Context, n fsLib.Node, canWrite bool) templ.Component {
			if !canWrite || !n.IsDirectory {
				return nil
			}
			pool, err := dbPool(a)
			if err != nil || !gitSyncExists(ctx, pool, n.ID) {
				return nil
			}
			idStr := strconv.FormatInt(n.ID, 10)
			runHref, err := httplib.Path(a, routeOwner, nameRun, idStr)
			if err != nil {
				return nil
			}
			forceHref, err := httplib.Path(a, routeOwner, nameForce, idStr)
			if err != nil {
				return nil
			}
			return fragments.DetailActions(runHref, forceHref)
		},
	}
	app.SetItem(detail, "filesystem", "detail_actions", detail.Key)
}
