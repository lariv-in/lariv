package lib

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

var (
	// ErrNotFound is returned when a requested DBRoute does not exist.
	ErrNotFound = errors.New("route not found")
	// ErrDuplicatePath is returned when inserting or updating a DBRoute with an existing path.
	ErrDuplicatePath = errors.New("route path already exists")
)

const (
	defaultRoutesPageSize = 50
	maxRoutesPageSize     = 200
)

// ValidationError is returned for invalid user input such as malformed Lucene search syntax.
type ValidationError struct {
	Message string
}

// Error returns the validation failure message.
func (e ValidationError) Error() string {
	return e.Message
}

// ListRoutesFilter controls querying, sorting, and pagination of DBRoute rows.
type ListRoutesFilter struct {
	Query    string
	Sort     string
	Page     int
	PageSize int
	// EnabledColumns limits selected columns to keys set true; an empty map selects all columns.
	EnabledColumns map[string]bool
}

// ListRoutesResult is one page of DBRoute rows plus pagination metadata.
type ListRoutesResult struct {
	Routes []DBRoute
	Total  int64
	Page   int
	Pages  int
	Sort   string
}

// NormalizeRouteSort maps an incoming sort parameter to one of the supported canonical sort specs.
func NormalizeRouteSort(raw string) string {
	switch strings.TrimSpace(raw) {
	case "Path DESC":
		return "Path DESC"
	case "Theme ASC", "Theme":
		return "Theme ASC"
	case "Theme DESC":
		return "Theme DESC"
	case "IsActive ASC", "IsActive":
		return "IsActive ASC"
	case "IsActive DESC":
		return "IsActive DESC"
	case "UpdatedAt ASC", "UpdatedAt":
		return "UpdatedAt ASC"
	case "UpdatedAt DESC":
		return "UpdatedAt DESC"
	case "CreatedAt ASC", "CreatedAt":
		return "CreatedAt ASC"
	case "CreatedAt DESC":
		return "CreatedAt DESC"
	case "Type ASC", "RouteType ASC", "Type":
		return "Type ASC"
	case "Type DESC", "RouteType DESC":
		return "Type DESC"
	default:
		return "Path ASC"
	}
}

func routeSortColumnAndDir(sort string) (string, pgdb.Direction) {
	switch NormalizeRouteSort(sort) {
	case "Path DESC":
		return "path", pgdb.Desc
	case "Theme ASC":
		return "theme", pgdb.Asc
	case "Theme DESC":
		return "theme", pgdb.Desc
	case "IsActive ASC":
		return "is_active", pgdb.Asc
	case "IsActive DESC":
		return "is_active", pgdb.Desc
	case "UpdatedAt ASC":
		return "updated_at", pgdb.Asc
	case "UpdatedAt DESC":
		return "updated_at", pgdb.Desc
	case "CreatedAt ASC":
		return "created_at", pgdb.Asc
	case "CreatedAt DESC":
		return "created_at", pgdb.Desc
	case "Type ASC":
		return "route_type", pgdb.Asc
	case "Type DESC":
		return "route_type", pgdb.Desc
	default:
		return "path", pgdb.Asc
	}
}

func routeColumns(m *pgdb.Model) ([]pgdb.ModelField, error) {
	names := []string{"id", "created_at", "updated_at", "path", "page_id", "is_active", "theme", "grapes_project", "route_type", "index_vnode_id", "spa_mode", "pretty_urls"}
	cols := make([]pgdb.ModelField, 0, len(names))
	for _, name := range names {
		f, ok := m.Field(name)
		if !ok || f == nil {
			return nil, fmt.Errorf("website db_route model missing field %q", name)
		}
		cols = append(cols, f)
	}
	return cols, nil
}

func scanRoute(scanner pgx.Row) (DBRoute, error) {
	var r DBRoute
	err := scanner.Scan(
		&r.ID,
		&r.CreatedAt,
		&r.UpdatedAt,
		&r.Path,
		&r.PageID,
		&r.IsActive,
		&r.Theme,
		&r.GrapesProject,
		&r.RouteType,
		&r.IndexVNodeID,
		&r.SPAMode,
		&r.PrettyURLs,
	)
	if r.RouteType == "" {
		r.RouteType = RouteTypePage
	}
	return r, err
}

