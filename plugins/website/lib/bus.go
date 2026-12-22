// Package lib implements the lariv.website plugin: database-backed public URL
// routing over filesystem HTML/template VNodes, an in-memory RouteCache with
// reverse VNode invalidation, custom template helpers, GrapesJS visual builder
// integration, website preferences, typed bus services, HTML fragments, and
// dashboard administration routes.
//
// Cross-plugin imports are restricted to types and constants only; all runtime
// calls cross core.App bus contracts:
//
// Consumed:
//
//	db.pg                               *pgxpool.Pool, set by lariv.pgdb.
//	routes                              route registry, set by lariv.http_server.
//	html_frags                          HTML fragment registry, set by lariv.http_server.
//	web_components                      component registry, set by lariv.web_components.
//	migrations                          *migration.Registry, set by lariv.migration.
//	config.website                      *WebsiteConfig pointer bound to [website] config.
//	dashboard.apps                      launchpad tile map, set by lariv.dashboard.
//	models.filesystem.node              *pgdb.Model for filesystem.filesystem_nodes (Lucene join).
//	filesystem.services.get_node        fsLib.GetNodeFunc
//	filesystem.services.get_by_path     fsLib.GetNodeByPathFunc
//	filesystem.services.open_node       fsLib.OpenNodeFunc
//	filesystem.services.replace_content  fsLib.ReplaceContentFunc
//	filesystem.services.create_file_at   fsLib.CreateFileAtFunc
//	filesystem.services.list_descendants fsLib.ListDescendantsFunc
//	filesystem.on_change                 map[string]any of fsLib.OnNodeChangeFunc.
//	users.guards.auth                   RequireAuth middleware.
//	users.guards.optional_auth          OptionalAuth middleware.
//	users.current_user                  currentUserFunc returning (id, role, superuser, ok).
//	grapejs.{blocks,components,traits,themes} GrapesJS builder registries.
//	pwa.services.{document_title,manifest_path,favicon_path,apple_head,pwa_head} optional chrome funcs.
//	app.{document_title,manifest_path,favicon_path} optional fallback chrome strings.
//	route_keys.{dashboard.launchpad,users.login,filesystem.{node,file_select,file_selected,upload}} reverse lookups.
//
// Published:
//
//	routes                              public dynamic routes (/, /{path...}, /media/{id}) and
//	                                    /dashboard/website* admin/builder routes.
//	html_frags                          "lariv.website.document", "lariv.website.nav",
//	                                    "lariv.website.body", "lariv.website.builder_document".
//	web_components                      "lariv-website-page-source".
//	dashboard.apps["lariv.website"]     Website launchpad tile (Admin / Superuser).
//	migrations["website"]               schema migrations v1-v2 (db_routes, route_references, website_preferences).
//	models.website.db_route             *pgdb.Model for website.db_routes.
//	models.website.website_preferences  *pgdb.Model for website.website_preferences.
//	config.website                      *WebsiteConfig defaults for [website].
//	filesystem.on_change["lariv.website"] cache invalidation hook on VNode mutations.
//	website.allowed_roles               []string of role names allowed on /dashboard/website*.
//	website.route_cache                 *RouteCache caching active routes, parsed templates, and custom theme assets.
//	website.template_funcs              *map[string]any of extra html/template.FuncMap entries contributed by plugins.
//	website.services.{create_route,update_route,get_route,search_routes,delete_route} typed route CRUD funcs.
package lib

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Bus namespace, key names, and ownership identifier used across lariv.website.
const (
	busNamespace     = "website"
	busAllowedRoles  = "allowed_roles"
	busRouteCache    = "route_cache"
	busTemplateFuncs = "template_funcs"

	pluginOwner = "lariv.website"
)

type currentUserFunc = func(context.Context) (int64, string, bool, bool)
type guardMiddleware = func(*core.App, http.Handler) http.Handler

func dbPool(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found in the app bus; is lariv.pgdb installed?")
	}
	return pool, nil
}

// SeedExtensions initializes the website extension maps on the bus during Provide.
func SeedExtensions(app *core.App) {
	app.SetItem(&map[string]any{}, busNamespace, busTemplateFuncs)
}

// SetAllowedRoles sets the role names permitted to access /dashboard/website* admin routes.
// Superusers always have access.
func SetAllowedRoles(app *core.App, roles []string) {
	app.SetItem(slices.Clone(roles), busNamespace, busAllowedRoles)
}

// AllowedRoles returns the role names permitted to access /dashboard/website* admin routes.
func AllowedRoles(app *core.App) []string {
	roles, ok := app.GetItem[[]string](busNamespace, busAllowedRoles)
	if !ok {
		return nil
	}
	return roles
}

func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

func userCanAccessAdmin(app *core.App, actor usersLib.Actor) bool {
	return actor.Superuser || slices.Contains(AllowedRoles(app), actor.Role)
}

