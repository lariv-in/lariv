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
	"slices"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// do sends a request through the mounted routes as the given actor ("id:role:superuser").
// GET requests target the partial endpoint so handlers answer with the body fragment.
func do(mux http.Handler, actor, method, target string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	if method == http.MethodGet {
		target = httplib.PartialPath(target)
	}
	return serve(mux, actor, method, target, body, contentType)
}

// doPage sends a browser navigation, so the handler answers with the full page and its sidebar.
func doPage(mux http.Handler, actor, target string) *httptest.ResponseRecorder {
	return serve(mux, actor, http.MethodGet, target, nil, "")
}

func serve(mux http.Handler, actor, method, target string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	req.Header.Set("X-Test-User", actor)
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

// A folder's detail page shows its fields and its contents.
func TestHandlerFolderDetailShowsFieldsAndContents(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/"+itoa64(s.deep.ID), nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("folder detail: status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`label="Created at"`,
		`label="Total size"`,
		`<lariv-field-link label="Owner" href="/users/1">Ada</lariv-field-link>`,
		`<lariv-field-text label="Permissions for Users">Read, Write and Execute</lariv-field-text>`,
		`<lariv-field-text label="Permissions for Role">Read and Execute</lariv-field-text>`,
		`<lariv-field-text label="Permissions for Others">Read and Execute</lariv-field-text>`,
		`<lariv-field-text label="Permissions for All">No Permissions Granted</lariv-field-text>`,
		"notes.txt",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("folder detail missing %s", want)
		}
	}
}

// The edit form links to the delete confirmation, and the detail header has no text delete button.
func TestHandlerEditFormLinksDelete(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)
	id := itoa64(s.notes.ID)

	edit := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/"+id+"/edit", nil, "")
	if edit.Code != http.StatusOK {
		t.Fatalf("edit form: status %d: %s", edit.Code, edit.Body.String())
	}
	if !strings.Contains(edit.Body.String(), `href="/dashboard/filesystem/`+id+`/delete" label="Delete"`) {
		t.Fatalf("edit form should link to delete: %s", edit.Body.String())
	}

	detail := doPage(mux, "1:staff:0", "/dashboard/filesystem/"+id)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail: status %d: %s", detail.Code, detail.Body.String())
	}
	if strings.Contains(detail.Body.String(), ` label="Delete"`) {
		t.Fatalf("detail header should not have a text delete button: %s", detail.Body.String())
	}
}

// The root's sidebar has a Contents entry, active on the root page.
func TestHandlerRootSidebarHasContents(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := doPage(mux, "1:staff:0", "/dashboard/filesystem")
	if rec.Code != http.StatusOK {
		t.Fatalf("root page: status %d: %s", rec.Code, rec.Body.String())
	}
	want := `<lariv-sidebar-menu title="Filesystem">`
	rest := rec.Body.String()
	at := strings.Index(rest, want)
	if at < 0 {
		t.Fatalf("root sidebar missing: %s", rest)
	}
	rest = rest[at:]
	if !strings.Contains(rest, `href="/dashboard/filesystem" active>Contents</lariv-sidebar-menu-item>`) {
		t.Fatalf("root sidebar should have an active Contents entry: %s", rest)
	}
}

// In-app navigation is served under /nav. The sidebar still has to mark the public path's entry.
func TestHandlerNavRequestSelectsSidebarEntry(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	root := doPage(mux, "1:unassigned:1", httplib.NavPath("/dashboard/filesystem"))
	if root.Code != http.StatusOK {
		t.Fatalf("nav root: status %d: %s", root.Code, root.Body.String())
	}
	if !strings.Contains(root.Body.String(), `href="/dashboard/filesystem" active>Contents</lariv-sidebar-menu-item>`) {
		t.Fatalf("nav root should select Contents: %s", root.Body.String())
	}
	if strings.Contains(root.Body.String(), `href="/dashboard/filesystem/permissions" active`) {
		t.Fatalf("nav root should not select Permissions: %s", root.Body.String())
	}

	perms := doPage(mux, "1:unassigned:1", httplib.NavPath("/dashboard/filesystem/permissions"))
	if perms.Code != http.StatusOK {
		t.Fatalf("nav permissions: status %d: %s", perms.Code, perms.Body.String())
	}
	if !strings.Contains(perms.Body.String(), `href="/dashboard/filesystem/permissions" active>Permissions</lariv-sidebar-menu-item>`) {
		t.Fatalf("nav permissions should select Permissions: %s", perms.Body.String())
	}

	detail := doPage(mux, "1:staff:0", httplib.NavPath("/dashboard/filesystem/"+itoa64(s.notes.ID)))
	if detail.Code != http.StatusOK {
		t.Fatalf("nav detail: status %d: %s", detail.Code, detail.Body.String())
	}
	want := `href="/dashboard/filesystem/` + itoa64(s.notes.ID) + `" active>Contents</lariv-sidebar-menu-item>`
	if !strings.Contains(detail.Body.String(), want) {
		t.Fatalf("nav detail should select that item's Contents: %s", detail.Body.String())
	}
}

