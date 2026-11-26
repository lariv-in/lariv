package lib

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
)

// do sends a request through the mounted routes as the given actor ("id:role:superuser").
// Sec-Fetch-Dest is empty, so handlers answer with the body fragment and need no web components.
func do(mux http.Handler, actor, method, target string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	req.Header.Set("X-Test-User", actor)
	req.Header.Set("Sec-Fetch-Dest", "empty")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func formBody(values url.Values) (io.Reader, string) {
	return strings.NewReader(values.Encode()), "application/x-www-form-urlencoded"
}

func multipartBody(t *testing.T, fields map[string]string, files map[string]map[string]string) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for field, byName := range files {
		for filename, content := range byName {
			part, err := writer.CreateFormFile(field, filename)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(part, content); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, writer.FormDataContentType()
}

func TestHandlerBrowseNestedFolder(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := do(mux, "1:unassigned:0", http.MethodGet, "/dashboard/filesystem/"+itoa64(s.deep.ID)+"/browse", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("browse deep: status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "notes.txt") {
		t.Fatalf("listing of deep should show notes.txt: %s", rec.Body.String())
	}
}

func TestHandlerDetailShowsContentEditor(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := do(mux, "1:unassigned:0", http.MethodGet, "/dashboard/filesystem/"+itoa64(s.notes.ID), nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "hello") || !strings.Contains(rec.Body.String(), "lariv-input-textarea") {
		t.Fatalf("owner should get the text editor with the file contents")
	}
}

func TestHandlerMoveIntoDescendantIsUnprocessable(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	body, ct := formBody(url.Values{"destination_id": {itoa64(s.deep.ID)}})
	rec := do(mux, "1:unassigned:0", http.MethodPost, "/dashboard/filesystem/"+itoa64(s.docs.ID)+"/move", body, ct)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("move into descendant: status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "descendants") {
		t.Fatalf("error should explain the refusal: %s", rec.Body.String())
	}
	still, _, err := GetNode(context.Background(), testModel(t), pool, s.docs.ID)
	if err != nil || still.Path != "docs" {
		t.Fatalf("docs moved despite the refusal: %+v %v", still, err)
	}
}

func TestHandlerCreateFolderInsideNestedFolder(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	body, ct := formBody(url.Values{"name": {"more notes"}})
	rec := do(mux, "1:unassigned:0", http.MethodPost, "/dashboard/filesystem/create/in/"+itoa64(s.deep.ID), body, ct)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: status %d: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/dashboard/filesystem/"+itoa64(s.deep.ID)+"/browse" {
		t.Fatalf("redirect = %q", loc)
	}
	created, ok, err := NodeAtPath(context.Background(), testModel(t), pool, "docs.sub.deep.more_20notes")
	if err != nil || !ok || !created.IsDirectory {
		t.Fatalf("folder not created at the nested path: ok=%v err=%v", ok, err)
	}
}

func TestHandlerUploadFilesIntoNestedFolder(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	body, ct := multipartBody(t, nil, map[string]map[string]string{
		"files": {"report final.pdf": "%PDF-1.4"},
	})
	rec := do(mux, "1:unassigned:0", http.MethodPost, "/dashboard/filesystem/upload/in/"+itoa64(s.sub.ID), body, ct)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("upload: status %d: %s", rec.Code, rec.Body.String())
	}
	uploaded, ok, err := NodeAtPath(context.Background(), testModel(t), pool, "docs.sub.report_20final_2epdf")
	if err != nil || !ok {
		t.Fatalf("uploaded file not at the nested path: ok=%v err=%v", ok, err)
	}
	if uploaded.Name() != "report final.pdf" {
		t.Fatalf("decoded name = %q", uploaded.Name())
	}
}

func TestHandlerDownloadFolderAsZip(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := do(mux, "1:unassigned:0", http.MethodGet, "/dashboard/filesystem/"+itoa64(s.docs.ID)+"/download", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("download: status %d", rec.Code)
	}
	reader, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("response is not a zip: %v", err)
	}
	var names []string
	for _, f := range reader.File {
		names = append(names, f.Name)
	}
	for _, want := range []string{"sub/", "sub/deep/", "sub/deep/notes.txt"} {
		if !containsString(names, want) {
			t.Fatalf("zip entries %v are missing %q", names, want)
		}
	}
}

func TestHandlerPickerFlattensAndExcludes(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := do(mux, "1:unassigned:0", http.MethodGet, "/dashboard/filesystem/move-select?for=destination", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "docs/sub/deep") {
		t.Fatalf("picker should list nested folders by path: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `for="destination"`) {
		t.Fatalf("picker rows should report to the foreign-key id")
	}

	rec = do(mux, "1:unassigned:0", http.MethodGet, "/dashboard/filesystem/move-select?for=destination&exclude="+itoa64(s.sub.ID), nil, "")
	if strings.Contains(rec.Body.String(), "docs/sub") {
		t.Fatalf("excluded subtree still offered: %s", rec.Body.String())
	}
}

func TestHandlerRootPermissionsAdminOnly(t *testing.T) {
	pool := setupDB(t)
	app, _ := newDBApp(t, pool)
	mux := mountRoutes(t, app)

	if rec := do(mux, "1:unassigned:0", http.MethodGet, "/dashboard/filesystem/permissions", nil, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("plain user: status %d, want 403", rec.Code)
	}
	rec := do(mux, "9:admin:0", http.MethodGet, "/dashboard/filesystem/permissions", nil, "")
	if rec.Code != http.StatusForbidden {
		// the root owner is nil, so an admin who is not the owner or superuser is still refused
		t.Fatalf("admin who does not own the root: status %d, want 403", rec.Code)
	}
	if rec := do(mux, "1:superuser:1", http.MethodGet, "/dashboard/filesystem/permissions", nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("superuser: status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHiddenAncestorNeverReachesTheTrail(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	owner := int64(1)
	vault, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "vault", IsDirectory: true, Owner: &owner, Permissions: UserRead | UserWrite | UserExecute})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := Create(ctx, testModel(t), pool, store, &vault, NewNode{Name: "inner", IsDirectory: true, Owner: &owner, Permissions: OtherRead | OtherExec})
	if err != nil {
		t.Fatal(err)
	}
	chain, err := Ancestors(ctx, testModel(t), pool, inner)
	if err != nil {
		t.Fatal(err)
	}
	reader := Actor{UserID: 2}
	crumbs, err := folderTrail(newTestApp(t), chain, reader)
	if err != nil {
		t.Fatal(err)
	}
	var buf strings.Builder
	if err := fragments.Breadcrumbs(crumbs).Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "vault") || !strings.Contains(buf.String(), "...") {
		t.Fatalf("trail leaks or lacks the placeholder: %s", buf.String())
	}
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
