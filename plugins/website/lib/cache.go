package lib

import (
	"context"
	"html/template"
	"path"
	"slices"
	"strings"
	"sync"
	"text/template/parse"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

// CachedRoute stores an active DBRoute along with its pre-parsed template tree,
// optional directory route index, and asset metadata.
type CachedRoute struct {
	Route DBRoute
	// ExplicitRefIDs holds the route_references VNode IDs configured on the route.
	ExplicitRefIDs []int64
	// RefIDs holds all VNode IDs linked for cache invalidation (explicit refs, transitive includes,
	// and for directory routes, the index VNode and all descendants).
	RefIDs   []int64
	PageName string
	// RawFile is true when Theme is RawFileTheme or the page extension is not in templateExts.
	RawFile bool
	// MainName is the root template name (slash path without leading slash, or PageName).
	MainName string
	// BaseTmpl holds the pre-parsed template tree bound to stub funcs; cloned per request.
	BaseTmpl *template.Template
	// DirIndex holds the scanned file/pattern index for RouteTypeDirectory routes.
	DirIndex *dirRouteIndex
	// ParseErr records any VNode read or template parse failure so rendering returns HTTP 500.
	ParseErr error
}

type customThemeCache struct {
	Loaded    bool
	CSSNodeID int64
	JSNodeID  int64
	Theme     *grapejs.Theme
}

// RouteCache caches active DBRoute lookups, pre-parsed html/template trees, a reverse VNode index,
// and custom theme assets on core.App ("website", "route_cache").
type RouteCache struct {
	app    *core.App
	mu     sync.RWMutex
	loaded bool

	byExact      map[string]*CachedRoute
	byLtree      map[string]*CachedRoute
	dirRoutes    []*CachedRoute
	wildcards    []*CachedRoute
	byID         map[int64]*CachedRoute
	nodeToRoutes map[int64]map[int64]struct{}
	customTheme  customThemeCache
}

// NewRouteCache creates an empty RouteCache bound to app.
func NewRouteCache(app *core.App) *RouteCache {
	c := &RouteCache{app: app}
	c.resetLocked()
	return c
}

func (c *RouteCache) resetLocked() {
	c.byExact = map[string]*CachedRoute{}
	c.byLtree = map[string]*CachedRoute{}
	c.dirRoutes = nil
	c.wildcards = nil
	c.byID = map[int64]*CachedRoute{}
	c.nodeToRoutes = map[int64]map[int64]struct{}{}
	c.customTheme = customThemeCache{}
	c.loaded = false
}

// Clear resets the entire cache so the next lookup reloads from DB and filesystem.
func (c *RouteCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetLocked()
}

// InvalidatePreferences clears cached Custom theme assets so the next render reloads from DB/VNodes.
func (c *RouteCache) InvalidatePreferences() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.customTheme = customThemeCache{}
}

// SeedTestRoutes replaces the cache snapshot in memory with synthetic routes (marked loaded).
// Intended for unit tests that run without a PostgreSQL connection.
func (c *RouteCache) SeedTestRoutes(entries ...*CachedRoute) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetLocked()
	c.loaded = true
	for _, entry := range entries {
		if entry != nil {
			c.insertLocked(entry)
		}
	}
}

// Match returns the active CachedRoute matching reqPath using exact, ltree, directory prefix,
// or wildcard resolution.
func (c *RouteCache) Match(ctx context.Context, reqPath string) (*CachedRoute, bool) {
	cr, _, ok := c.MatchRequest(ctx, reqPath)
	return cr, ok
}

// MatchRequest resolves reqPath using precedence: exact page route, ltree page route,
// directory route (longest matching prefix), wildcard page route (ascending ID).
// For directory routes, relPath is the URL suffix below the route base path.
func (c *RouteCache) MatchRequest(ctx context.Context, reqPath string) (*CachedRoute, string, bool) {
	if err := c.ensureLoaded(ctx); err != nil {
		return nil, "", false
	}
	norm := NormalizeRoutePath(reqPath)
	c.mu.RLock()
	defer c.mu.RUnlock()

	if cr, ok := c.byExact[norm]; ok {
		return cr, "", true
	}
	if !strings.Contains(norm, "*") && ValidLtreePath(norm) {
		if cr, ok := c.byLtree[PathToLtree(norm)]; ok {
			return cr, "", true
		}
	}
	for _, cr := range c.dirRoutes {
		base := NormalizeRoutePath(cr.Route.Path)
		if matchesDirPrefix(base, norm) {
			return cr, dirRelativePath(base, reqPath), true
		}
	}
	for _, cr := range c.wildcards {
		if MatchWildcard(cr.Route.Path, norm) {
			return cr, "", true
		}
	}
	return nil, "", false
}