func filteredRouteQuery(m *pgdb.Model, filter ListRoutesFilter, cols []pgdb.ModelField) (*pgdb.Query, error) {
	q := m.Select(cols...)
	if trimmed := strings.TrimSpace(filter.Query); trimmed != "" {
		expr, err := m.EvaluateLucene(trimmed)
		if err != nil {
			return nil, ValidationError{Message: fmt.Sprintf("invalid search query: %v", err)}
		}
		q = q.Where(expr)
	}
	return q, nil
}

// listRoutes returns a filtered, sorted, paginated slice of DBRoute rows.
func listRoutes(ctx context.Context, app *core.App, filter ListRoutesFilter) (ListRoutesResult, error) {
	pool, err := dbPool(app)
	if err != nil {
		return ListRoutesResult{}, err
	}
	model, err := Model(app)
	if err != nil {
		return ListRoutesResult{}, err
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = defaultRoutesPageSize
	}
	if pageSize > maxRoutesPageSize {
		pageSize = maxRoutesPageSize
	}
	sort := NormalizeRouteSort(filter.Sort)
	idField, ok := model.Field("id")
	if !ok || idField == nil {
		return ListRoutesResult{}, errors.New("website db_route model missing id field")
	}
	countQuery, err := filteredRouteQuery(model, filter, []pgdb.ModelField{idField})
	if err != nil {
		return ListRoutesResult{}, err
	}
	countSQL, countArgs, err := countQuery.SQL()
	if err != nil {
		return ListRoutesResult{}, err
	}
	var total int64
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM ("+countSQL+") AS matched", countArgs...).Scan(&total); err != nil {
		return ListRoutesResult{}, err
	}

	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	page := min(max(filter.Page, 1), pages)

	type routeColBinding struct {
		key   string
		field string
		dest  func(*DBRoute) any
	}
	bindings := []routeColBinding{
		{"path", "path", func(r *DBRoute) any { return &r.Path }},
		{"type", "route_type", func(r *DBRoute) any { return &r.RouteType }},
		{"page", "page_id", func(r *DBRoute) any { return &r.PageID }},
		{"status", "is_active", func(r *DBRoute) any { return &r.IsActive }},
		{"theme", "theme", func(r *DBRoute) any { return &r.Theme }},
		{"updated", "updated_at", func(r *DBRoute) any { return &r.UpdatedAt }},
	}
	cols := []pgdb.ModelField{idField}
	var active []routeColBinding
	for _, b := range bindings {
		if len(filter.EnabledColumns) == 0 || filter.EnabledColumns[b.key] {
			f, ok := model.Field(b.field)
			if !ok || f == nil {
				return ListRoutesResult{}, fmt.Errorf("website db_route model missing field %q", b.field)
			}
			cols = append(cols, f)
			active = append(active, b)
		}
	}
	selectQuery, err := filteredRouteQuery(model, filter, cols)
	if err != nil {
		return ListRoutesResult{}, err
	}
	sortColName, sortDir := routeSortColumnAndDir(sort)
	sortField, ok := model.Field(sortColName)
	if !ok || sortField == nil {
		return ListRoutesResult{}, fmt.Errorf("website db_route model missing sort field %q", sortColName)
	}
	selectQuery = selectQuery.OrderBy(sortField, sortDir)
	if sortColName != "id" {
		selectQuery = selectQuery.OrderBy(idField, pgdb.Asc)
	}
	selectQuery = selectQuery.Limit(pageSize).Offset((page - 1) * pageSize)
	sqlText, args, err := selectQuery.SQL()
	if err != nil {
		return ListRoutesResult{}, err
	}

	rows, err := pool.Query(ctx, sqlText, args...)
	if err != nil {
		return ListRoutesResult{}, err
	}
	defer rows.Close()

	var routes []DBRoute
	for rows.Next() {
		var r DBRoute
		dests := make([]any, 0, 1+len(active))
		dests = append(dests, &r.ID)
		for _, b := range active {
			dests = append(dests, b.dest(&r))
		}
		if err := rows.Scan(dests...); err != nil {
			return ListRoutesResult{}, err
		}
		routes = append(routes, r)
	}
	if err := rows.Err(); err != nil {
		return ListRoutesResult{}, err
	}
	return ListRoutesResult{
		Routes: routes,
		Total:  total,
		Page:   page,
		Pages:  pages,
		Sort:   sort,
	}, nil
}

