package lib

import (
	"context"
	"sort"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

// SidebarItem is an addon entry in the filesystem sidebars. Root renders on the root sidebar,
// and Directory renders beside each folder. RootURL, when set, is a path the entry owns, so a
// longer match wins the active state over the built-in links.
type SidebarItem struct {
	Key     string
	Order   uint16
	RootURL string
	Root    func(app *core.App, ctx context.Context, currentPath string) templ.Component
	// Directory renders for one folder. active is the current request path.
	Directory func(app *core.App, ctx context.Context, directoryID int64, active string) templ.Component
}

// DetailAction is an addon button in the header of a node's detail page. Render gets the
// node and whether the viewer can change it, and may return nil when the action does not apply.
type DetailAction struct {
	Key    string
	Order  uint16
	Render func(app *core.App, ctx context.Context, n Node, canWrite bool) templ.Component
}

// NodeChangeEvent describes a committed filesystem mutation. Subtree is true when multiple
// descendants or arbitrary nodes may have changed (folder rename/move/delete, bulk, or archive).
type NodeChangeEvent struct {
	NodeID  int64
	Subtree bool
}

// OnNodeChangeFunc is the unnamed function type published in filesystem.on_change.
type OnNodeChangeFunc = func(ctx context.Context, ev NodeChangeEvent)

// SeedExtensions creates the empty collections. Provide calls it before any Register phase runs.
func SeedExtensions(app *core.App) {
	app.SetItem(&map[string]any{}, busNamespace, busSidebarItems)
	app.SetItem(&map[string]any{}, busNamespace, busDetailActs)
	app.SetItem(&map[string]any{}, busNamespace, busOnChange)
}

// notifyNodeChange invokes every OnNodeChangeFunc registered under filesystem.on_change
// in deterministic key order.
func notifyNodeChange(app *core.App, ctx context.Context, ev NodeChangeEvent) {
	coll, ok := app.GetItem[*map[string]any](busNamespace, busOnChange)
	if !ok || coll == nil || len(*coll) == 0 {
		return
	}
	keys := make([]string, 0, len(*coll))
	for k := range *coll {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if fn, ok := (*coll)[k].(OnNodeChangeFunc); ok && fn != nil {
			fn(ctx, ev)
		}
	}
}

// SidebarItems returns the registered sidebar entries, sorted by Order and then Key.
func SidebarItems(app *core.App) []SidebarItem {
	items := collect[SidebarItem](app, busSidebarItems)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Order != items[j].Order {
			return items[i].Order < items[j].Order
		}
		return items[i].Key < items[j].Key
	})
	return items
}

// DetailActions returns the registered detail actions, sorted by Order and then Key.
func DetailActions(app *core.App) []DetailAction {
	items := collect[DetailAction](app, busDetailActs)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Order != items[j].Order {
			return items[i].Order < items[j].Order
		}
		return items[i].Key < items[j].Key
	})
	return items
}

// RootURLs returns the paths that sidebar entries own, for the active-state check.
func RootURLs(app *core.App) []string {
	var urls []string
	for _, item := range SidebarItems(app) {
		if item.RootURL != "" {
			urls = append(urls, item.RootURL)
		}
	}
	return urls
}

// collect reads every entry of type T from the collection. Entries of another type are skipped.
func collect[T any](app *core.App, collection string) []T {
	coll, ok := app.GetItem[*map[string]any](busNamespace, collection)
	if !ok || coll == nil {
		return nil
	}
	out := make([]T, 0, len(*coll))
	for _, value := range *coll {
		if item, ok := value.(T); ok {
			out = append(out, item)
		}
	}
	return out
}
