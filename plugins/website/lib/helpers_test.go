package lib

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testActorKey struct{}

func testAuthGuard(app *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := parseActorHeader(r.Header.Get("X-Test-User"))
		if !ok {
			if loginPath, err := httplib.Path(app, "users", "login"); err == nil && loginPath != "" {
				http.Redirect(w, r, loginPath, http.StatusSeeOther)
				return
			}
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), testActorKey{}, actor)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func testOptionalAuthGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if actor, ok := parseActorHeader(r.Header.Get("X-Test-User")); ok {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testActorKey{}, actor)))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func parseActorHeader(raw string) (usersLib.Actor, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return usersLib.Actor{}, false
	}
	parts := strings.Split(raw, ":")
	var actor usersLib.Actor
	if len(parts) > 0 {
		actor.UserID, _ = strconv.ParseInt(parts[0], 10, 64)
	}
	if len(parts) > 1 {
		actor.Role = parts[1]
	}
	if len(parts) > 2 {
		actor.Superuser = parts[2] == "1"
	}
	if actor.UserID <= 0 {
		return usersLib.Actor{}, false
	}
	return actor, true
}

func testCurrentUser(ctx context.Context) (int64, string, bool, bool) {
	actor, ok := ctx.Value(testActorKey{}).(usersLib.Actor)
	if !ok || actor.UserID <= 0 {
		return 0, "", false, false
	}
	return actor.UserID, actor.Role, actor.Superuser, true
}

type fakeFSNode struct {
	info    fsLib.NodeInfo
	content []byte
}

// fakeFS provides an in-memory implementation of filesystem.services.* and triggers
// filesystem.on_change listeners on content mutations.
type fakeFS struct {
	app    *core.App
	mu     sync.RWMutex
	nextID int64
	nodes  map[int64]*fakeFSNode
	byPath map[string]int64
}

func newFakeFS(app *core.App) *fakeFS {
	f := &fakeFS{
		app:    app,
		nextID: 1,
		nodes:  map[int64]*fakeFSNode{},
		byPath: map[string]int64{},
	}
	var getNode fsLib.GetNodeFunc = func(_ context.Context, id int64) (fsLib.NodeInfo, bool, error) {
		f.mu.RLock()
		defer f.mu.RUnlock()
		n, ok := f.nodes[id]
		if !ok {
			return fsLib.NodeInfo{}, false, nil
		}
		return n.info, true, nil
	}
	var getByPath fsLib.GetNodeByPathFunc = func(_ context.Context, slashPath string) (fsLib.NodeInfo, bool, error) {
		f.mu.RLock()
		defer f.mu.RUnlock()
		clean := "/" + strings.Trim(strings.TrimSpace(slashPath), "/")
		if clean == "/" {
			return fsLib.NodeInfo{}, false, errors.New("root cannot be matched as file")
		}
		id, ok := f.byPath[clean]
		if !ok {
			return fsLib.NodeInfo{}, false, nil
		}
		return f.nodes[id].info, true, nil
	}
	var openNode fsLib.OpenNodeFunc = func(_ context.Context, id int64) (io.ReadCloser, fsLib.NodeInfo, int64, error) {
		f.mu.RLock()
		defer f.mu.RUnlock()
		n, ok := f.nodes[id]
		if !ok {
			return nil, fsLib.NodeInfo{}, 0, errors.New("node not found")
		}
		cp := bytes.Clone(n.content)
		return &bytesReadSeekCloser{Reader: bytes.NewReader(cp)}, n.info, int64(len(cp)), nil
	}
	var replaceContent fsLib.ReplaceContentFunc = func(ctx context.Context, id int64, data []byte) error {
		f.mu.Lock()
		n, ok := f.nodes[id]
		if !ok {
			f.mu.Unlock()
			return errors.New("node not found")
		}
		n.content = bytes.Clone(data)
		f.mu.Unlock()
		f.emitChange(ctx, fsLib.NodeChangeEvent{NodeID: id})
		return nil
	}
	var createFileAt fsLib.CreateFileAtFunc = func(ctx context.Context, segs []string, filename string, data []byte, _ *int64, _ *string) (fsLib.NodeInfo, error) {
		slash := "/" + path.Join(append(append([]string{}, segs...), filename)...)
		info := f.putFile(slash, string(data))
		f.emitChange(ctx, fsLib.NodeChangeEvent{NodeID: info.ID})
		return info, nil
	}
	var listDescendants fsLib.ListDescendantsFunc = func(_ context.Context, folderID int64) ([]fsLib.NodeInfo, error) {
		f.mu.RLock()
		defer f.mu.RUnlock()
		root, ok := f.nodes[folderID]
		if !ok || !root.info.IsDirectory {
			return nil, errors.New("directory not found")
		}
		prefix := strings.TrimSuffix(root.info.SlashPath, "/") + "/"
		var out []fsLib.NodeInfo
		for _, n := range f.nodes {
			if n.info.ID == folderID {
				continue
			}
			if strings.HasPrefix(n.info.SlashPath, prefix) {
				out = append(out, n.info)
			}
		}
		return out, nil
	}

	app.SetItem(getNode, "filesystem", "services", "get_node")
	app.SetItem(getByPath, "filesystem", "services", "get_by_path")
	app.SetItem(openNode, "filesystem", "services", "open_node")
	app.SetItem(replaceContent, "filesystem", "services", "replace_content")
	app.SetItem(createFileAt, "filesystem", "services", "create_file_at")
	app.SetItem(listDescendants, "filesystem", "services", "list_descendants")
	return f
}

