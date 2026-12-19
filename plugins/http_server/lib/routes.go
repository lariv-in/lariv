package lib

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/lariv-in/lariv/core"
)

// PartialPrefix is the URL prefix for partial HTML fragment endpoints.
const PartialPrefix = "/partials"

// NavPrefix is the URL prefix for partial page-navigation endpoints.
const NavPrefix = "/nav"

// PartialPath returns the dedicated partial endpoint path for a page route.
func PartialPath(path string) string {
	return prefixPath(PartialPrefix, path)
}

// NavPath returns the dedicated page-navigation endpoint path for a page route.
func NavPath(path string) string {
	return prefixPath(NavPrefix, path)
}

func prefixPath(prefix, path string) string {
	if strings.HasPrefix(path, prefix+"/") {
		return path
	}
	if !strings.HasPrefix(path, "/") {
		return prefix + "/" + path
	}
	return prefix + path
}

// IsPartial reports whether r targets a partial fragment endpoint (or is a non-GET request).
func IsPartial(r *http.Request) bool {
	return r.Method != http.MethodGet || strings.HasPrefix(r.URL.Path, PartialPrefix+"/")
}

// IsNav reports whether r targets a page-navigation partial endpoint.
func IsNav(r *http.Request) bool {
	return r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, NavPrefix+"/")
}

// Route describes one HTTP ServeMux registration.
type Route struct {
	Method  string
	Path    string
	Handler http.Handler
}

// String formats the route as a ServeMux pattern and routes-map key ("METHOD /path").
func (r *Route) String() string {
	return fmt.Sprintf("%s %s", r.Method, r.Path)
}

// placeholder matches a {name} segment in a route path, excluding ServeMux's {$} end anchor.
var placeholder = regexp.MustCompile(`\{[^}$][^}]*\}`)

// routeKeysNamespace is the bus branch holding mounted route keys, as route_keys/<owner>/<name>.
// The branch is its own top-level key, so it never shares a path with another plugin's bus data.
const routeKeysNamespace = "route_keys"

// Mount adds a route to the routes map and stores its key on the app bus under (owner, name).
// It returns the key. Call it once per route, in the owner's register code: path is the only
// place a raw path appears. Everything else resolves the route through Key or Path, so no path
// constant needs to exist outside the mount call.
func Mount(app *core.App, owner, name, method, path string, handler func(*core.App) (http.Handler, error)) (string, error) {
	return mountRoute(app, owner, name, method, path, handler, false)
}

// Replace adds or overwrites a route in the routes map and stores its key on the app bus under
// (owner, name). Use it when a plugin intentionally takes over an existing route key such as
// "GET /{$}".
func Replace(app *core.App, owner, name, method, path string, handler func(*core.App) (http.Handler, error)) (string, error) {
	return mountRoute(app, owner, name, method, path, handler, true)
}

func mountRoute(app *core.App, owner, name, method, path string, handler func(*core.App) (http.Handler, error), replace bool) (string, error) {
	routes, ok := app.GetItem[*map[string]core.AppGetter[Route]]("routes")
	if !ok || routes == nil {
		return "", errors.New("routes not found in the app bus; is lariv.http_server installed?")
	}
	route := Route{Method: method, Path: path}
	key := route.String()
	if !replace {
		if _, exists := (*routes)[key]; exists {
			return "", fmt.Errorf("route %s is already registered", key)
		}
	}
	(*routes)[key] = func(a *core.App) (Route, error) {
		h, err := handler(a)
		if err != nil {
			return Route{}, err
		}
		return Route{Method: method, Path: path, Handler: h}, nil
	}
	app.SetItem(key, routeKeysNamespace, owner, name)
	return key, nil
}

// RelocateOwner serves every route that owner mounted under prefix. For example, with prefix
// "/dashboard", "/users/login" is served as "/dashboard/users/login". Each route keeps its key on
// the routes map and the bus. Only the Path it resolves to changes, so Path, Template, PathForKey,
// and the mux all see the new location. Call it after owner has mounted its routes.
func RelocateOwner(app *core.App, owner, prefix string) error {
	routes, ok := app.GetItem[*map[string]core.AppGetter[Route]]("routes")
	if !ok || routes == nil {
		return errors.New("routes not found in the app bus; is lariv.http_server installed?")
	}
	owned, ok := app.GetItem[*map[string]any](routeKeysNamespace, owner)
	if !ok || owned == nil {
		return fmt.Errorf("owner %s has no mounted routes", owner)
	}
	for name, value := range *owned {
		key, ok := value.(string)
		if !ok {
			return fmt.Errorf("route %s.%s has no key", owner, name)
		}
		getter, ok := (*routes)[key]
		if !ok {
			return fmt.Errorf("route %q is not in the routes map", key)
		}
		delete(*routes, key)
		(*routes)[key] = func(a *core.App) (Route, error) {
			route, err := getter(a)
			if err != nil {
				return Route{}, err
			}
			if strings.HasPrefix(route.Path, PartialPrefix+"/") {
				route.Path = PartialPrefix + prefix + strings.TrimPrefix(route.Path, PartialPrefix)
			} else if strings.HasPrefix(route.Path, NavPrefix+"/") {
				route.Path = NavPrefix + prefix + strings.TrimPrefix(route.Path, NavPrefix)
			} else {
				route.Path = prefix + route.Path
			}
			return route, nil
		}
	}
	return nil
}

// Key returns the routes-map key that owner mounted as name.
func Key(app *core.App, owner, name string) (string, error) {
	key, ok := app.GetItem[string](routeKeysNamespace, owner, name)
	if !ok || key == "" {
		return "", fmt.Errorf("route %s.%s is not mounted", owner, name)
	}
	return key, nil
}

// Path resolves owner's route name to its path at request time. Each {placeholder} in the path is
// filled, in order, from values. The count must match.
func Path(app *core.App, owner, name string, values ...string) (string, error) {
	key, err := Key(app, owner, name)
	if err != nil {
		return "", err
	}
	return PathForKey(app, key, values...)
}

// PathForKey resolves a routes-map key such as "GET /users/login" to its path, filling placeholders
// as Path does.
func PathForKey(app *core.App, key string, values ...string) (string, error) {
	template, err := templateForKey(app, key)
	if err != nil {
		return "", err
	}
	return fill(template, values)
}

// Template returns owner's route name as registered, with its {placeholders} still unfilled. Use it
// when the caller fills the placeholders itself, such as a browser that substitutes a name.
func Template(app *core.App, owner, name string) (string, error) {
	key, err := Key(app, owner, name)
	if err != nil {
		return "", err
	}
	return templateForKey(app, key)
}

func templateForKey(app *core.App, key string) (string, error) {
	routes, ok := app.GetItem[*map[string]core.AppGetter[Route]]("routes")
	if !ok || routes == nil {
		return "", errors.New("routes not found in the app bus; is lariv.http_server installed?")
	}
	getter, ok := (*routes)[key]
	if !ok {
		return "", fmt.Errorf("route %q is not in the routes map", key)
	}
	route, err := getter(app)
	if err != nil {
		return "", err
	}
	return route.Path, nil
}

func fill(path string, values []string) (string, error) {
	marks := placeholder.FindAllStringIndex(path, -1)
	if len(marks) != len(values) {
		return "", fmt.Errorf("route %s takes %d values, got %d", path, len(marks), len(values))
	}
	out := path
	for i, mark := range slices.Backward(marks) {
		out = out[:mark[0]] + values[i] + out[mark[1]:]
	}
	return out, nil
}