func authGuard(app *core.App) guardMiddleware {
	mw, ok := app.GetItem[guardMiddleware]("users", "guards", "auth")
	if !ok || mw == nil {
		return func(_ *core.App, next http.Handler) http.Handler {
			return next
		}
	}
	return mw
}

func optionalAuthGuard(app *core.App) guardMiddleware {
	mw, ok := app.GetItem[guardMiddleware]("users", "guards", "optional_auth")
	if !ok || mw == nil {
		return func(_ *core.App, next http.Handler) http.Handler {
			return next
		}
	}
	return mw
}

// requireAdmin chains RequireAuth and verifies that the signed-in user holds a role in
// website.allowed_roles (or is a superuser).
func requireAdmin(app *core.App, next http.Handler) http.Handler {
	checked := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := actorFromBus(app, r.Context())
		if !ok || !userCanAccessAdmin(app, actor) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
	return authGuard(app)(app, checked)
}

// fsGetNode invokes filesystem.services.get_node.
func fsGetNode(ctx context.Context, app *core.App, id int64) (fsLib.NodeInfo, error) {
	fn, ok := app.GetItem[fsLib.GetNodeFunc]("filesystem", "services", "get_node")
	if !ok || fn == nil {
		return fsLib.NodeInfo{}, errors.New("filesystem.services.get_node not found")
	}
	info, found, err := fn(ctx, id)
	if err != nil {
		return fsLib.NodeInfo{}, err
	}
	if !found {
		return fsLib.NodeInfo{}, errors.New("filesystem node not found")
	}
	return info, nil
}

// fsGetByPath invokes filesystem.services.get_by_path.
func fsGetByPath(ctx context.Context, app *core.App, slashPath string) (fsLib.NodeInfo, error) {
	fn, ok := app.GetItem[fsLib.GetNodeByPathFunc]("filesystem", "services", "get_by_path")
	if !ok || fn == nil {
		return fsLib.NodeInfo{}, errors.New("filesystem.services.get_by_path not found")
	}
	info, found, err := fn(ctx, slashPath)
	if err != nil {
		return fsLib.NodeInfo{}, err
	}
	if !found {
		return fsLib.NodeInfo{}, errors.New("filesystem node not found")
	}
	return info, nil
}

// fsOpenNode invokes filesystem.services.open_node.
func fsOpenNode(ctx context.Context, app *core.App, id int64) (fsLib.NodeInfo, io.ReadCloser, error) {
	fn, ok := app.GetItem[fsLib.OpenNodeFunc]("filesystem", "services", "open_node")
	if !ok || fn == nil {
		return fsLib.NodeInfo{}, nil, errors.New("filesystem.services.open_node not found")
	}
	rc, info, _, err := fn(ctx, id)
	return info, rc, err
}

// fsReplaceContent invokes filesystem.services.replace_content.
func fsReplaceContent(ctx context.Context, app *core.App, id int64, r io.Reader) error {
	fn, ok := app.GetItem[fsLib.ReplaceContentFunc]("filesystem", "services", "replace_content")
	if !ok || fn == nil {
		return errors.New("filesystem.services.replace_content not found")
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return fn(ctx, id, data)
}

// fsCreateFileAt invokes filesystem.services.create_file_at.
func fsCreateFileAt(ctx context.Context, app *core.App, pathSegs []string, filename string, r io.Reader) (fsLib.NodeInfo, error) {
	fn, ok := app.GetItem[fsLib.CreateFileAtFunc]("filesystem", "services", "create_file_at")
	if !ok || fn == nil {
		return fsLib.NodeInfo{}, errors.New("filesystem.services.create_file_at not found")
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return fsLib.NodeInfo{}, err
	}
	return fn(ctx, pathSegs, filename, data, nil, nil)
}

// fsListDescendants invokes filesystem.services.list_descendants.
func fsListDescendants(ctx context.Context, app *core.App, folderID int64) ([]fsLib.NodeInfo, error) {
	fn, ok := app.GetItem[fsLib.ListDescendantsFunc]("filesystem", "services", "list_descendants")
	if !ok || fn == nil {
		return nil, errors.New("filesystem.services.list_descendants not found")
	}
	return fn(ctx, folderID)
}

// installFSChangeHook registers website's RouteCache invalidation listener on filesystem.on_change.
func installFSChangeHook(app *core.App) {
	var hook fsLib.OnNodeChangeFunc = func(ctx context.Context, ev fsLib.NodeChangeEvent) {
		if cache := CacheFromApp(app); cache != nil {
			cache.HandleNodeChange(ctx, ev)
		}
	}
	app.SetItem(hook, "filesystem", "on_change", pluginOwner)
}

// CacheFromApp returns the RouteCache registered at website.route_cache.
func CacheFromApp(app *core.App) *RouteCache {
	if app == nil {
		return nil
	}
	c, ok := app.GetItem[*RouteCache](busNamespace, busRouteCache)
	if !ok {
		return nil
	}
	return c
}
