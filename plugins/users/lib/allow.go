package lib

import (
	"errors"
	"slices"
	"sort"
	"sync"

	"github.com/lariv-in/lariv/core"
)

type allowlists struct {
	mu     sync.Mutex
	byName map[string][]string
}

func installAllowlists(app *core.App) {
	lists := &allowlists{byName: map[string][]string{}}
	for _, name := range []string{nameList, nameNew, nameUser, nameUserEdit, nameSelect} {
		lists.byName[name] = []string{}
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

// AllowSelect is the user-picker allowlist (GET /users/select). An empty list is superuser only.
const AllowSelect = "select"

// SetAllowlist replaces the role names allowed to call the route named name.
// An empty list means only a superuser is allowed. Superuser always passes.
func SetAllowlist(app *core.App, name string, roles []string) error {
	if name == "" {
		return errors.New("allowlist name is empty")
	}
	lists := ensureAllowlists(app)
	lists.mu.Lock()
	lists.byName[name] = slices.Clone(roles)
	lists.mu.Unlock()
	return nil
}

// GrantAllowlist appends role to the allowlist named name. A role already on the list is left as it is.
func GrantAllowlist(app *core.App, name, role string) error {
	if name == "" {
		return errors.New("allowlist name is empty")
	}
	if role == "" {
		return errors.New("role name is empty")
	}
	lists := ensureAllowlists(app)
	lists.mu.Lock()
	defer lists.mu.Unlock()
	roles := lists.byName[name]
	if slices.Contains(roles, role) {
		return nil
	}
	lists.byName[name] = append(slices.Clone(roles), role)
	return nil
}

// ensureAllowlists returns the app's allowlist store, lazily creating it so
// callers can configure allowlists before Install runs.
func ensureAllowlists(app *core.App) *allowlists {
	if lists, err := allowlistsFrom(app); err == nil {
		return lists
	}
	lists := &allowlists{byName: map[string][]string{}}
	app.SetItem(lists, "users", "allowlists")
	return lists
}

// Allowed reports whether role may call the route named name. A superuser always may.
// A missing or empty list allows only a superuser.
func Allowed(app *core.App, name, role string) bool {
	if IsSuperuser(app, role) {
		return true
	}
	lists, err := allowlistsFrom(app)
	if err != nil {
		return false
	}
	lists.mu.Lock()
	defer lists.mu.Unlock()
	return slices.Contains(lists.byName[name], role)
}

// DetailLink is an extra sidebar entry on a user detail page. URL resolves the link's href for a
// user id, usually from a route name with userHref.
type DetailLink struct {
	Key   string // Unique deduplication key; duplicate keys are ignored by AppendDetailLink.
	Title string
	URL   func(app *core.App, id int64) (string, error)
	Order uint16 // Ascending sort order; ties break alphabetically by Title.
}

type detailLinks struct {
	mu    sync.Mutex
	items []DetailLink
}

func installDetailLinks(app *core.App) error {
	app.SetItem(&detailLinks{}, "users", "detail_links")
	links := []DetailLink{
		{Key: "detail", Title: "Detail", Order: 0, URL: userHref},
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