// listActiveRoutes loads all active DBRoute rows ordered deterministically by ID.
func listActiveRoutes(ctx context.Context, app *core.App) ([]DBRoute, error) {
	pool, err := dbPool(app)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT id, created_at, updated_at, path, page_id, is_active, theme, grapes_project, route_type, index_vnode_id, spa_mode, pretty_urls
		FROM website.db_routes
		WHERE is_active = true
		ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DBRoute
	for rows.Next() {
		r, err := scanRoute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// listAllRoutes returns all DBRoute rows (active and inactive) ordered by path and ID.
func listAllRoutes(ctx context.Context, app *core.App) ([]DBRoute, error) {
	pool, err := dbPool(app)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT id, created_at, updated_at, path, page_id, is_active, theme, grapes_project, route_type, index_vnode_id, spa_mode, pretty_urls
		FROM website.db_routes
		ORDER BY path ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DBRoute
	for rows.Next() {
		r, err := scanRoute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// getRoute loads a single DBRoute by primary key.
func getRoute(ctx context.Context, app *core.App, id int64) (DBRoute, error) {
	pool, err := dbPool(app)
	if err != nil {
		return DBRoute{}, err
	}
	r, err := scanRoute(pool.QueryRow(ctx, `SELECT id, created_at, updated_at, path, page_id, is_active, theme, grapes_project, route_type, index_vnode_id, spa_mode, pretty_urls
		FROM website.db_routes
		WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return DBRoute{}, ErrNotFound
	}
	return r, err
}

// getRouteReferences returns the sorted referenced VNode IDs for a DBRoute.
func getRouteReferences(ctx context.Context, app *core.App, routeID int64) ([]int64, error) {
	pool, err := dbPool(app)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT v_node_id FROM website.route_references WHERE db_route_id = $1 ORDER BY v_node_id ASC`, routeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// getAllRouteReferences loads all route_references grouped by db_route_id.
func getAllRouteReferences(ctx context.Context, app *core.App) (map[int64][]int64, error) {
	pool, err := dbPool(app)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT db_route_id, v_node_id FROM website.route_references ORDER BY db_route_id ASC, v_node_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[int64][]int64{}
	for rows.Next() {
		var routeID, nodeID int64
		if err := rows.Scan(&routeID, &nodeID); err != nil {
			return nil, err
		}
		out[routeID] = append(out[routeID], nodeID)
	}
	return out, rows.Err()
}

// dedupPositiveIDs filters out non-positive IDs and returns the unique remainder sorted ascending.
func dedupPositiveIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// mapUniquePathErr translates PostgreSQL unique_violation (23505) into ErrDuplicatePath.
func mapUniquePathErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrDuplicatePath
	}
	return err
}

// RouteOptions holds route-type and directory-serving settings for createRoute / updateRoute.
type RouteOptions struct {
	RouteType    string
	IndexVNodeID *int64
	SPAMode      bool
	PrettyURLs   bool
}

func defaultRouteOptions() RouteOptions {
	return RouteOptions{
		RouteType:  RouteTypePage,
		PrettyURLs: true,
	}
}

// createRoute inserts a DBRoute and its reference links inside a transaction and updates RouteCache.
func createRoute(ctx context.Context, app *core.App, path string, pageID int64, isActive bool, theme string, refIDs []int64, opts ...RouteOptions) (DBRoute, error) {
	pool, err := dbPool(app)
	if err != nil {
		return DBRoute{}, err
	}
	opt := defaultRouteOptions()
	if len(opts) > 0 {
		opt = opts[0]
		opt.RouteType = NormalizeRouteType(opt.RouteType)
		opt.IndexVNodeID = cleanOptID(opt.IndexVNodeID)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return DBRoute{}, err
	}
	defer tx.Rollback(ctx)

	route, err := scanRoute(tx.QueryRow(ctx, `INSERT INTO website.db_routes (path, page_id, is_active, theme, route_type, index_vnode_id, spa_mode, pretty_urls)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at, path, page_id, is_active, theme, grapes_project, route_type, index_vnode_id, spa_mode, pretty_urls`,
		path, pageID, isActive, theme, opt.RouteType, opt.IndexVNodeID, opt.SPAMode, opt.PrettyURLs))
	if err != nil {
		return DBRoute{}, mapUniquePathErr(err)
	}

	cleanRefs := dedupPositiveIDs(refIDs)
	for _, refID := range cleanRefs {
		if _, err := tx.Exec(ctx, `INSERT INTO website.route_references (db_route_id, v_node_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, route.ID, refID); err != nil {
			return DBRoute{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return DBRoute{}, mapUniquePathErr(err)
	}
	if cache := CacheFromApp(app); cache != nil {
		cache.UpsertRoute(ctx, route, cleanRefs)
	}
	return route, nil
}

// updateRoute updates an existing DBRoute and replaces its reference links, then refreshes RouteCache.
func updateRoute(ctx context.Context, app *core.App, id int64, path string, pageID int64, isActive bool, theme string, refIDs []int64, opts ...RouteOptions) (DBRoute, error) {
	pool, err := dbPool(app)
	if err != nil {
		return DBRoute{}, err
	}
	opt := defaultRouteOptions()
	if len(opts) > 0 {
		opt = opts[0]
		opt.RouteType = NormalizeRouteType(opt.RouteType)
		opt.IndexVNodeID = cleanOptID(opt.IndexVNodeID)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return DBRoute{}, err
	}
	defer tx.Rollback(ctx)

	route, err := scanRoute(tx.QueryRow(ctx, `UPDATE website.db_routes
		SET path = $2, page_id = $3, is_active = $4, theme = $5, route_type = $6, index_vnode_id = $7, spa_mode = $8, pretty_urls = $9, updated_at = now()
		WHERE id = $1
		RETURNING id, created_at, updated_at, path, page_id, is_active, theme, grapes_project, route_type, index_vnode_id, spa_mode, pretty_urls`,
		id, path, pageID, isActive, theme, opt.RouteType, opt.IndexVNodeID, opt.SPAMode, opt.PrettyURLs))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DBRoute{}, ErrNotFound
		}
		return DBRoute{}, mapUniquePathErr(err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM website.route_references WHERE db_route_id = $1`, id); err != nil {
		return DBRoute{}, err
	}
	cleanRefs := dedupPositiveIDs(refIDs)
	for _, refID := range cleanRefs {
		if _, err := tx.Exec(ctx, `INSERT INTO website.route_references (db_route_id, v_node_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, refID); err != nil {
			return DBRoute{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return DBRoute{}, mapUniquePathErr(err)
	}
	if cache := CacheFromApp(app); cache != nil {
		cache.UpsertRoute(ctx, route, cleanRefs)
	}
	return route, nil
}

// updateRouteProject saves the serialized GrapesJS project JSON for a DBRoute and refreshes RouteCache.
func updateRouteProject(ctx context.Context, app *core.App, id int64, projectJSON *string) (DBRoute, error) {
	pool, err := dbPool(app)
	if err != nil {
		return DBRoute{}, err
	}
	route, err := scanRoute(pool.QueryRow(ctx, `UPDATE website.db_routes
		SET grapes_project = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, created_at, updated_at, path, page_id, is_active, theme, grapes_project, route_type, index_vnode_id, spa_mode, pretty_urls`,
		id, projectJSON))
	if errors.Is(err, pgx.ErrNoRows) {
		return DBRoute{}, ErrNotFound
	}
	if err != nil {
		return DBRoute{}, err
	}
	if cache := CacheFromApp(app); cache != nil {
		refs, _ := getRouteReferences(ctx, app, id)
		cache.UpsertRoute(ctx, route, refs)
	}
	return route, nil
}

// updateRouteTheme updates the selected theme for a DBRoute and refreshes RouteCache.
func updateRouteTheme(ctx context.Context, app *core.App, id int64, theme string) (DBRoute, error) {
	pool, err := dbPool(app)
	if err != nil {
		return DBRoute{}, err
	}
	route, err := scanRoute(pool.QueryRow(ctx, `UPDATE website.db_routes
		SET theme = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, created_at, updated_at, path, page_id, is_active, theme, grapes_project, route_type, index_vnode_id, spa_mode, pretty_urls`,
		id, theme))
	if errors.Is(err, pgx.ErrNoRows) {
		return DBRoute{}, ErrNotFound
	}
	if err != nil {
		return DBRoute{}, err
	}
	if cache := CacheFromApp(app); cache != nil {
		refs, _ := getRouteReferences(ctx, app, id)
		cache.UpsertRoute(ctx, route, refs)
	}
	return route, nil
}

// deleteRoute removes a DBRoute (and cascades its references) and evicts it from RouteCache.
func deleteRoute(ctx context.Context, app *core.App, id int64) error {
	pool, err := dbPool(app)
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx, `DELETE FROM website.db_routes WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if cache := CacheFromApp(app); cache != nil {
		cache.DeleteRoute(id)
	}
	return nil
}

// loadPreferences returns the singleton WebsitePreferences row (id = 1), creating it if absent.
func loadPreferences(ctx context.Context, app *core.App) (WebsitePreferences, error) {
	pool, err := dbPool(app)
	if err != nil {
		return WebsitePreferences{}, err
	}
	if _, err := pool.Exec(ctx, `INSERT INTO website.website_preferences (id) VALUES ($1) ON CONFLICT (id) DO NOTHING`, preferencesSingletonID); err != nil {
		return WebsitePreferences{}, err
	}
	var prefs WebsitePreferences
	err = pool.QueryRow(ctx, `SELECT id, created_at, updated_at, custom_theme_css_vnode_id, custom_theme_js_vnode_id
		FROM website.website_preferences
		WHERE id = $1`, preferencesSingletonID).
		Scan(&prefs.ID, &prefs.CreatedAt, &prefs.UpdatedAt, &prefs.CustomThemeCSSVNodeID, &prefs.CustomThemeJSVNodeID)
	return prefs, err
}

// savePreferences updates the singleton WebsitePreferences row and invalidates custom theme cache.
func savePreferences(ctx context.Context, app *core.App, cssID, jsID *int64) (WebsitePreferences, error) {
	pool, err := dbPool(app)
	if err != nil {
		return WebsitePreferences{}, err
	}
	if _, err := pool.Exec(ctx, `INSERT INTO website.website_preferences (id) VALUES ($1) ON CONFLICT (id) DO NOTHING`, preferencesSingletonID); err != nil {
		return WebsitePreferences{}, err
	}
	var prefs WebsitePreferences
	err = pool.QueryRow(ctx, `UPDATE website.website_preferences
		SET custom_theme_css_vnode_id = $2, custom_theme_js_vnode_id = $3, updated_at = now()
		WHERE id = $1
		RETURNING id, created_at, updated_at, custom_theme_css_vnode_id, custom_theme_js_vnode_id`,
		preferencesSingletonID, cleanOptID(cssID), cleanOptID(jsID)).
		Scan(&prefs.ID, &prefs.CreatedAt, &prefs.UpdatedAt, &prefs.CustomThemeCSSVNodeID, &prefs.CustomThemeJSVNodeID)
	if err != nil {
		return WebsitePreferences{}, err
	}
	if cache := CacheFromApp(app); cache != nil {
		cache.InvalidatePreferences()
	}
	return prefs, nil
}

func cleanOptID(id *int64) *int64 {
	if id == nil || *id <= 0 {
		return nil
	}
	v := *id
	return &v
}
