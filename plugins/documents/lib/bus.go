// Package lib implements the lariv.documents plugin: document, template, tag,
// revision, and preference storage; sandboxed Lua evaluation and Markdown-to-HTML
// export; Unix-style per-item access control; extension hooks; service functions;
// embedded web components; HTML fragments; and HTTP routes.
package lib

// Bus keys used by lariv.documents:
//
// Reads:
//
//	db.pg                          *pgxpool.Pool, set by lariv.pgdb
//	config.documents               *Config, optional Lua cache settings (defaults seeded by Install if absent)
//	migrations                     *migration.Registry, set by lariv.migration
//	routes                         *map[string]core.AppGetter[http_server.Route], set by lariv.http_server (via httplib)
//	html_frags                     *map[string]http_server.HTMLFrag, set by lariv.http_server (via httplib)
//	web_components                 web component registry, set by lariv.web_components
//	users.guards.auth              func(*core.App, http.Handler) http.Handler, set by lariv.users
//	users.current_user             func(context.Context) (int64, string, bool, bool), set by lariv.users
//	route_keys.users.select        resolved via httplib.Path(app, "users", "select") for the owner picker
//	dashboard.apps                 *map[string]any, set by lariv.dashboard
//
// Writes:
//
//	config.documents                      *Config, seeded with default Lua cache settings by Install if absent
//	documents.default_html_template       string, optional default HTML template override (SetDefaultHTMLTemplate)
//	documents.lua_env_patches             *map[string]any of LuaEnvPatchFunc, seeded empty in Provide
//	documents.lua_tooltip_patches         *map[string]any of LuaTooltipPatchFunc, seeded empty in Provide
//	documents.text_template_patches       *map[string]any of TextTemplatePatchFunc, seeded empty in Provide
//	documents.html_template_patches       *map[string]any of HTMLTemplatePatchFunc, seeded empty in Provide
//	documents.detail_addons               *map[string]any of detailAddonEntry, seeded empty in Provide
//	documents.template_detail_addons      *map[string]any of detailAddonEntry, seeded empty in Provide
//	documents.template_defaults_patches   *map[string]any of templateDefaultsPatchEntry, seeded empty in Provide
//	documents.services.*                  19 typed service functions registered in installServices (see services.go)
//	models.documents.document             *pgdb.Model for documents.documents
//	models.documents.document_tag         *pgdb.Model for documents.document_tags
//	models.documents.document_template    *pgdb.Model for documents.document_templates
//	models.documents.preferences          *pgdb.Model for documents.document_preferences
//	models.documents.document_revision    *pgdb.Model for documents.document_revisions
//	dashboard.apps.lariv.documents        dashboard.AppTile for the Documents app (RoleAdmin)
//	html_frags                            "lariv.documents.document", "lariv.documents.nav", "lariv.documents.body"
//	web_components                        7 custom elements (lariv-document-*) registered in Install
//	route_keys.documents.*                50 base routes plus _partial/_nav variants mounted via httplib.Mount