// The root's detail page lists the top-level folders.
func TestHandlerRootPageListsTopFolders(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("root: status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "docs") || !strings.Contains(rec.Body.String(), `label="Total size"`) {
		t.Fatalf("root page should show the docs folder and the total size: %s", rec.Body.String())
	}
}

// Each node's menu holds a Contents entry that links to that node's detail page. The open item's
// entry is active.
func TestHandlerSidebarLinksEachNodeContents(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := doPage(mux, "1:staff:0", "/dashboard/filesystem/"+itoa64(s.notes.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("file detail: status %d: %s", rec.Code, rec.Body.String())
	}
	detailOf := func(n Node) string { return `href="/dashboard/filesystem/` + itoa64(n.ID) + `"` }
	rest := rec.Body.String()
	order := []string{
		`<lariv-sidebar-menu title="notes.txt">`,
		detailOf(s.notes) + ` active>Contents</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu title="deep">`,
		detailOf(s.deep) + `>Contents</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu title="sub">`,
		detailOf(s.sub) + `>Contents</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu title="docs">`,
		detailOf(s.docs) + `>Contents</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu title="Filesystem">`,
	}
	for _, want := range order {
		at := strings.Index(rest, want)
		if at < 0 {
			t.Fatalf("sidebar missing %s after the previous menu", want)
		}
		rest = rest[at+len(want):]
	}
}

// The sidebar stacks one menu per item: the open file, then each ancestor with its own entries,
// the parent first, then the root. The owner can upload into each folder, so each folder's menu
// holds its upload entry.
func TestHandlerSidebarStacksAncestorMenusInOrder(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := doPage(mux, "1:staff:0", "/dashboard/filesystem/"+itoa64(s.notes.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("file detail: status %d: %s", rec.Code, rec.Body.String())
	}
	// Each string must appear after the one before it, so the search moves forward from each match.
	rest := rec.Body.String()
	order := []string{
		`<lariv-sidebar-menu title="notes.txt">`,
		`<lariv-sidebar-menu title="deep">`,
		`Upload files`,
		`<lariv-sidebar-menu title="sub">`,
		`Upload files`,
		`<lariv-sidebar-menu title="docs">`,
		`Upload files`,
		`<lariv-sidebar-menu title="Filesystem">`,
	}
	for _, want := range order {
		at := strings.Index(rest, want)
		if at < 0 {
			t.Fatalf("sidebar missing %s after the previous menu", want)
		}
		rest = rest[at+len(want):]
	}
}

// A hidden ancestor's name and details stay out of the sidebar of a folder the viewer can open.
func TestHandlerSidebarHidesInaccessibleAncestors(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	owner := int64(1)
	ctx := context.Background()
	vault, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "vault", IsDirectory: true, Owner: &owner, Permissions: 0})
	if err != nil {
		t.Fatal(err)
	}
	open, err := Create(ctx, testModel(t), pool, store, &vault, NewNode{Name: "open", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatal(err)
	}
	mux := mountRoutes(t, app)

	rec := doPage(mux, "2:staff:0", "/dashboard/filesystem/"+itoa64(open.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("open folder: status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `<lariv-sidebar-menu title="open">`) {
		t.Fatalf("document page should render the sidebar: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "vault") {
		t.Fatalf("hidden ancestor name reached the page: %s", rec.Body.String())
	}
}

func TestHandlerDetailShowsContentEditor(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/"+itoa64(s.notes.ID), nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "hello") || !strings.Contains(rec.Body.String(), "lariv-input-code-textarea") {
		t.Fatalf("owner should get the text editor with the file contents")
	}
}

func TestHandlerMoveIntoDescendantIsUnprocessable(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	body, ct := formBody(url.Values{"destination_id": {itoa64(s.deep.ID)}})
	rec := do(mux, "1:staff:0", http.MethodPost, "/dashboard/filesystem/"+itoa64(s.docs.ID)+"/move", body, ct)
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
	rec := do(mux, "1:staff:0", http.MethodPost, "/dashboard/filesystem/create/in/"+itoa64(s.deep.ID), body, ct)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: status %d: %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/dashboard/filesystem/"+itoa64(s.deep.ID) {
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
	rec := do(mux, "1:staff:0", http.MethodPost, "/dashboard/filesystem/upload/in/"+itoa64(s.sub.ID), body, ct)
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

	rec := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/"+itoa64(s.docs.ID)+"/download", nil, "")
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

func TestHandlerPickerBrowsesNestedFoldersAndExcludes(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rec := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/move-select?for=destination", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("root picker: status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`views="Grid,list"`,
		`up-href=""`,
		`select-label="Use Filesystem root"`,
		`href="/dashboard/filesystem/create?for=destination"`,
		`for="destination" value="` + itoa64(s.docs.ID) + `" display="docs"`,
		`<a href="/dashboard/filesystem/move-select/in/` + itoa64(s.docs.ID) + `?for=destination" data-lariv-reload>docs</a>`,
		`<span>Directory</span>`,
		`<span>5 B</span>`,
		`<span>Ada</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("root picker missing %s: %s", want, body)
		}
	}
	// Root picker only lists direct children, not flattened nested folders.
	if strings.Contains(body, "docs/sub") || strings.Contains(body, ">deep<") {
		t.Fatalf("root picker should not flatten nested folders: %s", body)
	}

	// Navigating into docs lists sub and shows breadcrumbs and current-folder select.
	inDocs := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/move-select/in/"+itoa64(s.docs.ID)+"?for=destination", nil, "")
	if inDocs.Code != http.StatusOK {
		t.Fatalf("docs picker: status %d: %s", inDocs.Code, inDocs.Body.String())
	}
	docsBody := inDocs.Body.String()
	for _, want := range []string{
		`up-href="/dashboard/filesystem/move-select?for=destination"`,
		`select-label="Use docs"`,
		`current-id="` + itoa64(s.docs.ID) + `"`,
		`current-display="docs"`,
		`<lariv-breadcrumbs-item href="/dashboard/filesystem/move-select?for=destination">Filesystem</lariv-breadcrumbs-item>`,
		`<lariv-breadcrumbs-item current>docs</lariv-breadcrumbs-item>`,
		`href="/dashboard/filesystem/create/in/` + itoa64(s.docs.ID) + `?for=destination"`,
		`<a href="/dashboard/filesystem/move-select/in/` + itoa64(s.sub.ID) + `?for=destination" data-lariv-reload>sub</a>`,
	} {
		if !strings.Contains(docsBody, want) {
			t.Errorf("docs picker missing %s: %s", want, docsBody)
		}
	}

	// Exclude drops sub (and its descendants) from folder listing, search, and direct open.
	exDocs := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/move-select/in/"+itoa64(s.docs.ID)+"?for=destination&exclude="+itoa64(s.sub.ID), nil, "")
	if strings.Contains(exDocs.Body.String(), ">sub<") {
		t.Fatalf("excluded folder still offered: %s", exDocs.Body.String())
	}
	exSearch := do(mux, "1:staff:0", "QUERY", "/dashboard/filesystem/move-select?for=destination&exclude="+itoa64(s.sub.ID), strings.NewReader("q=deep"), "application/x-www-form-urlencoded")
	if strings.Contains(exSearch.Body.String(), ">deep<") {
		t.Fatalf("excluded descendant returned by Lucene search: %s", exSearch.Body.String())
	}
	exOpen := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/move-select/in/"+itoa64(s.sub.ID)+"?for=destination&exclude="+itoa64(s.sub.ID), nil, "")
	if exOpen.Code != http.StatusUnprocessableEntity {
		t.Fatalf("opening excluded folder: status %d, want 422", exOpen.Code)
	}
}

func TestHandlerFilePickerShowsDirectoriesToNavigateAndFilesToSelect(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	rootRec := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/file-select?for=file_id", nil, "")
	if rootRec.Code != http.StatusOK {
		t.Fatalf("file picker root: status %d: %s", rootRec.Code, rootRec.Body.String())
	}
	rootBody := rootRec.Body.String()
	if strings.Contains(rootBody, `select-label=`) && !strings.Contains(rootBody, `select-label=""`) {
		t.Fatalf("file picker should not offer selecting the current directory: %s", rootBody)
	}
	if strings.Contains(rootBody, `for="file_id" value="`+itoa64(s.docs.ID)+`"`) {
		t.Fatalf("directory row in file picker must not be selectable: %s", rootBody)
	}
	if !strings.Contains(rootBody, `<lariv-table-row href="/dashboard/filesystem/file-select/in/`+itoa64(s.docs.ID)+`?for=file_id"><a href="/dashboard/filesystem/file-select/in/`+itoa64(s.docs.ID)+`?for=file_id" data-lariv-reload>docs</a>`) {
		t.Fatalf("directory row in file picker should navigate in place: %s", rootBody)
	}

	deepRec := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/file-select/in/"+itoa64(s.deep.ID)+"?for=file_id", nil, "")
	if deepRec.Code != http.StatusOK {
		t.Fatalf("file picker deep: status %d: %s", deepRec.Code, deepRec.Body.String())
	}
	deepBody := deepRec.Body.String()
	if !strings.Contains(deepBody, `up-href="/dashboard/filesystem/file-select/in/`+itoa64(s.sub.ID)+`?for=file_id"`) {
		t.Fatalf("file picker deep missing up-href to parent folder: %s", deepBody)
	}
	if !strings.Contains(deepBody, `for="file_id" value="`+itoa64(s.notes.ID)+`" display="docs/sub/deep/notes.txt"`) {
		t.Fatalf("file row in file picker missing selectable attrs: %s", deepBody)
	}
	if !strings.Contains(deepBody, `<span>notes.txt</span>`) {
		t.Fatalf("file row in file picker should show file name: %s", deepBody)
	}
}

func TestHandlerPickerSearchAndInvalidLucene(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	qBody, ct := formBody(url.Values{"q": {"notes"}})
	rec := do(mux, "1:staff:0", "QUERY", "/dashboard/filesystem/file-select?for=file_id&multi=1", qBody, ct)
	if rec.Code != http.StatusOK {
		t.Fatalf("picker search: status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "notes.txt") || !strings.Contains(rec.Body.String(), `name="multi" value="1"`) {
		t.Fatalf("picker search should find nested file and preserve multi: %s", rec.Body.String())
	}

	badBody, ct := formBody(url.Values{"q": {"(("}})
	bad := do(mux, "1:staff:0", "QUERY", "/dashboard/filesystem/file-select?for=file_id", badBody, ct)
	if bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad lucene query: status %d, want 422", bad.Code)
	}
	if !strings.Contains(bad.Body.String(), `<lariv-container-error slot="inputs"`) {
		t.Fatalf("bad lucene query should render error container: %s", bad.Body.String())
	}
}

func TestHandlerDirectorySearchStaysInsideDirectory(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	ctx := context.Background()
	owner := int64(1)
	other, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "other", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create other: %v", err)
	}
	for _, name := range []string{"outside.txt", "notes_outside.txt"} {
		if _, err := Create(ctx, testModel(t), pool, store, &other, NewNode{
			Name:        name,
			Filename:    name,
			File:        strings.NewReader("outside"),
			Owner:       &owner,
			Permissions: ForFile(),
		}); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	mux := mountRoutes(t, app)

	qBody, ct := formBody(url.Values{"q": {"notes"}})
	rec := do(mux, "1:staff:0", "QUERY", "/dashboard/filesystem/"+itoa64(s.docs.ID), qBody, ct)
	if rec.Code != http.StatusOK {
		t.Fatalf("folder search: status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "notes.txt") || strings.Contains(body, "notes_outside.txt") {
		t.Fatalf("folder search should only include inside matches: %s", body)
	}

	selfBody, ct := formBody(url.Values{"q": {"docs"}})
	selfRec := do(mux, "1:staff:0", "QUERY", "/dashboard/filesystem/"+itoa64(s.docs.ID), selfBody, ct)
	if selfRec.Code != http.StatusOK {
		t.Fatalf("folder self search: status %d: %s", selfRec.Code, selfRec.Body.String())
	}
	if strings.Contains(selfRec.Body.String(), `value="`+itoa64(s.docs.ID)+`"`) {
		t.Fatalf("folder search should not return the folder itself: %s", selfRec.Body.String())
	}

	pickBody, ct := formBody(url.Values{"q": {"notes"}})
	pickRec := do(mux, "1:staff:0", "QUERY", "/dashboard/filesystem/file-select/in/"+itoa64(s.docs.ID)+"?for=file_id", pickBody, ct)
	if pickRec.Code != http.StatusOK {
		t.Fatalf("picker folder search: status %d: %s", pickRec.Code, pickRec.Body.String())
	}
	pickResp := pickRec.Body.String()
	if !strings.Contains(pickResp, "notes.txt") || strings.Contains(pickResp, "notes_outside.txt") {
		t.Fatalf("picker folder search should only include inside matches: %s", pickResp)
	}
}

func TestHandlerPickerHidesUnreadableAncestorsInBreadcrumbs(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	owner := int64(1)
	ctx := context.Background()
	vault, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "vault", IsDirectory: true, Owner: &owner, Permissions: 0})
	if err != nil {
		t.Fatal(err)
	}
	open, err := Create(ctx, testModel(t), pool, store, &vault, NewNode{Name: "open", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatal(err)
	}
	mux := mountRoutes(t, app)

	rec := do(mux, "2:staff:0", http.MethodGet, "/dashboard/filesystem/select/in/"+itoa64(open.ID)+"?for=parent", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("picker in open: status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "vault") || !strings.Contains(body, "<lariv-breadcrumbs-item>...</lariv-breadcrumbs-item>") {
		t.Fatalf("picker breadcrumbs leak or omit collapsed ancestor: %s", body)
	}
	if !strings.Contains(body, `up-href="/dashboard/filesystem/select?for=parent"`) {
		t.Fatalf("picker up-href should skip hidden parent and link to root: %s", body)
	}
}

func TestHandlerPickerCreateFromModalReturnsCreated(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	body, ct := formBody(url.Values{"name": {"added"}})
	rec := do(mux, "1:staff:0", http.MethodPost, "/dashboard/filesystem/create/in/"+itoa64(s.deep.ID)+"?for=destination", body, ct)
	if rec.Code != http.StatusOK {
		t.Fatalf("create in picker: status %d: %s", rec.Code, rec.Body.String())
	}
	got := rec.Body.String()
	if !strings.Contains(got, `<lariv-fk-created`) || !strings.Contains(got, `for="destination"`) || !strings.Contains(got, `display="added"`) {
		t.Fatalf("create in picker should fill the field: %s", got)
	}
	if rec.Header().Get("Location") != "" {
		t.Fatalf("picker create redirected to %s", rec.Header().Get("Location"))
	}

	refreshBody, refreshCT := formBody(url.Values{"name": {"kept"}})
	refresh := do(mux, "1:staff:0", http.MethodPost, "/dashboard/filesystem/create/in/"+itoa64(s.deep.ID)+"?picker=1", refreshBody, refreshCT)
	if refresh.Code != http.StatusOK || !strings.Contains(refresh.Body.String(), "<lariv-fs-picker refresh></lariv-fs-picker>") {
		t.Fatalf("picker=1 without for should still refresh: status %d: %s", refresh.Code, refresh.Body.String())
	}
}

func TestFolderChoicesJSONFlattensAndExcludes(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	d := deps{app: app, model: m, pool: pool, store: store, actor: usersLib.Actor{UserID: 1}}

	allJSON, err := d.folderChoicesJSON(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`["0","Filesystem root"]`, `"docs/sub/deep"`} {
		if !strings.Contains(allJSON, want) {
			t.Fatalf("folderChoicesJSON missing %s: %s", want, allJSON)
		}
	}

	excludedJSON, err := d.folderChoicesJSON(context.Background(), &s.sub)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(excludedJSON, "docs/sub") {
		t.Fatalf("folderChoicesJSON kept excluded subtree: %s", excludedJSON)
	}
}

func TestHandlerRootPermissionsAdminOnly(t *testing.T) {
	pool := setupDB(t)
	app, _ := newDBApp(t, pool)
	mux := mountRoutes(t, app)

	if rec := do(mux, "1:staff:0", http.MethodGet, "/dashboard/filesystem/permissions", nil, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("plain user: status %d, want 403", rec.Code)
	}
	if rec := do(mux, "1:"+usersLib.RoleUnassigned+":0", http.MethodGet, "/dashboard/filesystem", nil, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned root: status %d, want 403", rec.Code)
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

func TestHandlerPermissionsRoleDropdownAndValidation(t *testing.T) {
	pool := setupDB(t)
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	mux := mountRoutes(t, app)

	getRec := do(mux, "1:superuser:1", http.MethodGet, "/dashboard/filesystem/permissions", nil, "")
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET root permissions: status %d: %s", getRec.Code, getRec.Body.String())
	}
	getBody := getRec.Body.String()
	for _, want := range []string{
		`<lariv-input-select name="role" label="Role"`,
		`<option value="" selected>None</option>`,
		`<option value="superuser"`,
		`<option value="unassigned"`,
		`<option value="admin"`,
	} {
		if !strings.Contains(getBody, want) {
			t.Errorf("root permissions missing %s: %s", want, getBody)
		}
	}
	if strings.Contains(getBody, `<lariv-input-text name="role"`) {
		t.Fatalf("root permissions rendered plain text role input: %s", getBody)
	}

	badBody, ct := formBody(url.Values{"role": {"random_text"}})
	badRec := do(mux, "1:superuser:1", http.MethodPost, "/dashboard/filesystem/permissions", badBody, ct)
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid root role: status %d, want 422", badRec.Code)
	}
	if !strings.Contains(badRec.Body.String(), "choose a valid role") {
		t.Fatalf("invalid root role error missing: %s", badRec.Body.String())
	}

	okBody, ct := formBody(url.Values{"role": {"admin"}})
	okRec := do(mux, "1:superuser:1", http.MethodPost, "/dashboard/filesystem/permissions", okBody, ct)
	if okRec.Code != http.StatusSeeOther {
		t.Fatalf("valid root role: status %d: %s", okRec.Code, okRec.Body.String())
	}
	prefs, err := LoadPreferences(context.Background(), pool)
	if err != nil || prefs.Role == nil || *prefs.Role != "admin" {
		t.Fatalf("persisted root role = %v, err = %v, want admin", prefs.Role, err)
	}

	clearBody, ct := formBody(url.Values{"role": {""}})
	clearRec := do(mux, "1:superuser:1", http.MethodPost, "/dashboard/filesystem/permissions", clearBody, ct)
	if clearRec.Code != http.StatusSeeOther {
		t.Fatalf("clear root role: status %d: %s", clearRec.Code, clearRec.Body.String())
	}
	prefs, err = LoadPreferences(context.Background(), pool)
	if err != nil || prefs.Role != nil {
		t.Fatalf("cleared root role = %v, err = %v, want nil", prefs.Role, err)
	}

	nodeBadBody, ct := formBody(url.Values{"role": {"random_text"}})
	nodeBadRec := do(mux, "1:superuser:1", http.MethodPost, "/dashboard/filesystem/"+itoa64(s.docs.ID)+"/permissions", nodeBadBody, ct)
	if nodeBadRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid node role: status %d, want 422", nodeBadRec.Code)
	}
	if !strings.Contains(nodeBadRec.Body.String(), "choose a valid role") {
		t.Fatalf("invalid node role error missing: %s", nodeBadRec.Body.String())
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
	reader := usersLib.Actor{UserID: 2}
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
	return slices.Contains(list, want)
}
