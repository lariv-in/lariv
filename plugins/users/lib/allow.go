package lib

import (
	"errors"
	"slices"
	"sort"
	"sync"

	"github.com/lariv-in/lariv/core"
)

type allowlists struct {
	mu    sync.Mutex
	paths map[string][]string
}

func installAllowlists(app *core.App) {
	lists := &allowlists{paths: map[string][]string{}}
	for _, path := range []string{pathUsers, pathNew, pathUser, pathEdit, pathSelect} {
		lists.paths[path] = []string{}
	}
	app.SetItem(lists, "users", "allowlists")
}

func allowlistsFrom(app *core.App) (*allowlists, error) {
	lists, ok := app.GetItem[*allowlists]("users", "allowlists")
	if !ok || lists == nil {
		return nil, errors.New("user allowlists not found")
	}
	return lists, nil
}

// SetAllowlist replaces the role names allowed to call path.
// An empty list means only a superuser is allowed. Superuser always passes.
func SetAllowlist(app *core.App, path string, roles []string) error {
	if path == "" {
		return errors.New("allowlist path is empty")
	}
	lists, err := allowlistsFrom(app)
	if err != nil {
		return err
	}
	lists.mu.Lock()
	lists.paths[path] = slices.Clone(roles)
	lists.mu.Unlock()
	return nil
}

// Allowed reports whether role may call path. A superuser always may.
// A missing or empty list allows only a superuser.
func Allowed(app *core.App, path, role string) bool {
	if IsSuperuser(role) {
		return true
	}
	lists, err := allowlistsFrom(app)
	if err != nil {
		return false
	}
	lists.mu.Lock()
	defer lists.mu.Unlock()
	return slices.Contains(lists.paths[path], role)
}

// DetailLink is an extra sidebar entry on a user detail page.
type DetailLink struct {
	Key   string
	Title string
	URL   func(int64) string
	Order uint16
}

type detailLinks struct {
	mu    sync.Mutex
	items []DetailLink
}

func installDetailLinks(app *core.App) error {
	app.SetItem(&detailLinks{}, "users", "detail_links")
	links := []DetailLink{
		{Key: "detail", Title: "Detail", Order: 0, URL: func(id int64) string { return userPath(id, "") }},
	}
	for _, link := range links {
		if err := AppendDetailLink(app, link); err != nil {
			return err
		}
	}
	return nil
}

func detailLinksFrom(app *core.App) (*detailLinks, error) {
	links, ok := app.GetItem[*detailLinks]("users", "detail_links")
	if !ok || links == nil {
		return nil, errors.New("user detail links not found")
	}
	return links, nil
}

// AppendDetailLink adds a sidebar link. A duplicate key is left unchanged.
func AppendDetailLink(app *core.App, link DetailLink) error {
	if link.Key == "" || link.URL == nil {
		return errors.New("detail link needs a key and a url")
	}
	links, err := detailLinksFrom(app)
	if err != nil {
		return err
	}
	links.mu.Lock()
	defer links.mu.Unlock()
	for _, existing := range links.items {
		if existing.Key == link.Key {
			return nil
		}
	}
	links.items = append(links.items, link)
	return nil
}

func sortedDetailLinks(app *core.App) []DetailLink {
	links, err := detailLinksFrom(app)
	if err != nil {
		return nil
	}
	links.mu.Lock()
	items := slices.Clone(links.items)
	links.mu.Unlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].Order != items[j].Order {
			return items[i].Order < items[j].Order
		}
		return items[i].Title < items[j].Title
	})
	return items
}