// GetCached returns a cached route entry by ID without hitting DB if already loaded.
func (c *RouteCache) GetCached(id int64) (*CachedRoute, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	cr, ok := c.byID[id]
	return cr, ok
}

// ResolveCustomTheme loads and caches the Custom theme CSS/JS from WebsitePreferences.
func (c *RouteCache) ResolveCustomTheme(ctx context.Context) (*grapejs.Theme, bool) {
	c.mu.RLock()
	if c.customTheme.Loaded {
		t := c.customTheme.Theme
		c.mu.RUnlock()
		return t, t != nil
	}
	c.mu.RUnlock()

	if c.app == nil {
		return nil, false
	}
	prefs, err := loadPreferences(ctx, c.app)
	if err != nil {
		return nil, false
	}
	cssText := loadCustomThemeText(ctx, c.app, prefs.CustomThemeCSSVNodeID)
	jsText := loadCustomThemeText(ctx, c.app, prefs.CustomThemeJSVNodeID)
	theme := &grapejs.Theme{
		Label: "Custom",
		CSS:   cssText,
		JS:    jsText,
	}

	c.mu.Lock()
	var cssID, jsID int64
	if prefs.CustomThemeCSSVNodeID != nil {
		cssID = *prefs.CustomThemeCSSVNodeID
	}
	if prefs.CustomThemeJSVNodeID != nil {
		jsID = *prefs.CustomThemeJSVNodeID
	}
	c.customTheme = customThemeCache{
		Loaded:    true,
		CSSNodeID: cssID,
		JSNodeID:  jsID,
		Theme:     theme,
	}
	c.mu.Unlock()
	return theme, true
}

// UpsertRoute compiles a single DBRoute and updates its slots inside the loaded cache.
// If the route is inactive or cache is not yet loaded, it handles eviction cleanly.
func (c *RouteCache) UpsertRoute(ctx context.Context, route DBRoute, refIDs []int64) {
	if !route.IsActive {
		c.DeleteRoute(route.ID)
		return
	}
	entry := c.compileRoute(ctx, route, refIDs)

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded {
		return
	}
	c.removeLocked(route.ID)
	if entry != nil {
		c.insertLocked(entry)
	}
}

// DeleteRoute evicts routeID from every lookup index and reverse node map.
func (c *RouteCache) DeleteRoute(routeID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded {
		return
	}
	c.removeLocked(routeID)
}

// ReloadRoute reloads a single route and its references from the DB and updates RouteCache.
// If no Postgres pool is configured (such as DB-less unit tests), it recompiles any existing
// cached route slot from filesystem services.
func (c *RouteCache) ReloadRoute(ctx context.Context, routeID int64) error {
	if c.app == nil {
		return nil
	}
	if _, err := dbPool(c.app); err != nil {
		c.mu.RLock()
		existing, ok := c.byID[routeID]
		c.mu.RUnlock()
		if ok && existing != nil {
			c.UpsertRoute(ctx, existing.Route, existing.ExplicitRefIDs)
		}
		return nil
	}
	route, err := getRoute(ctx, c.app, routeID)
	if err != nil {
		if err == ErrNotFound {
			c.DeleteRoute(routeID)
			return nil
		}
		return err
	}
	refs, err := getRouteReferences(ctx, c.app, routeID)
	if err != nil {
		return err
	}
	c.UpsertRoute(ctx, route, refs)
	return nil
}

