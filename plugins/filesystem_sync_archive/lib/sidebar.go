package lib

import (
	"context"
	"strconv"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_archive/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// installSidebar adds the "Sync archive" modal trigger to filesystem.sidebar_items at Order 10.
func installSidebar(app *core.App) {
	item := fsLib.SidebarItem{
		Key:   "lariv.filesystem_sync_archive",
		Order: 10,
		Root: func(a *core.App, ctx context.Context, _ string) templ.Component {
			return sidebarEntryFor(a, ctx, 0)
		},
		Directory: func(a *core.App, ctx context.Context, directoryID int64, _ string) templ.Component {
			return sidebarEntryFor(a, ctx, directoryID)
		},
	}
	app.SetItem(item, "filesystem", "sidebar_items", item.Key)
}

// sidebarEntryFor returns nil when the caller is unauthenticated or lacks create permission in folderID.
func sidebarEntryFor(app *core.App, ctx context.Context, folderID int64) templ.Component {
	actor, ok := actorFromBus(app, ctx)
	if !ok {
		return nil
	}
	authFn, err := authorizeCreateInFromBus(app)
	if err != nil {
		return nil
	}
	allowed, err := authFn(ctx, folderID, actor)
	if err != nil || !allowed {
		return nil
	}
	href, err := formRoute(app, folderID)
	if err != nil {
		return nil
	}
	return fragments.SidebarModalEntry(href, "Sync archive")
}

func formRoute(app *core.App, parentID int64) (string, error) {
	if parentID <= 0 {
		return httplib.Path(app, routeOwner, nameForm)
	}
	return httplib.Path(app, routeOwner, nameFormIn, strconv.FormatInt(parentID, 10))
}
