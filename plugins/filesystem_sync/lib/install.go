package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
)

// Install publishes the filesystem_sync directory merge service on app.
func Install(app *core.App) error {
	var fn SyncDirectoryFunc = func(ctx context.Context, entries []Entry, opts Options) (Summary, error) {
		return SyncDirectory(ctx, app, entries, opts)
	}
	app.SetItem(fn, busNamespace, busServices, busSyncDir)
	return nil
}
