package lib

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// NodeInfo is the read-only VNode projection exposed over core.App services so other
// feature plugins can consume filesystem nodes without importing filesystem functions.
type NodeInfo struct {
	ID               int64
	Path             string
	SlashPath        string
	Name             string
	IsDirectory      bool
	AnonymousCanView bool
}

// GetNodeFunc loads one NodeInfo by ID.
type GetNodeFunc = func(ctx context.Context, id int64) (NodeInfo, bool, error)

// GetNodeByPathFunc loads one NodeInfo by slash-separated path (e.g. "/assets/logo.png").
type GetNodeByPathFunc = func(ctx context.Context, slashPath string) (NodeInfo, bool, error)

// OpenNodeFunc opens the blob reader for a file node by ID and returns its NodeInfo and size.
type OpenNodeFunc = func(ctx context.Context, id int64) (io.ReadCloser, NodeInfo, int64, error)

// ReplaceContentFunc replaces a file node's stored blob bytes and triggers filesystem.on_change.
type ReplaceContentFunc = func(ctx context.Context, id int64, data []byte) error

// CreateFileAtFunc ensures dirSegments exist and creates a file inside that folder.
type CreateFileAtFunc = func(ctx context.Context, dirSegments []string, name string, data []byte, ownerID *int64, role *string) (NodeInfo, error)

// EnsureDirectoryFunc ensures the directory named by segments exists, creating each missing
// folder from the root down, and returns the deepest folder. ownerID and role are set on the
// folders it creates; folders that already exist are left unchanged, so repeated calls are
// idempotent. Blank segments are skipped. It fails with a validation error when no segment
// remains (the root has no NodeInfo) and with a conflict when a segment names a file.
type EnsureDirectoryFunc = func(ctx context.Context, segments []string, ownerID *int64, role *string) (NodeInfo, error)

// ListDescendantsFunc returns every descendant NodeInfo below folderID ordered by path.
type ListDescendantsFunc = func(ctx context.Context, folderID int64) ([]NodeInfo, error)

// CrumbInfo is a breadcrumb segment exposed over core.App services.
type CrumbInfo struct {
	Label string
	Href  string
}

// GetStoreFunc resolves the configured Filestore.
type GetStoreFunc = func() (Filestore, error)

// NotifyChangeFunc triggers registered filesystem.on_change listeners.
type NotifyChangeFunc = func(ctx context.Context, ev NodeChangeEvent)

// EncodeLabelFunc encodes a node name into one ltree label.
type EncodeLabelFunc = func(name string) (string, error)

// DecodeLabelFunc decodes one ltree label back into a node name.
type DecodeLabelFunc = func(label string) (string, error)

// SanitizeNameFunc normalizes a node name.
type SanitizeNameFunc = func(name string) string

// AuthorizeCreateInFunc checks whether actor can create inside folderID (0 = root).
type AuthorizeCreateInFunc = func(ctx context.Context, parentID int64, actor usersLib.Actor) (bool, error)

// AuthorizeChangeFunc checks whether actor can modify or delete n.
type AuthorizeChangeFunc = func(n Node, actor usersLib.Actor) bool

// FolderSidebarFunc renders the filesystem sidebar for folderID (0 = root).
type FolderSidebarFunc = func(ctx context.Context, actor usersLib.Actor, folderID int64, currentPath string) templ.Component

// FolderCrumbsFunc returns the breadcrumb trail for folderID (0 = root).
type FolderCrumbsFunc = func(ctx context.Context, actor usersLib.Actor, folderID int64) ([]CrumbInfo, error)