func (f *fakeFS) putFile(slashPath, content string) fsLib.NodeInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	clean := "/" + strings.Trim(strings.TrimSpace(slashPath), "/")
	if id, exists := f.byPath[clean]; exists {
		n := f.nodes[id]
		n.content = []byte(content)
		return n.info
	}
	id := f.nextID
	f.nextID++
	name := path.Base(clean)
	info := fsLib.NodeInfo{
		ID:               id,
		Path:             strings.ReplaceAll(strings.TrimPrefix(clean, "/"), "/", "."),
		SlashPath:        clean,
		Name:             name,
		IsDirectory:      false,
		AnonymousCanView: true,
	}
	f.nodes[id] = &fakeFSNode{info: info, content: []byte(content)}
	f.byPath[clean] = id
	return info
}

func (f *fakeFS) putDir(slashPath string) fsLib.NodeInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	clean := "/" + strings.Trim(strings.TrimSpace(slashPath), "/")
	id := f.nextID
	f.nextID++
	info := fsLib.NodeInfo{
		ID:          id,
		Path:        strings.ReplaceAll(strings.TrimPrefix(clean, "/"), "/", "."),
		SlashPath:   clean,
		Name:        path.Base(clean),
		IsDirectory: true,
	}
	f.nodes[id] = &fakeFSNode{info: info}
	f.byPath[clean] = id
	return info
}

func (f *fakeFS) emitChange(ctx context.Context, ev fsLib.NodeChangeEvent) {
	hooks, ok := f.app.GetItem[*map[string]any]("filesystem", "on_change")
	if !ok || hooks == nil {
		return
	}
	for _, raw := range *hooks {
		if fn, ok := raw.(fsLib.OnNodeChangeFunc); ok && fn != nil {
			fn(ctx, ev)
		}
	}
}

type bytesReadSeekCloser struct {
	*bytes.Reader
}

func (bytesReadSeekCloser) Close() error { return nil }

func newTestApp(t *testing.T) (*core.App, *fakeFS) {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "filesystem", "on_change")
	app.SetItem(testAuthGuard, "users", "guards", "auth")
	app.SetItem(testOptionalAuthGuard, "users", "guards", "optional_auth")
	app.SetItem(testCurrentUser, "users", "current_user")

	if _, err := httplib.Mount(app, "users", "login", http.MethodGet, "/users/login", func(_ *core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("login page"))
		}), nil
	}); err != nil {
		t.Fatalf("mount users.login: %v", err)
	}
	if _, err := httplib.Mount(app, "dashboard", "launchpad", http.MethodGet, "/dashboard", func(_ *core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("launchpad"))
		}), nil
	}); err != nil {
		t.Fatalf("mount dashboard.launchpad: %v", err)
	}
	if _, err := httplib.Mount(app, "dashboard", "home", http.MethodGet, "/{$}", func(a *core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/users/login", http.StatusSeeOther)
		}), nil
	}); err != nil {
		t.Fatalf("mount dashboard.home: %v", err)
	}
	if _, err := httplib.Mount(app, "filesystem", "node", http.MethodGet, "/dashboard/filesystem/{id}", func(_ *core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }), nil
	}); err != nil {
		t.Fatalf("mount filesystem.node: %v", err)
	}
	if _, err := httplib.Mount(app, "filesystem", "file_select", http.MethodGet, "/dashboard/filesystem/file-select", func(_ *core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }), nil
	}); err != nil {
		t.Fatalf("mount filesystem.file_select: %v", err)
	}
	if _, err := httplib.Mount(app, "filesystem", "select", http.MethodGet, "/dashboard/filesystem/select", func(_ *core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }), nil
	}); err != nil {
		t.Fatalf("mount filesystem.select: %v", err)
	}
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(_ *core.App, _ context.Context) templ.Component {
		return templ.ComponentFunc(func(context.Context, io.Writer) error { return nil })
	}))

	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("web components routes: %v", err)
	}

	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("codemirror components: %v", err)
	}
	if err := codemirror.SeedDefaultLanguages(app); err != nil {
		t.Fatalf("codemirror languages: %v", err)
	}

	grapejs.SeedBus(app)
	if err := grapejs.SeedDefaults(app); err != nil {
		t.Fatalf("grapejs SeedDefaults: %v", err)
	}
	if err := grapejs.RegisterRoutes(app); err != nil {
		t.Fatalf("grapejs RegisterRoutes: %v", err)
	}
	if src, err := grapejs.ComponentSource(app); err != nil {
		t.Fatalf("grapejs ComponentSource: %v", err)
	} else if err := webcomponents.Register(app, webcomponents.Component{Tag: grapejs.Tag, Source: src}); err != nil {
		t.Fatalf("register lariv-grapejs: %v", err)
	}

	_ = usersLib.RoleAdmin
	fs := newFakeFS(app)
	SeedExtensions(app)
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents website: %v", err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install website: %v", err)
	}
	return app, fs
}

func buildTestMux(t *testing.T, app *core.App) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes not on bus")
	}
	for _, getter := range *routes {
		rt, err := getter(app)
		if err != nil {
			t.Fatalf("resolve route: %v", err)
		}
		mux.Handle(rt.String(), rt.Handler)
	}
	return mux
}
