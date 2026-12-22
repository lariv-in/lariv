package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const preferencesSingletonID int64 = 1

// RouteType values stored in website.db_routes.route_type.
const (
	RouteTypePage      = "page"
	RouteTypeDirectory = "directory"
)

// NormalizeRouteType maps empty/unknown input to RouteTypePage unless explicitly RouteTypeDirectory.
func NormalizeRouteType(raw string) string {
	if raw == RouteTypeDirectory {
		return RouteTypeDirectory
	}
	return RouteTypePage
}

// DBRoute represents a database-backed URL route mapped to a filesystem HTML/template VNode
// or a filesystem directory VNode.
type DBRoute struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time
	Path      string
	PageID    int64
	IsActive  bool
	// Theme is "" (none), RawFileTheme ("raw"), CustomThemeID ("p_website.custom"),
	// or a registered lariv.grapejs theme ID.
	Theme string
	// GrapesProject holds the serialized GrapesJS project JSON, when saved via the visual builder.
	GrapesProject *string
	// RouteType is RouteTypePage ("page") or RouteTypeDirectory ("directory").
	RouteType string
	// IndexVNodeID optionally points to a file VNode treated as index.html for directory routes.
	IndexVNodeID *int64
	// SPAMode serves the resolved index file for all non-existing paths under a directory route.
	SPAMode bool
	// PrettyURLs resolves extensionless paths under a directory route to <path>.html or <path>/index.html.
	PrettyURLs bool
}

// RouteReference links a DBRoute to a referenced filesystem VNode (e.g. header/footer partial).
type RouteReference struct {
	DBRouteID int64
	VNodeID   int64
}

// WebsitePreferences stores the singleton website customization row (id = 1).
type WebsitePreferences struct {
	ID                    int64
	CreatedAt             time.Time
	UpdatedAt             time.Time
	CustomThemeCSSVNodeID *int64
	CustomThemeJSVNodeID  *int64
}

// Model returns the pgdb Model for website.db_routes stored at models.website.db_route.
func Model(app *core.App) (*pgdb.Model, error) {
	m, ok := app.GetItem[*pgdb.Model]("models", "website", "db_route")
	if !ok || m == nil {
		return nil, errors.New("website db_route model not found")
	}
	return m, nil
}

// PreferencesModel returns the pgdb Model for website.website_preferences stored at models.website.website_preferences.
func PreferencesModel(app *core.App) (*pgdb.Model, error) {
	m, ok := app.GetItem[*pgdb.Model]("models", "website", "website_preferences")
	if !ok || m == nil {
		return nil, errors.New("website website_preferences model not found")
	}
	return m, nil
}

func installModel(app *core.App) {
	id := &pgdb.Field[int64]{Column: "id", HasDef: true}
	createdAt := &pgdb.Field[time.Time]{Column: "created_at", HasDef: true}
	updatedAt := &pgdb.Field[time.Time]{Column: "updated_at", HasDef: true}
	path := &pgdb.Field[string]{Column: "path", Required: true}
	ltreePath := &pgdb.Field[string]{Column: "ltree_path", Expression: "ltree_path::text"}
	pageID := &pgdb.Field[int64]{Column: "page_id", Required: true}
	isActive := &pgdb.Field[bool]{Column: "is_active", HasDef: true}
	theme := &pgdb.Field[string]{Column: "theme", HasDef: true}
	grapesProject := &pgdb.Field[*string]{Column: "grapes_project"}
	routeType := &pgdb.Field[string]{Column: "route_type", HasDef: true}
	indexVNodeID := &pgdb.Field[*int64]{Column: "index_vnode_id"}
	spaMode := &pgdb.Field[bool]{Column: "spa_mode", HasDef: true}
	prettyURLs := &pgdb.Field[bool]{Column: "pretty_urls", HasDef: true}

	if nodeModel, ok := app.GetItem[*pgdb.Model]("models", "filesystem", "node"); ok && nodeModel != nil {
		if nodeIDField, ok := nodeModel.Field("id"); ok && nodeIDField != nil {
			pageID.WithConstraints(pgdb.ManyToOne{
				ConstraintName: "page",
				Remote:         nodeModel,
				RemoteField:    nodeIDField,
			})
			indexVNodeID.WithConstraints(pgdb.ManyToOne{
				ConstraintName: "index_page",
				Remote:         nodeModel,
				RemoteField:    nodeIDField,
			})
		}
	}

	app.SetItem(&pgdb.Model{
		Schema:             "website",
		Table:              "db_routes",
		DefaultSearchField: "path",
		LuceneExclude:      []string{"grapes_project"},
		Fields: []pgdb.ModelField{
			id,
			createdAt,
			updatedAt,
			path,
			ltreePath,
			pageID,
			isActive,
			theme,
			grapesProject,
			routeType,
			indexVNodeID,
			spaMode,
			prettyURLs,
		},
	}, "models", "website", "db_route")

	prefID := &pgdb.Field[int64]{Column: "id", HasDef: true}
	prefCreatedAt := &pgdb.Field[time.Time]{Column: "created_at", HasDef: true}
	prefUpdatedAt := &pgdb.Field[time.Time]{Column: "updated_at", HasDef: true}
	prefCSS := &pgdb.Field[*int64]{Column: "custom_theme_css_vnode_id"}
	prefJS := &pgdb.Field[*int64]{Column: "custom_theme_js_vnode_id"}
	if nodeModel, ok := app.GetItem[*pgdb.Model]("models", "filesystem", "node"); ok && nodeModel != nil {
		if nodeIDField, ok := nodeModel.Field("id"); ok && nodeIDField != nil {
			prefCSS.WithConstraints(pgdb.ManyToOne{
				ConstraintName: "custom_theme_css",
				Remote:         nodeModel,
				RemoteField:    nodeIDField,
			})
			prefJS.WithConstraints(pgdb.ManyToOne{
				ConstraintName: "custom_theme_js",
				Remote:         nodeModel,
				RemoteField:    nodeIDField,
			})
		}
	}

	app.SetItem(&pgdb.Model{
		Schema: "website",
		Table:  "website_preferences",
		Fields: []pgdb.ModelField{
			prefID,
			prefCreatedAt,
			prefUpdatedAt,
			prefCSS,
			prefJS,
		},
	}, "models", "website", "website_preferences")
}
