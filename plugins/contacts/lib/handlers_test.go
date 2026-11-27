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

func TestAppTileAndModelRegistered(t *testing.T) {
	app := newTestApp(t)
	tile, ok := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.contacts")
	if !ok {
		t.Fatal("missing dashboard.apps[lariv.contacts]")
	}
	if tile.VerboseName != "Contacts" || tile.Route != "GET /dashboard/contacts" {
		t.Errorf("unexpected tile: %+v", tile)
	}
	if tile.Icon != "address-book" {
		t.Errorf("unexpected tile icon: %q", tile.Icon)
	}
	if _, err := Model(app); err != nil {
		t.Fatalf("Model: %v", err)
	}
}

func TestGuardsRejectUnauthenticatedAndDisallowedRoles(t *testing.T) {
	app := newTestApp(t)
	h := routeHandler(t, app, nameList)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/contacts", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated status = %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/dashboard/contacts", nil)
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("viewer role status = %d, want 403", rec.Code)
	}
}

func TestCreateFormAnd422ValidationWithoutDoubleModal(t *testing.T) {
	app := newTestApp(t)

	// GET create form as partial fetch wraps in <lariv-modal>.
	getPartialH := routeHandler(t, app, nameCreate+"_partial")
	req := httptest.NewRequest(http.MethodGet, "/partials/dashboard/contacts/create", nil)
	req.Header.Set("X-Test-User", "1:admin:0")
	rec := httptest.NewRecorder()
	getPartialH.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET create status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<lariv-modal>") {
		t.Errorf("expected <lariv-modal> on partial GET create")
	}
	if !strings.Contains(body, `href="/dashboard/companies/pick?for=company"`) {
		t.Errorf("expected company picker href in create form, got:\n%s", body)
	}
	if strings.Contains(body, "<svg") {
		t.Errorf("unexpected inline <svg> in create form")
	}

	// GET create form as full document injects scripts in <head> and omits <lariv-modal>.
	getH := routeHandler(t, app, nameCreate)
	reqDoc := httptest.NewRequest(http.MethodGet, "/dashboard/contacts/create", nil)
	reqDoc.Header.Set("X-Test-User", "1:admin:0")
	recDoc := httptest.NewRecorder()
	getH.ServeHTTP(recDoc, reqDoc)
	if recDoc.Code != http.StatusOK {
		t.Fatalf("GET create doc status = %d, want 200", recDoc.Code)
	}
	docBody := recDoc.Body.String()
	if !strings.Contains(docBody, "data-lariv-routes") {
		t.Errorf("expected data-lariv-routes in full document <head>")
	}
	if strings.Contains(docBody, "<lariv-modal>") {
		t.Errorf("unexpected <lariv-modal> in full document GET create")
	}

	// POST create with empty name returns 422 without <lariv-modal>.
	postH := routeHandler(t, app, nameCreateSubmit)
	form := url.Values{"name": {"   "}}
	reqPost := httptest.NewRequest(http.MethodPost, "/dashboard/contacts/create", strings.NewReader(form.Encode()))
	reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqPost.Header.Set("X-Test-User", "1:admin:0")
	reqPost.Header.Set("Sec-Fetch-Dest", "empty")
	recPost := httptest.NewRecorder()
	postH.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid create status = %d, want 422", recPost.Code)
	}
	postBody := recPost.Body.String()
	if strings.Contains(postBody, "<lariv-modal>") {
		t.Errorf("422 POST error must not wrap in a second <lariv-modal>")
	}
	if !strings.Contains(postBody, "name is required") {
		t.Errorf("expected validation error message in 422 response, got:\n%s", postBody)
	}
}
