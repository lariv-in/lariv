package lib

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/lariv-in/lariv/core"
	fssync "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	larivmdbook "github.com/lariv-in/lariv/plugins/lariv_mdbook/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	websiteLib "github.com/lariv-in/lariv/plugins/website/lib"
)

const entryFileName = "__mdbook_entry.html"

// OutcomeKind classifies a Publish result.
type OutcomeKind int

const (
	OutcomePublished OutcomeKind = iota + 1
	OutcomeMissingSource
	OutcomeMissingSummary
)

// PublishOutcome describes the outcome of building and publishing a book.
type PublishOutcome struct {
	Kind     OutcomeKind
	Source   string
	Relative string
	Files    int
	Prefix   string
}

// Publish exports the source directory from filesystem into memory, compiles it with
// the pure-Go lariv_mdbook builder, syncs built files into output_vnode_id via
// filesystem_sync.services.sync_directory (preserving VNode IDs), and reconciles
// website.RawFileTheme ("raw") routes under url_prefix.
func Publish(ctx context.Context, app *core.App, prefs Preferences, actor usersLib.Actor) (PublishOutcome, error) {
	prefix, err := NormalizePrefix(prefs.URLPrefix)
	if err != nil {
		return PublishOutcome{}, err
	}
	getNode, err := fsGetNodeFromBus(app)
	if err != nil {
		return PublishOutcome{}, err
	}
	sourceNode, found, err := getNode(ctx, prefs.SourceVNodeID)
	if err != nil {
		return PublishOutcome{}, err
	}
	if !found {
		return PublishOutcome{Kind: OutcomeMissingSource}, nil
	}
	if !sourceNode.IsDirectory {
		return PublishOutcome{}, fmt.Errorf("mdbook source node %d is not a directory", prefs.SourceVNodeID)
	}
	outputNode, found, err := getNode(ctx, prefs.OutputVNodeID)
	if err != nil {
		return PublishOutcome{}, err
	}
	if !found {
		return PublishOutcome{}, fmt.Errorf("mdbook output directory %d was not found", prefs.OutputVNodeID)
	}
	if !outputNode.IsDirectory {
		return PublishOutcome{}, fmt.Errorf("mdbook output node %d is not a directory", prefs.OutputVNodeID)
	}
	if pathsOverlap(sourceNode.Path, outputNode.Path) {
		return PublishOutcome{}, errors.New("mdbook source and output directories must not overlap")
	}

	sourceFS, err := exportVNodeTree(ctx, app, sourceNode.Path)
	if err != nil {
		return PublishOutcome{}, err
	}
	built, err := larivmdbook.Build(sourceFS, larivmdbook.Options{
		SiteURL: SiteURL(prefix),
	})
	if err != nil {
		var missing *larivmdbook.MissingSummaryError
		if errors.As(err, &missing) {
			return PublishOutcome{
				Kind:     OutcomeMissingSummary,
				Source:   sourceNode.SlashPath,
				Relative: missing.Relative,
			}, nil
		}
		return PublishOutcome{}, err
	}

	hasIndex := false
	files := make([]larivmdbook.File, len(built.Files))
	copy(files, built.Files)
	for _, f := range files {
		if f.Path == "index.html" {
			hasIndex = true
			break
		}
	}
	if !hasIndex {
		return PublishOutcome{}, errors.New("mdbook build did not produce index.html")
	}

	indexURL := BookFileURL(prefix, "index.html")
	needRedirect := indexURL != prefix
	if needRedirect {
		files = append(files, larivmdbook.File{
			Path: entryFileName,
			Data: []byte(EntryRedirectHTML(indexURL)),
		})
	}

	syncDir, err := syncDirFromBus(app)
	if err != nil {
		return PublishOutcome{}, err
	}
	var ownerID *int64
	if actor.UserID > 0 {
		uid := actor.UserID
		ownerID = &uid
	}
	entries := buildSyncTree(files)
	if _, err := syncDir(ctx, entries, fssync.Options{
		ParentID:    outputNode.ID,
		Actor:       actor,
		EnforceAuth: false,
		OwnerID:     ownerID,
	}); err != nil {
		return PublishOutcome{}, fmt.Errorf("sync built mdbook output: %w", err)
	}

	// Map each output relative path to its committed VNode ID.
	getByPath, err := fsGetByPathFromBus(app)
	if err != nil {
		return PublishOutcome{}, err
	}
	desired := make(map[string]int64, len(files))
	outputSlash := strings.TrimRight(outputNode.SlashPath, "/")
	for _, f := range files {
		routePath := BookFileURL(prefix, f.Path)
		if f.Path == entryFileName {
			routePath = prefix
		}
		vnodePath := outputSlash + "/" + strings.TrimLeft(f.Path, "/")
		info, ok, err := getByPath(ctx, vnodePath)
		if err != nil {
			return PublishOutcome{}, fmt.Errorf("lookup built file %q: %w", vnodePath, err)
		}
		if !ok || info.IsDirectory {
			return PublishOutcome{}, fmt.Errorf("built file %q missing after sync", vnodePath)
		}
		desired[routePath] = info.ID
	}

	if err := reconcileRoutes(ctx, app, prefix, desired); err != nil {
		return PublishOutcome{}, err
	}
	publishedCount := len(built.Files)
	log.Printf("mdbook: published files=%d prefix=%s source=%d output=%d", publishedCount, prefix, sourceNode.ID, outputNode.ID)
	return PublishOutcome{
		Kind:   OutcomePublished,
		Files:  publishedCount,
		Prefix: prefix,
	}, nil
}

func pathsOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}

func exportVNodeTree(ctx context.Context, app *core.App, rootLtree string) (fstest.MapFS, error) {
	pool, err := dbPool(app)
	if err != nil {
		return nil, err
	}
	openNode, err := fsOpenNodeFromBus(app)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT id, is_directory
		FROM filesystem.filesystem_nodes
		WHERE path <@ $1::public.ltree AND path <> $1::public.ltree
		ORDER BY path ASC`, rootLtree)
	if err != nil {
		return nil, fmt.Errorf("list mdbook source nodes: %w", err)
	}
	type nodeRow struct {
		id    int64
		isDir bool
	}
	var nodes []nodeRow
	for rows.Next() {
		var r nodeRow
		if err := rows.Scan(&r.id, &r.isDir); err != nil {
			rows.Close()
			return nil, err
		}
		nodes = append(nodes, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	getNode, err := fsGetNodeFromBus(app)
	if err != nil {
		return nil, err
	}
	rootInfo, found, err := getNodeByLtree(ctx, app, rootLtree)
	if err != nil || !found {
		return nil, fmt.Errorf("source root missing: %v", err)
	}
	rootPrefix := strings.TrimRight(rootInfo.SlashPath, "/") + "/"

	fsys := fstest.MapFS{}
	for _, n := range nodes {
		if n.isDir {
			continue
		}
		rc, info, _, err := openNode(ctx, n.id)
		if err != nil {
			return nil, fmt.Errorf("open source node %d: %w", n.id, err)
		}
		data, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read source node %d: %w", n.id, readErr)
		}
		rel := strings.TrimPrefix(info.SlashPath, rootPrefix)
		rel = strings.TrimLeft(rel, "/")
		if rel == "" {
			continue
		}
		fsys[rel] = &fstest.MapFile{Data: data}
	}
	_ = getNode
	return fsys, nil
}

func getNodeByLtree(ctx context.Context, app *core.App, ltree string) (struct{ SlashPath string }, bool, error) {
	pool, err := dbPool(app)
	if err != nil {
		return struct{ SlashPath string }{}, false, err
	}
	getNode, err := fsGetNodeFromBus(app)
	if err != nil {
		return struct{ SlashPath string }{}, false, err
	}
	var id int64
	if err := pool.QueryRow(ctx, `SELECT id FROM filesystem.filesystem_nodes WHERE path = $1::public.ltree`, ltree).Scan(&id); err != nil {
		return struct{ SlashPath string }{}, false, err
	}
	info, ok, err := getNode(ctx, id)
	if err != nil || !ok {
		return struct{ SlashPath string }{}, false, err
	}
	return struct{ SlashPath string }{SlashPath: info.SlashPath}, true, nil
}

func buildSyncTree(files []larivmdbook.File) []fssync.Entry {
	type dirNode struct {
		dirs  map[string]*dirNode
		files []fssync.Entry
	}
	root := &dirNode{dirs: map[string]*dirNode{}}
	for _, f := range files {
		clean := path.Clean(strings.TrimLeft(f.Path, "/"))
		parts := strings.Split(clean, "/")
		cur := root
		for _, seg := range parts[:len(parts)-1] {
			next, ok := cur.dirs[seg]
			if !ok {
				next = &dirNode{dirs: map[string]*dirNode{}}
				cur.dirs[seg] = next
			}
			cur = next
		}
		data := f.Data
		cur.files = append(cur.files, fssync.Entry{
			Name:    parts[len(parts)-1],
			Kind:    fssync.KindFile,
			Content: data,
		})
	}
	var toEntries func(*dirNode) []fssync.Entry
	toEntries = func(d *dirNode) []fssync.Entry {
		out := make([]fssync.Entry, 0, len(d.dirs)+len(d.files))
		names := make([]string, 0, len(d.dirs))
		for k := range d.dirs {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			out = append(out, fssync.Entry{
				Name:     name,
				Kind:     fssync.KindDirectory,
				Children: toEntries(d.dirs[name]),
			})
		}
		out = append(out, d.files...)
		return out
	}
	return toEntries(root)
}

func reconcileRoutes(ctx context.Context, app *core.App, prefix string, desired map[string]int64) error {
	pool, err := dbPool(app)
	if err != nil {
		return err
	}
	createRoute, err := websiteCreateRouteFromBus(app)
	if err != nil {
		return err
	}
	updateRoute, err := websiteUpdateRouteFromBus(app)
	if err != nil {
		return err
	}
	deleteRoute, err := websiteDeleteRouteFromBus(app)
	if err != nil {
		return err
	}

	type existingRoute struct {
		id     int64
		path   string
		pageID int64
		theme  string
		active bool
	}
	rows, err := pool.Query(ctx, `SELECT id, path, page_id, theme, is_active FROM website.db_routes`)
	if err != nil {
		return fmt.Errorf("list website routes: %w", err)
	}
	existingByPath := make(map[string]existingRoute)
	for rows.Next() {
		var r existingRoute
		if err := rows.Scan(&r.id, &r.path, &r.pageID, &r.theme, &r.active); err != nil {
			rows.Close()
			return err
		}
		existingByPath[r.path] = r
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// Remove stale mdbook-owned raw routes under prefix.
	for p, r := range existingByPath {
		if r.theme == websiteLib.RawFileTheme && RouteUnderPrefix(prefix, p) {
			if _, keep := desired[p]; !keep {
				if err := deleteRoute(ctx, r.id); err != nil {
					return fmt.Errorf("delete stale route %q: %w", p, err)
				}
			}
		}
	}

	paths := make([]string, 0, len(desired))
	for p := range desired {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	active := true
	rawTheme := websiteLib.RawFileTheme

	for _, p := range paths {
		pageID := desired[p]
		if cur, ok := existingByPath[p]; ok {
			if cur.theme != rawTheme {
				return fmt.Errorf("website route %q already exists (id %d) with theme %q; remove it or choose another urlPrefix", p, cur.id, cur.theme)
			}
			if cur.pageID == pageID && cur.active {
				continue
			}
			pid := pageID
			if _, err := updateRoute(ctx, websiteLib.UpdateRouteInput{
				ID:       cur.id,
				PageID:   &pid,
				IsActive: &active,
				Theme:    &rawTheme,
			}); err != nil {
				return fmt.Errorf("update route %q: %w", p, err)
			}
			continue
		}
		if _, err := createRoute(ctx, websiteLib.CreateRouteInput{
			Path:     p,
			PageID:   pageID,
			IsActive: &active,
			Theme:    rawTheme,
		}); err != nil {
			return fmt.Errorf("create route %q: %w", p, err)
		}
	}
	return nil
}
