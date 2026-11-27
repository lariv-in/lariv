package lib

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	syncLib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testActorKey struct{}

func testGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get("X-Test-User")
		var actor fsLib.Actor
		parts := strings.Split(raw, ":")
		if len(parts) > 0 {
			actor.UserID, _ = strconv.ParseInt(parts[0], 10, 64)
		}
		if len(parts) > 1 {
			actor.Role = parts[1]
		}
		if len(parts) > 2 {
			actor.Superuser = parts[2] == "1"
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testActorKey{}, actor)))
	})
}

func testCurrentUser(ctx context.Context) (int64, string, bool, bool) {
	actor, ok := ctx.Value(testActorKey{}).(fsLib.Actor)
	if !ok || actor.UserID == 0 {
		return 0, "", false, false
	}
	return actor.UserID, actor.Role, actor.Superuser, true
}

func newTestApp(t *testing.T, syncFn syncLib.SyncDirectoryFunc, allow bool) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&map[string]any{}, "filesystem", "sidebar_items")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")

	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}

	if _, err := httplib.Mount(app, "filesystem", "root", http.MethodGet, "/dashboard/filesystem", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := httplib.Mount(app, "filesystem", "node", http.MethodGet, "/dashboard/filesystem/{id}", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("<div>topbar</div>")
	})); err != nil {
		t.Fatal(err)
	}

	app.SetItem(fsLib.AuthorizeCreateInFunc(func(context.Context, int64, fsLib.Actor) (bool, error) {
		return allow, nil
	}), "filesystem", "services", "authorize_create_in")
	app.SetItem(fsLib.FolderSidebarFunc(func(context.Context, fsLib.Actor, int64, string) templ.Component {
		return templ.Raw("<lariv-sidebar-menu title=\"Filesystem\"></lariv-sidebar-menu>")
	}), "filesystem", "services", "folder_sidebar")
	app.SetItem(fsLib.FolderCrumbsFunc(func(_ context.Context, _ fsLib.Actor, folderID int64) ([]fsLib.CrumbInfo, error) {
		out := []fsLib.CrumbInfo{{Label: "Filesystem", Href: "/dashboard/filesystem"}}
		if folderID > 0 {
			out = append(out, fsLib.CrumbInfo{Label: "docs", Href: "/dashboard/filesystem/" + strconv.FormatInt(folderID, 10)})
		}
		return out, nil
	}), "filesystem", "services", "folder_crumbs")
	if syncFn != nil {
		app.SetItem(syncFn, "filesystem_sync", "services", "sync_directory")
	}

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func mountTestRoutes(t *testing.T, app *core.App) *http.ServeMux {
	t.Helper()
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	mux := http.NewServeMux()
	for name, getter := range *routes {
		if !strings.HasPrefix(name, "GET ") && !strings.HasPrefix(name, "POST ") {
			continue
		}
		route, err := getter(app)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		mux.Handle(route.String(), route.Handler)
	}
	return mux
}

func multipartArchive(t *testing.T, filename string, archive []byte) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("archive_file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(archive); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, w.FormDataContentType()
}

func TestSidebarItemRespectsPermissions(t *testing.T) {
	ctx := context.WithValue(context.Background(), testActorKey{}, fsLib.Actor{UserID: 1})

	allowedApp := newTestApp(t, nil, true)
	coll, _ := allowedApp.GetItem[*map[string]any]("filesystem", "sidebar_items")
	item, ok := (*coll)["lariv.filesystem_sync_archive"].(fsLib.SidebarItem)
	if !ok {
		t.Fatal("sidebar item not registered")
	}
	var buf bytes.Buffer
	if err := item.Directory(allowedApp, ctx, 42, "/dashboard/filesystem/42").Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `href="/dashboard/filesystem/archive-sync/in/42">Sync archive</lariv-sidebar-menu-modal-item>`) {
		t.Fatalf("unexpected sidebar markup: %s", buf.String())
	}

	deniedApp := newTestApp(t, nil, false)
	deniedColl, _ := deniedApp.GetItem[*map[string]any]("filesystem", "sidebar_items")
	deniedItem := (*deniedColl)["lariv.filesystem_sync_archive"].(fsLib.SidebarItem)
	if comp := deniedItem.Directory(deniedApp, ctx, 42, "/dashboard/filesystem/42"); comp != nil {
		t.Fatalf("unauthorized user should get nil sidebar component, got %v", comp)
	}
}

