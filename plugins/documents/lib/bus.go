package lib

// Bus keys used by lariv.documents:
//
// Reads:
//
//	db.pg                          *pgxpool.Pool, set by lariv.pgdb
//	migrations                     *migration.Registry, set by lariv.migration
//	routes                         *http_server.Routes, set by lariv.http_server
//	html_frags                     HTML fragment registry, set by lariv.http_server
//	web_components                 web component registry, set by lariv.web_components
//	users.guards.auth              func(*core.App, http.Handler) http.Handler, set by lariv.users
//	users.current_user             func(context.Context) (int64, string, bool, bool), set by lariv.users
//	dashboard.apps                 *map[string]any, set by lariv.dashboard
//
// Writes:
//
//	documents.default_html_template    string, optional default HTML template override
//	documents.lua_env_patches          *map[string]any of LuaEnvPatchFunc, seeded empty in Provide
//	documents.lua_tooltip_patches      *map[string]any of LuaTooltipPatchFunc, seeded empty in Provide
//	documents.text_template_patches    *map[string]any of TextTemplatePatchFunc, seeded empty in Provide
//	documents.html_template_patches    *map[string]any of HTMLTemplatePatchFunc, seeded empty in Provide
//	documents.detail_addons            *map[string]any of DetailAddonFunc, seeded empty in Provide
//	documents.template_detail_addons   *map[string]any of DetailAddonFunc, seeded empty in Provide
//	documents.template_defaults_patches *map[string]any of TemplateDefaultsPatchFunc, seeded empty in Provide
//	models.documents.document          *pgdb.Model for documents.documents
//	models.documents.document_template *pgdb.Model for documents.document_templates
//	models.documents.preferences       *pgdb.Model for documents.document_preferences
//	dashboard.apps.lariv.documents dashboard.AppTile for the Documents app
//	html_frags                     "lariv.documents.document", "lariv.documents.nav", "lariv.documents.body"