// installServices publishes the filesystem bus service closures on app.
func installServices(app *core.App) {
	app.SetItem(getNodeService(app), busNamespace, "services", "get_node")
	app.SetItem(getNodeByPathService(app), busNamespace, "services", "get_by_path")
	app.SetItem(openNodeService(app), busNamespace, "services", "open_node")
	app.SetItem(replaceContentService(app), busNamespace, "services", "replace_content")
	app.SetItem(createFileAtService(app), busNamespace, "services", "create_file_at")
	app.SetItem(ensureDirectoryService(app), busNamespace, "services", "ensure_directory")
	app.SetItem(listDescendantsService(app), busNamespace, "services", "list_descendants")
	app.SetItem(GetStoreFunc(func() (Filestore, error) { return StoreFromBus(app) }), busNamespace, "services", "get_store")
	app.SetItem(NotifyChangeFunc(func(ctx context.Context, ev NodeChangeEvent) { notifyNodeChange(app, ctx, ev) }), busNamespace, "services", "notify_change")
	app.SetItem(EncodeLabelFunc(EncodeLabel), busNamespace, "services", "encode_label")
	app.SetItem(DecodeLabelFunc(DecodeLabel), busNamespace, "services", "decode_label")
	app.SetItem(SanitizeNameFunc(SanitizeName), busNamespace, "services", "sanitize_name")
	app.SetItem(authorizeCreateInService(app), busNamespace, "services", "authorize_create_in")
	app.SetItem(AuthorizeChangeFunc(func(n Node, actor usersLib.Actor) bool { return AuthorizeChange(n, actor) == nil }), busNamespace, "services", "authorize_change")
	app.SetItem(folderSidebarService(app), busNamespace, "services", "folder_sidebar")
	app.SetItem(folderCrumbsService(app), busNamespace, "services", "folder_crumbs")
}

func decodeSlashPath(ltreePath string) string {
	if strings.TrimSpace(ltreePath) == "" {
		return "/"
	}
	parts := strings.Split(ltreePath, ".")
	out := make([]string, 0, len(parts))
	for _, label := range parts {
		if label == "" {
			continue
		}
		name, err := DecodeLabel(label)
		if err != nil {
			name = label
		}
		out = append(out, name)
	}
	return "/" + strings.Join(out, "/")
}

