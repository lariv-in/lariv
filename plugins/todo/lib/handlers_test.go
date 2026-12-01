package lib

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/todo/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func routeHandler(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes map missing")
	}
	key, err := httplib.Key(app, routeOwner, name)
	if err != nil {
		t.Fatalf("httplib.Key(%s): %v", name, err)
	}
	getter, ok := (*routes)[key]
	if !ok {
		t.Fatalf("route %s missing", key)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatalf("getter(%s): %v", key, err)
	}
	return route.Handler
}

func TestAppTileRoutesAndModels(t *testing.T) {
	app := newTestApp(t)
	tile, ok := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_todo")
	if !ok {
		t.Fatal("missing dashboard.apps[p_todo]")
	}
	if tile.VerboseName != "ToDo" || tile.Icon != "circle-check" || tile.Route != "GET /dashboard/todo" {
		t.Fatalf("unexpected tile: %+v", tile)
	}
	if _, err := pageModel(app); err != nil {
		t.Fatal(err)
	}
	if _, ok := app.GetItem[*Hub]("todo", "hub"); !ok {
		t.Fatal("missing todo.hub")
	}
	for _, name := range []string{nameList, nameList + "_partial", nameList + "_nav", nameListQuery, nameDetail, nameWS} {
		if _, err := httplib.Key(app, routeOwner, name); err != nil {
			t.Errorf("missing route %s: %v", name, err)
		}
	}
	if _, err := httplib.Key(app, routeOwner, nameWS+"_partial"); err == nil {
		t.Fatal("websocket route must not have a partial twin")
	}
}

func TestGuardsRejectUnauthenticatedAndDisallowedRoles(t *testing.T) {
	app := newTestApp(t)
	h := routeHandler(t, app, nameList)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/todo", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated status = %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/dashboard/todo", nil)
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("viewer role status = %d, want 403", rec.Code)
	}
}

func TestCreateFormAnd422ValidationWithoutDoubleModal(t *testing.T) {
	app := newTestApp(t)

	getPartialH := routeHandler(t, app, nameCreate+"_partial")
	req := httptest.NewRequest(http.MethodGet, "/partials/dashboard/todo/create", nil)
	req.Header.Set("X-Test-User", "1:admin:0")
	rec := httptest.NewRecorder()
	getPartialH.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET create status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<lariv-modal>") {
		t.Errorf("expected <lariv-modal> on partial GET create")
	}
	if strings.Contains(body, "<svg") {
		t.Errorf("unexpected inline <svg> in create form")
	}

	getH := routeHandler(t, app, nameCreate)
	reqDoc := httptest.NewRequest(http.MethodGet, "/dashboard/todo/create", nil)
	reqDoc.Header.Set("X-Test-User", "1:unassigned:0")
	recDoc := httptest.NewRecorder()
	getH.ServeHTTP(recDoc, reqDoc)
	if recDoc.Code != http.StatusOK {
		t.Fatalf("GET create doc status = %d, want 200", recDoc.Code)
	}
	docBody := recDoc.Body.String()
	if !strings.Contains(docBody, "data-lariv-routes") {
		t.Errorf("expected data-lariv-routes in full document")
	}
	if strings.Contains(docBody, "<lariv-modal>") {
		t.Errorf("unexpected <lariv-modal> in full document GET create")
	}
	if !strings.Contains(docBody, "<lariv-sidebar-menu") {
		t.Errorf("expected sidebar menu")
	}

	postH := routeHandler(t, app, nameCreateSubmit)
	form := url.Values{"title": {"   "}}
	reqPost := httptest.NewRequest(http.MethodPost, "/dashboard/todo/create", strings.NewReader(form.Encode()))
	reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqPost.Header.Set("X-Test-User", "1:admin:0")
	recPost := httptest.NewRecorder()
	postH.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid create status = %d, want 422; body %s", recPost.Code, recPost.Body.String())
	}
	postBody := recPost.Body.String()
	if strings.Contains(postBody, "<lariv-modal>") {
		t.Errorf("422 POST error must not wrap in a second <lariv-modal>")
	}
	if !strings.Contains(postBody, "Title is required.") {
		t.Errorf("expected validation error, got:\n%s", postBody)
	}

	editPost := routeHandler(t, app, nameEditSubmit)
	reqEdit := httptest.NewRequest(http.MethodPost, "/dashboard/todo/4/edit", strings.NewReader(form.Encode()))
	reqEdit.SetPathValue("id", "4")
	reqEdit.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqEdit.Header.Set("X-Test-User", "1:admin:0")
	recEdit := httptest.NewRecorder()
	editPost.ServeHTTP(recEdit, reqEdit)
	if recEdit.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid edit status = %d, want 422", recEdit.Code)
	}
	if strings.Contains(recEdit.Body.String(), "<lariv-modal>") {
		t.Errorf("422 edit must not wrap in <lariv-modal>")
	}
}

func TestListDocumentMarkup(t *testing.T) {
	app := newTestApp(t)
	model, err := pageModel(app)
	if err != nil {
		t.Fatal(err)
	}
	cols, enabled, encoded := webcomponents.ParseColumns("", pageColumnSpecs)
	view := buildListView(app, model, []Page{{ID: 3, Title: "Errands"}}, 40, "", "", 1, 25, "", cols, enabled, encoded)
	page := fragments.Page{
		Title:   "ToDo",
		Crumbs:  []fragments.Crumb{{Label: "ToDo"}},
		Sidebar: listSidebar(app, true),
		Main:    fragments.ListPage(view),
	}
	req := httptest.NewRequest(http.MethodGet, "/dashboard/todo", nil)
	rec := httptest.NewRecorder()
	renderPage(app, rec, req, http.StatusOK, page)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`storage-key="todo-pages"`,
		"<lariv-codemirror-singleline",
		"<lariv-table-enabled-columns",
		"<lariv-table-pagination",
		"<lariv-sidebar-menu",
		`href="/dashboard/todo/3"`,
		"data-lariv-routes",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(body, "<svg") {
		t.Errorf("unexpected inline svg")
	}
	head := body
	if i := strings.Index(body, "</head>"); i >= 0 {
		head = body[:i]
	}
	if !strings.Contains(head, "<script") {
		t.Errorf("expected scripts in head")
	}
}