func TestArchiveFormGetModalAndDocument(t *testing.T) {
	app := newTestApp(t, nil, true)
	mux := mountTestRoutes(t, app)

	modalReq := httptest.NewRequest(http.MethodGet, "/dashboard/filesystem/archive-sync/in/9", nil)
	modalReq.Header.Set("X-Test-User", "1:admin:0")
	modalReq.Header.Set("Sec-Fetch-Dest", "empty")
	modalRec := httptest.NewRecorder()
	mux.ServeHTTP(modalRec, modalReq)
	if modalRec.Code != http.StatusOK {
		t.Fatalf("modal GET = %d: %s", modalRec.Code, modalRec.Body.String())
	}
	body := modalRec.Body.String()
	if !strings.Contains(body, "<lariv-modal>") || !strings.Contains(body, "lariv-zip-progress.js?v=") {
		t.Fatalf("modal response missing dialog or progress script: %s", body)
	}

	docReq := httptest.NewRequest(http.MethodGet, "/dashboard/filesystem/archive-sync/in/9", nil)
	docReq.Header.Set("X-Test-User", "1:admin:0")
	docReq.Header.Set("Sec-Fetch-Dest", "document")
	docRec := httptest.NewRecorder()
	mux.ServeHTTP(docRec, docReq)
	if docRec.Code != http.StatusOK {
		t.Fatalf("doc GET = %d: %s", docRec.Code, docRec.Body.String())
	}
	docBody := docRec.Body.String()
	if strings.Contains(docBody, "<lariv-modal>") || !strings.Contains(docBody, "<lariv-layout-topbar>") {
		t.Fatalf("document response should render full shell without modal: %s", docBody)
	}
}

func TestArchiveSubmitSuccessAndLoggedRealErrorWithoutDoubleModal(t *testing.T) {
	var gotParent int64
	var gotEntries []syncLib.Entry
	okApp := newTestApp(t, func(_ context.Context, entries []syncLib.Entry, opts syncLib.Options) (syncLib.Summary, error) {
		gotParent = opts.ParentID
		gotEntries = entries
		return syncLib.Summary{FilesCreated: 1, FilesUpdated: 2, FilesUnchanged: 3, DirsCreated: 1, DirsKept: 2, NodesDeleted: 1}, nil
	}, true)
	okMux := mountTestRoutes(t, okApp)

	archive := zipBytes(t, []zipItem{
		{name: "site/index.html", body: "<h1>Hi</h1>"},
	})
	body, ct := multipartArchive(t, "site.zip", archive)
	req := httptest.NewRequest(http.MethodPost, "/dashboard/filesystem/archive-sync/in/7", body)
	req.Header.Set("X-Test-User", "1:admin:0")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	okMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST success = %d: %s", rec.Code, rec.Body.String())
	}
	if gotParent != 7 || len(gotEntries) != 1 || gotEntries[0].Name != "site" {
		t.Fatalf("sync args = parent %d entries %+v", gotParent, gotEntries)
	}
	if !strings.Contains(rec.Body.String(), "Archive synced") || !strings.Contains(rec.Body.String(), "Files updated: 2") {
		t.Fatalf("result missing summary: %s", rec.Body.String())
	}

	// Failure case: real DB error must be logged AND shown directly with 422 and no <lariv-modal>.
	fkErr := errors.New(`delete "old.html": ERROR: update or delete on table "filesystem_nodes" violates RESTRICT setting of foreign key constraint "db_routes_page_id_fkey"`)
	errApp := newTestApp(t, func(context.Context, []syncLib.Entry, syncLib.Options) (syncLib.Summary, error) {
		return syncLib.Summary{}, fkErr
	}, true)
	errMux := mountTestRoutes(t, errApp)

	var logBuf bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(prevOut) })

	body2, ct2 := multipartArchive(t, "site.zip", archive)
	req2 := httptest.NewRequest(http.MethodPost, "/dashboard/filesystem/archive-sync/in/7", body2)
	req2.Header.Set("X-Test-User", "1:admin:0")
	req2.Header.Set("Sec-Fetch-Dest", "empty")
	req2.Header.Set("Content-Type", ct2)
	rec2 := httptest.NewRecorder()
	errMux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST error = %d, want 422: %s", rec2.Code, rec2.Body.String())
	}
	respBody := rec2.Body.String()
	if strings.Contains(respBody, "<lariv-modal>") {
		t.Fatalf("422 re-render must not wrap in a second <lariv-modal>: %s", respBody)
	}
	if !strings.Contains(respBody, "db_routes_page_id_fkey") {
		t.Fatalf("422 response must surface the real error, got: %s", respBody)
	}
	if strings.Contains(respBody, "Something went wrong") {
		t.Fatalf("422 response must not hide the error: %s", respBody)
	}
	if !strings.Contains(logBuf.String(), "filesystem_sync_archive: archive sync site.zip:") || !strings.Contains(logBuf.String(), "db_routes_page_id_fkey") {
		t.Fatalf("expected error to be logged, got: %q", logBuf.String())
	}
}