func encodeSlashPath(slashPath string) (string, error) {
	trimmed := strings.Trim(strings.TrimSpace(slashPath), "/")
	if trimmed == "" {
		return "", nil
	}
	parts := strings.Split(trimmed, "/")
	labels := make([]string, 0, len(parts))
	for _, seg := range parts {
		name := SanitizeName(seg)
		if name == "" {
			return "", validationf("invalid path segment")
		}
		label, err := EncodeLabel(name)
		if err != nil {
			return "", err
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, "."), nil
}

func nodeInfoOf(n Node) NodeInfo {
	return NodeInfo{
		ID:               n.ID,
		Path:             n.Path,
		SlashPath:        decodeSlashPath(n.Path),
		Name:             n.Name(),
		IsDirectory:      n.IsDirectory,
		AnonymousCanView: AuthorizeView(n, usersLib.Actor{}) == nil,
	}
}

func servicePool(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func getNodeService(app *core.App) GetNodeFunc {
	return func(ctx context.Context, id int64) (NodeInfo, bool, error) {
		pool, err := servicePool(app)
		if err != nil {
			return NodeInfo{}, false, err
		}
		m, err := Model(app)
		if err != nil {
			return NodeInfo{}, false, err
		}
		n, ok, err := GetNode(ctx, m, pool, id)
		if err != nil || !ok {
			return NodeInfo{}, false, err
		}
		return nodeInfoOf(n), true, nil
	}
}

func getNodeByPathService(app *core.App) GetNodeByPathFunc {
	return func(ctx context.Context, slashPath string) (NodeInfo, bool, error) {
		ltreePath, err := encodeSlashPath(slashPath)
		if err != nil || ltreePath == "" {
			return NodeInfo{}, false, nil
		}
		pool, err := servicePool(app)
		if err != nil {
			return NodeInfo{}, false, err
		}
		m, err := Model(app)
		if err != nil {
			return NodeInfo{}, false, err
		}
		n, ok, err := NodeAtPath(ctx, m, pool, ltreePath)
		if err != nil || !ok {
			return NodeInfo{}, false, err
		}
		return nodeInfoOf(n), true, nil
	}
}

func openNodeService(app *core.App) OpenNodeFunc {
	return func(ctx context.Context, id int64) (io.ReadCloser, NodeInfo, int64, error) {
		pool, err := servicePool(app)
		if err != nil {
			return nil, NodeInfo{}, 0, err
		}
		m, err := Model(app)
		if err != nil {
			return nil, NodeInfo{}, 0, err
		}
		store, err := StoreFromBus(app)
		if err != nil {
			return nil, NodeInfo{}, 0, err
		}
		n, ok, err := GetNode(ctx, m, pool, id)
		if err != nil {
			return nil, NodeInfo{}, 0, err
		}
		if !ok {
			return nil, NodeInfo{}, 0, errNotFound
		}
		if n.IsDirectory {
			return nil, NodeInfo{}, 0, validationf("cannot open a directory as a file")
		}
		info := nodeInfoOf(n)
		if n.FilePath == "" {
			return io.NopCloser(bytes.NewReader(nil)), info, 0, nil
		}
		rc, size, err := store.Open(ctx, n.FilePath)
		if err != nil {
			return nil, NodeInfo{}, 0, err
		}
		return rc, info, size, nil
	}
}

func replaceContentService(app *core.App) ReplaceContentFunc {
	return func(ctx context.Context, id int64, data []byte) error {
		pool, err := servicePool(app)
		if err != nil {
			return err
		}
		m, err := Model(app)
		if err != nil {
			return err
		}
		store, err := StoreFromBus(app)
		if err != nil {
			return err
		}
		n, ok, err := GetNode(ctx, m, pool, id)
		if err != nil {
			return err
		}
		if !ok {
			return errNotFound
		}
		if n.IsDirectory {
			return validationf("cannot replace content of a directory")
		}
		if _, err := Rename(ctx, m, pool, store, n, n.Name(), bytes.NewReader(data), n.Name()); err != nil {
			return err
		}
		notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: n.ID, Subtree: false})
		return nil
	}
}

func createFileAtService(app *core.App) CreateFileAtFunc {
	return func(ctx context.Context, dirSegments []string, name string, data []byte, ownerID *int64, role *string) (NodeInfo, error) {
		pool, err := servicePool(app)
		if err != nil {
			return NodeInfo{}, err
		}
		m, err := Model(app)
		if err != nil {
			return NodeInfo{}, err
		}
		store, err := StoreFromBus(app)
		if err != nil {
			return NodeInfo{}, err
		}
		parent, err := EnsureDirectoryPath(ctx, m, pool, store, nil, dirSegments)
		if err != nil {
			return NodeInfo{}, err
		}
		created, err := Create(ctx, m, pool, store, parent, NewNode{
			Name:        name,
			Filename:    name,
			IsDirectory: false,
			File:        bytes.NewReader(data),
			Owner:       ownerID,
			Role:        role,
			Permissions: ForFile(),
		})
		if err != nil {
			return NodeInfo{}, err
		}
		notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: created.ID, Subtree: false})
		return nodeInfoOf(created), nil
	}
}

func ensureDirectoryService(app *core.App) EnsureDirectoryFunc {
	return func(ctx context.Context, segments []string, ownerID *int64, role *string) (NodeInfo, error) {
		pool, err := servicePool(app)
		if err != nil {
			return NodeInfo{}, err
		}
		m, err := Model(app)
		if err != nil {
			return NodeInfo{}, err
		}
		store, err := StoreFromBus(app)
		if err != nil {
			return NodeInfo{}, err
		}
		dir, made, err := ensureDirectoryPathOwned(ctx, m, pool, store, nil, segments, ownerID, role)
		for _, n := range made {
			notifyNodeChange(app, ctx, NodeChangeEvent{NodeID: n.ID, Subtree: false})
		}
		if err != nil {
			return NodeInfo{}, err
		}
		if dir == nil {
			return NodeInfo{}, validationf("at least one directory segment is required")
		}
		return nodeInfoOf(*dir), nil
	}
}

