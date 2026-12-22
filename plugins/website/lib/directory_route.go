package lib

import (
	"context"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

var (
	dirParamFileRE = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)(\.(?:html|htm|tmpl))$`)
	dirParamSegRE  = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)$`)
)

type dirPatternSegment struct {
	literal   string
	paramName string
	ext       string // non-empty for final "$<param>.<ext>" segment
	isParam   bool
}

type dirParamPattern struct {
	rel          string
	segments     []dirPatternSegment
	literalCount int
	node         fsLib.NodeInfo
}

type cachedDirTemplate struct {
	mainName string
	baseTmpl *template.Template
	parseErr error
	refIDs   []int64
}

// dirRouteIndex indexes the descendants of a directory route VNode for fast static lookup,
// pretty URL resolution, $<param>.html matching, SPA fallback, and lazy template compilation.
type dirRouteIndex struct {
	rootSlashPath string
	indexNode     *fsLib.NodeInfo
	files         map[string]fsLib.NodeInfo
	dirs          map[string]struct{}
	patterns      []dirParamPattern

	tmplMu sync.RWMutex
	tmpls  map[int64]*cachedDirTemplate
}

type dirMatchResult struct {
	found      bool
	node       fsLib.NodeInfo
	pathParams map[string]string
}

func buildDirRouteIndex(ctx context.Context, app *core.App, route DBRoute, dirNode fsLib.NodeInfo) (*dirRouteIndex, []int64, error) {
	rootSlash := "/" + strings.Trim(strings.TrimSpace(dirNode.SlashPath), "/")
	idx := &dirRouteIndex{
		rootSlashPath: rootSlash,
		files:         map[string]fsLib.NodeInfo{},
		dirs:          map[string]struct{}{},
		tmpls:         map[int64]*cachedDirTemplate{},
	}

	var trackedIDs []int64
	if route.IndexVNodeID != nil && *route.IndexVNodeID > 0 {
		if idxNode, err := fsGetNode(ctx, app, *route.IndexVNodeID); err == nil && !idxNode.IsDirectory {
			cp := idxNode
			idx.indexNode = &cp
			trackedIDs = append(trackedIDs, idxNode.ID)
		}
	}

	descendants, err := fsListDescendants(ctx, app, dirNode.ID)
	if err != nil {
		return nil, trackedIDs, err
	}

	prefix := rootSlash + "/"
	if rootSlash == "/" {
		prefix = "/"
	}
	for _, node := range descendants {
		if node.ID > 0 {
			trackedIDs = append(trackedIDs, node.ID)
		}
		nodeSlash := "/" + strings.Trim(strings.TrimSpace(node.SlashPath), "/")
		rel := strings.TrimPrefix(nodeSlash, prefix)
		rel = strings.Trim(rel, "/")
		if rel == "" {
			continue
		}
		if node.IsDirectory {
			idx.dirs[rel] = struct{}{}
			continue
		}
		if pat, ok := parseDirParamPattern(rel, node); ok {
			idx.patterns = append(idx.patterns, pat)
			continue
		}
		idx.files[rel] = node
	}

	slices.SortFunc(idx.patterns, func(a, b dirParamPattern) int {
		if a.literalCount != b.literalCount {
			return b.literalCount - a.literalCount
		}
		if len(a.segments) != len(b.segments) {
			return len(a.segments) - len(b.segments)
		}
		return strings.Compare(a.rel, b.rel)
	})

	return idx, trackedIDs, nil
}

func parseDirParamPattern(rel string, node fsLib.NodeInfo) (dirParamPattern, bool) {
	parts := strings.Split(rel, "/")
	segs := make([]dirPatternSegment, len(parts))
	hasParam := false
	literalCount := 0
	for i, part := range parts {
		if i == len(parts)-1 {
			if m := dirParamFileRE.FindStringSubmatch(part); m != nil {
				segs[i] = dirPatternSegment{
					paramName: m[1],
					ext:       strings.ToLower(m[2]),
					isParam:   true,
				}
				hasParam = true
				continue
			}
		}
		if m := dirParamSegRE.FindStringSubmatch(part); m != nil {
			segs[i] = dirPatternSegment{
				paramName: m[1],
				isParam:   true,
			}
			hasParam = true
			continue
		}
		segs[i] = dirPatternSegment{literal: part}
		literalCount++
	}
	if !hasParam {
		return dirParamPattern{}, false
	}
	return dirParamPattern{
		rel:          rel,
		segments:     segs,
		literalCount: literalCount,
		node:         node,
	}, true
}

