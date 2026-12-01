package lib

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lariv-in/lariv/core"
)

// PluginType says whether a launchpad tile appears on the grid.
type PluginType int

const (
	// PluginTypeApp tiles appear on the grid. The zero value is not an app, so an
	// unset Type stays hidden.
	PluginTypeApp PluginType = iota + 1
	// PluginTypeAddon tiles are hidden from the grid.
	PluginTypeAddon
)

// AppTile is one launchpad tile. An app builds one and stores it on the bus at
// "dashboard", "apps", Key during its Register phase. Route and the values of
// RoleRoutes are routes-map keys such as "GET /crm/leads", never URLs.
type AppTile struct {
	Key         string
	VerboseName string
	Route       string
	Icon        string
	Type        PluginType
	// Roles that may see the tile. Superusers always see it. An empty list is superuser only.
	Roles []string
	// RoleRoutes overrides Route for one role, keyed by role name.
	RoleRoutes map[string]string
}

// appsMap returns the catalog that the provide phase seeded on the bus.
func appsMap(app *core.App) (*map[string]any, error) {
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || apps == nil {
		return nil, errors.New("dashboard apps not found in the app bus; is lariv.dashboard installed?")
	}
	return apps, nil
}

// visibleApps returns the App-type tiles that role may see, sorted by name. Each
// returned tile's Route is the launch route for that role.
func visibleApps(app *core.App, role string, superuser bool) ([]AppTile, error) {
	apps, err := appsMap(app)
	if err != nil {
		return nil, err
	}
	var tiles []AppTile
	for key, value := range *apps {
		tile, ok := value.(AppTile)
		if !ok {
			return nil, fmt.Errorf("dashboard app %q is not an AppTile", key)
		}
		if tile.Type != PluginTypeApp {
			continue
		}
		if !superuser && !slices.Contains(tile.Roles, role) {
			continue
		}
		if route, ok := tile.RoleRoutes[role]; ok {
			tile.Route = route
		}
		tiles = append(tiles, tile)
	}
	slices.SortFunc(tiles, func(a, b AppTile) int {
		return cmp.Or(strings.Compare(a.VerboseName, b.VerboseName), strings.Compare(a.Key, b.Key))
	})
	return tiles, nil
}

// GrantTileRole appends role to the launchpad tile named key. A role already on the tile is left as it is.
func GrantTileRole(app *core.App, key, role string) error {
	if key == "" || role == "" {
		return errors.New("tile key and role are required")
	}
	apps, err := appsMap(app)
	if err != nil {
		return err
	}
	raw, ok := (*apps)[key]
	if !ok {
		return fmt.Errorf("dashboard app %q not found", key)
	}
	tile, ok := raw.(AppTile)
	if !ok {
		return fmt.Errorf("dashboard app %q is not an AppTile", key)
	}
	if slices.Contains(tile.Roles, role) {
		(*apps)[key] = tile
		return nil
	}
	tile.Roles = append(tile.Roles, role)
	(*apps)[key] = tile
	return nil
}