// ReloadAll reloads all active routes, references, and invalidates cached preferences.
func (c *RouteCache) ReloadAll(ctx context.Context) error {
	if c.app == nil {
		return nil
	}
	routes, err := listActiveRoutes(ctx, c.app)
	if err != nil {
		return err
	}
	refsByRoute, err := getAllRouteReferences(ctx, c.app)
	if err != nil {
		return err
	}
	compiled := make([]*CachedRoute, 0, len(routes))
	for _, route := range routes {
		if cr := c.compileRoute(ctx, route, refsByRoute[route.ID]); cr != nil {
			compiled = append(compiled, cr)
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetLocked()
	c.loaded = true
	for _, entry := range compiled {
		c.insertLocked(entry)
	}
	return nil
}

// HandleNodeChange reacts to filesystem.on_change events by reloading only the routes or custom
// theme assets referencing the changed VNode, or reloading everything when ev.Subtree is true.
func (c *RouteCache) HandleNodeChange(ctx context.Context, ev fsLib.NodeChangeEvent) {
	c.mu.RLock()
	if !c.loaded {
		c.mu.RUnlock()
		return
	}
	if ev.Subtree || ev.NodeID <= 0 {
		c.mu.RUnlock()
		_ = c.ReloadAll(ctx)
		return
	}
	if c.customTheme.Loaded && (ev.NodeID == c.customTheme.CSSNodeID || ev.NodeID == c.customTheme.JSNodeID) {
		c.mu.RUnlock()
		c.InvalidatePreferences()
	} else {
		c.mu.RUnlock()
	}

	c.mu.RLock()
	var routeIDs []int64
	if set, ok := c.nodeToRoutes[ev.NodeID]; ok {
		for id := range set {
			routeIDs = append(routeIDs, id)
		}
	}
	type dirRoot struct {
		routeID int64
		root    string
	}
	var dirRoots []dirRoot
	if len(routeIDs) == 0 && len(c.dirRoutes) > 0 {
		dirRoots = make([]dirRoot, 0, len(c.dirRoutes))
		for _, dr := range c.dirRoutes {
			if dr.DirIndex != nil {
				dirRoots = append(dirRoots, dirRoot{routeID: dr.Route.ID, root: dr.DirIndex.rootSlashPath})
			}
		}
	}
	c.mu.RUnlock()

	// Newly created files inside a directory route emit Subtree: false with a node ID not yet in
	// nodeToRoutes; check whether the node sits under any active directory route root.
	if len(dirRoots) > 0 && c.app != nil {
		if node, err := fsGetNode(ctx, c.app, ev.NodeID); err == nil {
			nodeSlash := "/" + strings.Trim(strings.TrimSpace(node.SlashPath), "/")
			for _, dr := range dirRoots {
				if dr.root == "/" || nodeSlash == dr.root || strings.HasPrefix(nodeSlash, dr.root+"/") {
					routeIDs = append(routeIDs, dr.routeID)
				}
			}
		}
	}

	for _, id := range routeIDs {
		_ = c.ReloadRoute(ctx, id)
	}
}

func (c *RouteCache) ensureLoaded(ctx context.Context) error {
	c.mu.RLock()
	loaded := c.loaded
	c.mu.RUnlock()
	if loaded {
		return nil
	}
	return c.ReloadAll(ctx)
}

func (c *RouteCache) linkRouteNodes(routeID int64, nodeIDs []int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.byID[routeID]
	if !ok || entry == nil {
		return
	}
	for _, nid := range nodeIDs {
		if nid <= 0 {
			continue
		}
		if !slices.Contains(entry.RefIDs, nid) {
			entry.RefIDs = append(entry.RefIDs, nid)
		}
		c.linkNodeLocked(nid, routeID)
	}
}

func (c *RouteCache) insertLocked(entry *CachedRoute) {
	route := entry.Route
	c.byID[route.ID] = entry
	norm := NormalizeRoutePath(route.Path)

	if NormalizeRouteType(route.RouteType) == RouteTypeDirectory {
		c.dirRoutes = append(c.dirRoutes, entry)
		slices.SortFunc(c.dirRoutes, func(a, b *CachedRoute) int {
			na := NormalizeRoutePath(a.Route.Path)
			nb := NormalizeRoutePath(b.Route.Path)
			sa := dirPathSegmentCount(na)
			sb := dirPathSegmentCount(nb)
			if sa != sb {
				return sb - sa
			}
			if len(na) != len(nb) {
				return len(nb) - len(na)
			}
			if a.Route.ID < b.Route.ID {
				return -1
			}
			if a.Route.ID > b.Route.ID {
				return 1
			}
			return 0
		})
	} else if strings.ContainsAny(norm, "*{") {
		c.wildcards = append(c.wildcards, entry)
		slices.SortFunc(c.wildcards, func(a, b *CachedRoute) int {
			if a.Route.ID < b.Route.ID {
				return -1
			}
			if a.Route.ID > b.Route.ID {
				return 1
			}
			return 0
		})
	} else {
		c.byExact[norm] = entry
		if ValidLtreePath(norm) {
			c.byLtree[PathToLtree(norm)] = entry
		}
	}

	c.linkNodeLocked(route.PageID, route.ID)
	if route.IndexVNodeID != nil && *route.IndexVNodeID > 0 {
		c.linkNodeLocked(*route.IndexVNodeID, route.ID)
	}
	for _, refID := range entry.RefIDs {
		c.linkNodeLocked(refID, route.ID)
	}
}

func (c *RouteCache) removeLocked(routeID int64) {
	old, ok := c.byID[routeID]
	if !ok {
		return
	}
	delete(c.byID, routeID)

	norm := NormalizeRoutePath(old.Route.Path)
	if existing, ok := c.byExact[norm]; ok && existing.Route.ID == routeID {
		delete(c.byExact, norm)
	}
	if ValidLtreePath(norm) {
		lt := PathToLtree(norm)
		if existing, ok := c.byLtree[lt]; ok && existing.Route.ID == routeID {
			delete(c.byLtree, lt)
		}
	}
	c.dirRoutes = slices.DeleteFunc(c.dirRoutes, func(item *CachedRoute) bool {
		return item.Route.ID == routeID
	})
	c.wildcards = slices.DeleteFunc(c.wildcards, func(item *CachedRoute) bool {
		return item.Route.ID == routeID
	})

	c.unlinkNodeLocked(old.Route.PageID, routeID)
	if old.Route.IndexVNodeID != nil && *old.Route.IndexVNodeID > 0 {
		c.unlinkNodeLocked(*old.Route.IndexVNodeID, routeID)
	}
	for _, refID := range old.RefIDs {
		c.unlinkNodeLocked(refID, routeID)
	}
}

func (c *RouteCache) linkNodeLocked(nodeID, routeID int64) {
	if nodeID <= 0 {
		return
	}
	set, ok := c.nodeToRoutes[nodeID]
	if !ok {
		set = map[int64]struct{}{}
		c.nodeToRoutes[nodeID] = set
	}
	set[routeID] = struct{}{}
}

func (c *RouteCache) unlinkNodeLocked(nodeID, routeID int64) {
	if set, ok := c.nodeToRoutes[nodeID]; ok {
		delete(set, routeID)
		if len(set) == 0 {
			delete(c.nodeToRoutes, nodeID)
		}
	}
}

// compileRoute reads the page VNode and linked reference partials, rewrites legacy
// `{% include %}` directives, and iteratively resolves up to 16 passes of transitive
// `{{ template "..." . }}` invocations against explicit refs and VFS candidate paths.
// Discovered VFS includes are appended to entry.RefIDs so future filesystem mutations
// invalidate this route.
func (c *RouteCache) compileRoute(ctx context.Context, route DBRoute, refIDs []int64) *CachedRoute {
	route.RouteType = NormalizeRouteType(route.RouteType)
	entry := &CachedRoute{
		Route:          route,
		ExplicitRefIDs: slices.Clone(refIDs),
		RefIDs:         slices.Clone(refIDs),
	}
	if c.app == nil {
		return entry
	}
	pageNode, err := fsGetNode(ctx, c.app, route.PageID)
	if err != nil {
		entry.ParseErr = err
		return entry
	}
	if route.RouteType == RouteTypeDirectory {
		if !pageNode.IsDirectory {
			return entry
		}
		entry.PageName = pageNode.Name
		dirIdx, trackedIDs, err := buildDirRouteIndex(ctx, c.app, route, pageNode)
		if err != nil {
			entry.ParseErr = err
			return entry
		}
		entry.DirIndex = dirIdx
		for _, id := range trackedIDs {
			if id > 0 && !slices.Contains(entry.RefIDs, id) {
				entry.RefIDs = append(entry.RefIDs, id)
			}
		}
		return entry
	}
	if pageNode.IsDirectory {
		entry.ParseErr = err
		return entry
	}
	entry.PageName = pageNode.Name
	if strings.TrimSpace(route.Theme) == RawFileTheme || !isTemplateExt(pageNode.Name) {
		entry.RawFile = true
		return entry
	}

	mainName, rootTmpl, discoveredIDs, err := compileTemplateNode(ctx, c.app, pageNode, refIDs)
	entry.MainName = mainName
	if err != nil {
		entry.ParseErr = err
		return entry
	}
	for _, id := range discoveredIDs {
		if id > 0 && !slices.Contains(entry.RefIDs, id) {
			entry.RefIDs = append(entry.RefIDs, id)
		}
	}
	entry.BaseTmpl = rootTmpl
	return entry
}

// compileTemplateNode reads pageNode and its explicit reference partials, rewrites legacy
// `{% include %}` directives, and resolves up to 16 passes of transitive VFS includes.
// Returns the root template name, compiled tree, and any newly discovered VFS include node IDs.
func compileTemplateNode(ctx context.Context, app *core.App, pageNode fsLib.NodeInfo, refIDs []int64) (string, *template.Template, []int64, error) {
	mainName := strings.TrimPrefix(strings.TrimSpace(pageNode.SlashPath), "/")
	if mainName == "" {
		mainName = pageNode.Name
	}

	pageSrc, err := readVNodeText(ctx, app, pageNode.ID)
	if err != nil {
		return mainName, nil, nil, err
	}

	rootTmpl := template.New(mainName).Funcs(templateStubFuncs(extraTemplateFuncs(app)))
	type refTemplate struct {
		id   int64
		rel  string
		base string
		src  string
	}
	var refs []refTemplate
	for _, refID := range refIDs {
		refNode, err := fsGetNode(ctx, app, refID)
		if err != nil || refNode.IsDirectory {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimSpace(refNode.SlashPath), "/")
		if rel == "" {
			rel = strings.TrimSpace(refNode.Name)
		}
		if rel == "" || rel == mainName {
			continue
		}
		refSrc, err := readVNodeText(ctx, app, refNode.ID)
		if err != nil {
			continue
		}
		rewrittenRef := rewriteLegacyIncludes(refSrc)
		if _, err := rootTmpl.New(rel).Parse(rewrittenRef); err != nil {
			return mainName, nil, nil, err
		}
		refs = append(refs, refTemplate{
			id:   refNode.ID,
			rel:  rel,
			base: path.Base(rel),
			src:  rewrittenRef,
		})
	}

	if _, err := rootTmpl.Parse(rewriteLegacyIncludes(pageSrc)); err != nil {
		return mainName, nil, nil, err
	}

	matchRef := func(target string) (refTemplate, bool) {
		clean := strings.TrimPrefix(strings.TrimSpace(target), "/")
		if clean == "" {
			return refTemplate{}, false
		}
		for _, r := range refs {
			if r.rel == clean {
				return r, true
			}
		}
		var suffixMatch refTemplate
		suffixCount := 0
		for _, r := range refs {
			if strings.HasSuffix(r.rel, "/"+clean) || strings.HasSuffix(clean, "/"+r.rel) {
				suffixMatch = r
				suffixCount++
			}
		}
		if suffixCount == 1 {
			return suffixMatch, true
		}
		targetBase := path.Base(clean)
		var baseMatch refTemplate
		baseCount := 0
		for _, r := range refs {
			if r.base == targetBase {
				baseMatch = r
				baseCount++
			}
		}
		if baseCount == 1 {
			return baseMatch, true
		}
		return refTemplate{}, false
	}

	var discovered []int64
	for range 16 {
		invoked := collectTemplateInvocations(rootTmpl)
		resolvedAny := false
		for _, target := range invoked {
			if rootTmpl.Lookup(target) != nil {
				continue
			}
			if ref, ok := matchRef(target); ok {
				if _, err := rootTmpl.New(target).Parse(ref.src); err != nil {
					return mainName, nil, discovered, err
				}
				resolvedAny = true
				continue
			}
			if nodeID, incSrc, ok := resolveVFSInclude(ctx, app, pageNode.SlashPath, target); ok {
				rewrittenInc := rewriteLegacyIncludes(incSrc)
				if _, err := rootTmpl.New(target).Parse(rewrittenInc); err != nil {
					return mainName, nil, discovered, err
				}
				if !slices.Contains(discovered, nodeID) {
					discovered = append(discovered, nodeID)
				}
				resolvedAny = true
			}
		}
		if !resolvedAny {
			break
		}
	}

	return mainName, rootTmpl, discovered, nil
}

func collectTemplateInvocations(root *template.Template) []string {
	if root == nil {
		return nil
	}
	seen := map[string]struct{}{}
	var names []string
	var walk func(n parse.Node)
	walk = func(n parse.Node) {
		if n == nil {
			return
		}
		switch node := n.(type) {
		case *parse.ListNode:
			if node == nil {
				return
			}
			for _, child := range node.Nodes {
				walk(child)
			}
		case *parse.IfNode:
			if node == nil {
				return
			}
			walk(node.List)
			walk(node.ElseList)
		case *parse.RangeNode:
			if node == nil {
				return
			}
			walk(node.List)
			walk(node.ElseList)
		case *parse.WithNode:
			if node == nil {
				return
			}
			walk(node.List)
			walk(node.ElseList)
		case *parse.TemplateNode:
			if node == nil || node.Name == "" {
				return
			}
			if _, ok := seen[node.Name]; !ok {
				seen[node.Name] = struct{}{}
				names = append(names, node.Name)
			}
		}
	}
	for _, t := range root.Templates() {
		if t != nil && t.Tree != nil && t.Tree.Root != nil {
			walk(t.Tree.Root)
		}
	}
	return names
}

// resolveVFSInclude looks up a template include target across the VFS in priority order:
// root-relative target, page directory, page directory basename, parent directory,
// parent directory basename, and root basename (skipping the page itself).
func resolveVFSInclude(ctx context.Context, app *core.App, pageSlashPath, target string) (int64, string, bool) {
	clean := strings.TrimPrefix(strings.TrimSpace(target), "/")
	if app == nil || clean == "" {
		return 0, "", false
	}
	pageClean := "/" + strings.TrimPrefix(strings.TrimSpace(pageSlashPath), "/")
	pageDir := path.Dir(pageClean)
	parentDir := path.Dir(pageDir)
	base := path.Base(clean)

	rawCandidates := []string{
		"/" + clean,
		path.Join(pageDir, clean),
		path.Join(pageDir, base),
		path.Join(parentDir, clean),
		path.Join(parentDir, base),
		"/" + base,
	}
	seen := map[string]struct{}{}
	for _, cand := range rawCandidates {
		cand = path.Clean(cand)
		if cand == "" || cand == "/" || cand == "." || cand == pageClean {
			continue
		}
		if !strings.HasPrefix(cand, "/") {
			cand = "/" + cand
		}
		if _, ok := seen[cand]; ok {
			continue
		}
		seen[cand] = struct{}{}
		node, err := fsGetByPath(ctx, app, cand)
		if err != nil || node.IsDirectory || node.ID <= 0 {
			continue
		}
		src, err := readVNodeText(ctx, app, node.ID)
		if err != nil {
			continue
		}
		return node.ID, src, true
	}
	return 0, "", false
}

// rewriteLegacyIncludes translates standalone `{% include "path" %}` lines into `{{ template "path" . }}`
// so templates imported from lariv-rs continue working under Go html/template.
func rewriteLegacyIncludes(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "{%") {
			continue
		}
		if target, ok := ParseIncludeLine(trimmed); ok {
			lines[i] = `{{ template "` + target + `" . }}`
			changed = true
		}
	}
	if !changed {
		return src
	}
	return strings.Join(lines, "\n")
}