func hasParentTraversal(raw string) bool {
	for seg := range strings.SplitSeq(raw, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func (idx *dirRouteIndex) resolve(relPath string, prettyURLs, spaMode bool) dirMatchResult {
	if idx == nil || hasParentTraversal(relPath) {
		return dirMatchResult{}
	}
	clean := strings.TrimPrefix(path.Clean("/"+relPath), "/")
	if clean == "." {
		clean = ""
	}

	// 1. Exact file match (dynamic $param templates are excluded from idx.files).
	if clean != "" {
		if node, ok := idx.files[clean]; ok {
			return dirMatchResult{found: true, node: node}
		}
	}

	// 2. Directory index: configured index_vnode_id at base path, or index.html in directory.
	if clean == "" {
		if idx.indexNode != nil {
			return dirMatchResult{found: true, node: *idx.indexNode}
		}
		if node, ok := idx.files["index.html"]; ok {
			return dirMatchResult{found: true, node: node}
		}
	} else if _, isDir := idx.dirs[clean]; isDir {
		if node, ok := idx.files[clean+"/index.html"]; ok {
			return dirMatchResult{found: true, node: node}
		}
	}

	// 3. Pretty URL resolution: /about -> about.html or about/index.html.
	if prettyURLs && clean != "" && path.Ext(clean) == "" {
		if node, ok := idx.files[clean+".html"]; ok {
			return dirMatchResult{found: true, node: node}
		}
		if node, ok := idx.files[clean+"/index.html"]; ok {
			return dirMatchResult{found: true, node: node}
		}
	}

	// 4. Dynamic $<param>.html (and optional $<param> directory segment) matching.
	if clean != "" && len(idx.patterns) > 0 {
		reqParts := strings.Split(clean, "/")
		for _, pat := range idx.patterns {
			if params, ok := matchDirPattern(pat, reqParts, prettyURLs); ok {
				return dirMatchResult{
					found:      true,
					node:       pat.node,
					pathParams: params,
				}
			}
		}
	}

	// 5. SPA mode fallback serves the resolved index file for all non-existing paths.
	if spaMode {
		if idx.indexNode != nil {
			return dirMatchResult{found: true, node: *idx.indexNode}
		}
		if node, ok := idx.files["index.html"]; ok {
			return dirMatchResult{found: true, node: node}
		}
	}

	return dirMatchResult{}
}

func matchDirPattern(pat dirParamPattern, reqParts []string, prettyURLs bool) (map[string]string, bool) {
	if len(pat.segments) != len(reqParts) {
		return nil, false
	}
	var params map[string]string
	for i, seg := range pat.segments {
		reqSeg := reqParts[i]
		if !seg.isParam {
			if reqSeg != seg.literal {
				return nil, false
			}
			continue
		}
		rawVal := reqSeg
		if seg.ext != "" {
			if len(rawVal) >= len(seg.ext) && strings.EqualFold(rawVal[len(rawVal)-len(seg.ext):], seg.ext) {
				rawVal = rawVal[:len(rawVal)-len(seg.ext)]
			} else if !prettyURLs {
				return nil, false
			}
		}
		if rawVal == "" {
			return nil, false
		}
		if unescaped, err := url.PathUnescape(rawVal); err == nil {
			rawVal = unescaped
		}
		if params == nil {
			params = make(map[string]string)
		}
		params[seg.paramName] = rawVal
	}
	return params, true
}

func (idx *dirRouteIndex) loadTemplate(ctx context.Context, app *core.App, routeID int64, node fsLib.NodeInfo, explicitRefIDs []int64) *cachedDirTemplate {
	idx.tmplMu.RLock()
	if existing, ok := idx.tmpls[node.ID]; ok {
		idx.tmplMu.RUnlock()
		return existing
	}
	idx.tmplMu.RUnlock()

	mainName, baseTmpl, discoveredRefIDs, err := compileTemplateNode(ctx, app, node, explicitRefIDs)
	compiled := &cachedDirTemplate{
		mainName: mainName,
		baseTmpl: baseTmpl,
		parseErr: err,
		refIDs:   discoveredRefIDs,
	}

	idx.tmplMu.Lock()
	idx.tmpls[node.ID] = compiled
	idx.tmplMu.Unlock()

	if cache := CacheFromApp(app); cache != nil && len(discoveredRefIDs) > 0 {
		cache.linkRouteNodes(routeID, discoveredRefIDs)
	}
	return compiled
}

func isDirTemplateFile(name string) bool {
	return IsEditableHTMLName(name)
}

func dirRelativePath(routeBasePath, reqPath string) string {
	base := NormalizeRoutePath(routeBasePath)
	raw := reqPath
	if raw == "" {
		raw = "/"
	}
	if base == "/" {
		return strings.TrimPrefix(raw, "/")
	}
	if raw == base {
		return ""
	}
	return strings.TrimPrefix(raw, base+"/")
}

func dirPathSegmentCount(normPath string) int {
	trimmed := strings.Trim(normPath, "/")
	if trimmed == "" {
		return 0
	}
	return strings.Count(trimmed, "/") + 1
}

func matchesDirPrefix(base, normReq string) bool {
	if base == "/" {
		return strings.HasPrefix(normReq, "/")
	}
	return normReq == base || strings.HasPrefix(normReq, base+"/")
}

// renderDirectoryRoute resolves relPath inside cr.DirIndex and serves either raw VNode bytes
// (for non-HTML assets or theme == "raw") or an executed html/template with path_params.
func renderDirectoryRoute(ctx context.Context, app *core.App, cr *CachedRoute, relPath string, w http.ResponseWriter, r *http.Request) {
	if cr == nil || cr.ParseErr != nil || cr.DirIndex == nil {
		if cr != nil && cr.ParseErr != nil {
			log.Printf("website: directory route error for %q: %v", cr.Route.Path, cr.ParseErr)
			http.Error(w, "directory route error", http.StatusInternalServerError)
			return
		}
		http.NotFound(w, r)
		return
	}

	match := cr.DirIndex.resolve(relPath, cr.Route.PrettyURLs, cr.Route.SPAMode)
	if !match.found {
		http.NotFound(w, r)
		return
	}

	if strings.TrimSpace(cr.Route.Theme) == RawFileTheme || !isDirTemplateFile(match.node.Name) {
		streamVNodeFile(ctx, app, match.node.ID, w, r)
		return
	}

	compiled := cr.DirIndex.loadTemplate(ctx, app, cr.Route.ID, match.node, cr.ExplicitRefIDs)
	if compiled.parseErr != nil || compiled.baseTmpl == nil {
		if compiled.parseErr != nil {
			log.Printf("website: template parse error for directory route %q (%s): %v", cr.Route.Path, compiled.mainName, compiled.parseErr)
		}
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}

	rendered, err := executeTemplateWithParams(ctx, app, compiled.baseTmpl, compiled.mainName, r, match.pathParams)
	if err != nil {
		log.Printf("website: template render error for directory route %q (%s): %v", cr.Route.Path, compiled.mainName, err)
		http.Error(w, "template render failed", http.StatusInternalServerError)
		return
	}

	cache := CacheFromApp(app)
	if strings.TrimSpace(cr.Route.Theme) != "" {
		if theme, ok := resolveEffectiveTheme(ctx, app, cache, cr.Route.Theme); ok {
			rendered = grapejs.InjectThemeAssets(rendered, cr.Route.Theme, theme)
		}
	}
	rendered = grapejs.InjectDotLottieScript(rendered)
	rendered = grapejs.FixNavbarLogos(rendered)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(rendered))
}