func listDescendantsService(app *core.App) ListDescendantsFunc {
	return func(ctx context.Context, folderID int64) ([]NodeInfo, error) {
		pool, err := servicePool(app)
		if err != nil {
			return nil, err
		}
		m, err := Model(app)
		if err != nil {
			return nil, err
		}
		n, ok, err := GetNode(ctx, m, pool, folderID)
		if err != nil {
			return nil, err
		}
		if !ok || !n.IsDirectory {
			return nil, errNotFound
		}
		nodes, err := Descendants(ctx, m, pool, n)
		if err != nil {
			return nil, err
		}
		out := make([]NodeInfo, len(nodes))
		for i, node := range nodes {
			out[i] = nodeInfoOf(node)
		}
		return out, nil
	}
}

func authorizeCreateInService(app *core.App) AuthorizeCreateInFunc {
	return func(ctx context.Context, parentID int64, actor usersLib.Actor) (bool, error) {
		if parentID < 0 {
			return false, errNotFound
		}
		pool, err := servicePool(app)
		if err != nil {
			return false, err
		}
		var parent *Node
		if parentID > 0 {
			m, err := Model(app)
			if err != nil {
				return false, err
			}
			n, ok, err := GetNode(ctx, m, pool, parentID)
			if err != nil {
				return false, err
			}
			if !ok || !n.IsDirectory {
				return false, errNotFound
			}
			parent = &n
		}
		prefs, err := LoadPreferences(ctx, pool)
		if err != nil {
			return false, err
		}
		return AuthorizeCreateIn(parent, prefs, actor) == nil, nil
	}
}

func folderSidebarService(app *core.App) FolderSidebarFunc {
	return func(ctx context.Context, actor usersLib.Actor, folderID int64, currentPath string) templ.Component {
		pool, err := servicePool(app)
		if err != nil {
			log.Printf("filesystem: folder_sidebar: %v", err)
			return templ.NopComponent
		}
		m, err := Model(app)
		if err != nil {
			log.Printf("filesystem: folder_sidebar: %v", err)
			return templ.NopComponent
		}
		var current *Node
		if folderID > 0 {
			n, ok, err := GetNode(ctx, m, pool, folderID)
			if err != nil {
				log.Printf("filesystem: folder_sidebar: %v", err)
			} else if ok && n.IsDirectory {
				current = &n
			}
		}
		d := deps{app: app, model: m, pool: pool, actor: actor}
		return d.sidebarFor(ctx, current, currentPath)
	}
}

func folderCrumbsService(app *core.App) FolderCrumbsFunc {
	return func(ctx context.Context, actor usersLib.Actor, folderID int64) ([]CrumbInfo, error) {
		if folderID < 0 {
			return nil, errNotFound
		}
		var chain []Node
		if folderID > 0 {
			pool, err := servicePool(app)
			if err != nil {
				return nil, err
			}
			m, err := Model(app)
			if err != nil {
				return nil, err
			}
			n, ok, err := GetNode(ctx, m, pool, folderID)
			if err != nil {
				return nil, err
			}
			if !ok || !n.IsDirectory {
				return nil, errNotFound
			}
			chain, err = Ancestors(ctx, m, pool, n)
			if err != nil {
				return nil, err
			}
		}
		crumbs, err := folderTrail(app, chain, actor)
		if err != nil {
			return nil, err
		}
		out := make([]CrumbInfo, len(crumbs))
		for i, c := range crumbs {
			out[i] = CrumbInfo{Label: c.Label, Href: c.Href}
		}
		return out, nil
	}
}
