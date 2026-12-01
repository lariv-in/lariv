package lib

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/companies/lib/fragments"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestRoutesAndServicesInstalled(t *testing.T) {
	app := newTestApp(t)

	for _, name := range []string{
		nameList, nameListQuery, nameCreate, nameCreateSubmit,
		nameSelect, nameSelectQuery, nameDetail, nameEdit, nameEditSubmit,
		nameDelete, nameDeleteSubmit,
	} {
		if _, err := httplib.Key(app, routeOwner, name); err != nil {
			t.Errorf("missing route %q: %v", name, err)
		}
	}

	tile, ok := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.companies")
	if !ok {
		t.Fatal("missing dashboard.apps[lariv.companies]")
	}
	if tile.VerboseName != "Companies" || tile.Icon != "building" {
		t.Errorf("unexpected tile: %+v", tile)
	}

	if _, ok := app.GetItem[CreateCompanyFunc]("companies", "services", "create_company"); !ok {
		t.Error("missing create_company service")
	}
	if _, ok := app.GetItem[UpdateCompanyFunc]("companies", "services", "update_company"); !ok {
		t.Error("missing update_company service")
	}
	if _, ok := app.GetItem[DeleteCompanyFunc]("companies", "services", "delete_company"); !ok {
		t.Error("missing delete_company service")
	}
	if _, ok := app.GetItem[GetCompanyFunc]("companies", "services", "get_company"); !ok {
		t.Error("missing get_company service")
	}
	if _, ok := app.GetItem[SearchCompaniesFunc]("companies", "services", "search_companies"); !ok {
		t.Error("missing search_companies service")
	}
}

func TestRoleAuthorization(t *testing.T) {
	app := newTestApp(t)
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes map missing")
	}
	key, err := httplib.Key(app, routeOwner, nameCreate)
	if err != nil {
		t.Fatalf("route key: %v", err)
	}
	route, err := (*routes)[key](app)
	if err != nil {
		t.Fatalf("resolve route: %v", err)
	}

	// Unauthenticated -> 401
	req := httptest.NewRequest(http.MethodGet, routePath(app, nameCreate), nil)
	rec := httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated status = %d, want 401", rec.Code)
	}

	// Custom unknown role -> 403
	req = httptest.NewRequest(http.MethodGet, routePath(app, nameCreate), nil)
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec = httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("viewer role status = %d, want 403", rec.Code)
	}

	// Unassigned role -> 403
	req = httptest.NewRequest(http.MethodGet, routePath(app, nameCreate), nil)
	req.Header.Set("X-Test-User", "1:"+usersLib.RoleUnassigned+":0")
	rec = httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("unassigned role status = %d, want 403", rec.Code)
	}

	// Admin role -> 200
	req = httptest.NewRequest(http.MethodGet, routePath(app, nameCreate), nil)
	req.Header.Set("X-Test-User", "1:"+usersLib.RoleAdmin+":0")
	rec = httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("admin role status = %d, want 200", rec.Code)
	}
}

func TestRequestValuesMultipartQuery(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("q", "name:Acme")
	_ = mw.WriteField("columns", "name,city")
	_ = mw.Close()

	req := httptest.NewRequest(httplib.MethodQuery, "/dashboard/companies", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	vals := requestValues(req)
	if got := vals.Get("q"); got != "name:Acme" {
		t.Errorf("q = %q, want name:Acme", got)
	}
	if got := vals.Get("columns"); got != "name,city" {
		t.Errorf("columns = %q, want name,city", got)
	}
}

func TestCreateModalWrappingAnd422(t *testing.T) {
	app := newTestApp(t)
	if _, err := httplib.Mount(app, "filesystem", "file_select", http.MethodGet, "/dashboard/filesystem/file-select", func(_ *core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }), nil
	}); err != nil {
		t.Fatalf("mount filesystem.file_select: %v", err)
	}
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")

	// Partial GET -> wrapped in <lariv-modal>
	getKey, _ := httplib.Key(app, routeOwner, nameCreate+"_partial")
	getRoute, err := (*routes)[getKey](app)
	if err != nil {
		t.Fatalf("resolve get route: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, httplib.PartialPath(routePath(app, nameCreate)), nil)
	req.Header.Set("X-Test-User", "1:admin:0")
	rec := httptest.NewRecorder()
	getRoute.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET create status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<lariv-modal>") {
		t.Errorf("expected <lariv-modal> in partial GET, got:\n%s", body)
	}
	if !strings.Contains(body, `id="logo"`) || !strings.Contains(body, `href="/dashboard/filesystem/file-select?for=logo"`) {
		t.Errorf("logo picker must target the logo field, got:\n%s", body)
	}

	// POST with empty name -> 422 without <lariv-modal>
	postKey, _ := httplib.Key(app, routeOwner, nameCreateSubmit)
	postRoute, err := (*routes)[postKey](app)
	if err != nil {
		t.Fatalf("resolve post route: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, routePath(app, nameCreateSubmit)+"?for=company", strings.NewReader("name="))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:0")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec = httptest.NewRecorder()
	postRoute.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST create empty name status = %d, want 422", rec.Code)
	}
	body = rec.Body.String()
	if strings.Contains(body, "<lariv-modal>") {
		t.Errorf("422 POST must not wrap in <lariv-modal>, got:\n%s", body)
	}
	if !strings.Contains(body, "name is required") {
		t.Errorf("expected validation error in body, got:\n%s", body)
	}
	if !strings.Contains(body, "for=company") {
		t.Errorf("422 form dropped the picker target:\n%s", body)
	}
}

func TestAfterCreateHookOrdering(t *testing.T) {
	app := newTestApp(t)
	var order []string
	app.SetItem(AfterCreateFunc(func(_ context.Context, companyID int64) error {
		order = append(order, "b")
		return nil
	}), busNamespace, busAfterCreate, "b")
	app.SetItem(AfterCreateFunc(func(_ context.Context, companyID int64) error {
		order = append(order, "a")
		return nil
	}), busNamespace, busAfterCreate, "a")

	if err := runAfterCreate(app, context.Background(), 42); err != nil {
		t.Fatalf("runAfterCreate: %v", err)
	}
	if strings.Join(order, ",") != "a,b" {
		t.Errorf("hook order = %v, want [a b]", order)
	}
}

func TestDocumentShellHasSidebar(t *testing.T) {
	app := newTestApp(t)
	d := deps{app: app}
	crumbs := []fragments.Crumb{{Label: "Companies"}}
	page := d.page("Companies", crumbs, d.listSidebar(), fragments.ListPage(fragments.ListView{
		Action: routePath(app, nameList),
	}), false)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, routePath(app, nameList), nil)
	renderPage(app, rec, req, http.StatusOK, page)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	// /nav/... returns <lariv-layout-sidebar slot="main" data-lariv-title="..."> without topbar/DOCTYPE.
	navRec := httptest.NewRecorder()
	navReq := httptest.NewRequest(http.MethodGet, httplib.NavPath(routePath(app, nameList)), nil)
	renderPage(app, navRec, navReq, http.StatusOK, page)
	if navRec.Code != http.StatusOK {
		t.Fatalf("nav status = %d, want 200: %s", navRec.Code, navRec.Body.String())
	}
	navHTML := navRec.Body.String()
	if strings.Contains(navHTML, "<lariv-layout-topbar>") || strings.Contains(navHTML, "<!DOCTYPE") {
		t.Errorf("nav response should not include topbar or DOCTYPE:\n%s", navHTML)
	}
	if !strings.Contains(navHTML, `<lariv-layout-sidebar slot="main" data-lariv-title="Companies - Lariv">`) {
		t.Errorf("nav response missing sidebar shell with data-lariv-title:\n%s", navHTML)
	}
	html := rec.Body.String()
	for _, want := range []string{
		`<lariv-layout-sidebar slot="main"`,
		`<div slot="sidebar">`,
		`<lariv-sidebar-menu title="Companies">`,
		`<lariv-sidebar-menu-item href="/dashboard/companies" active>`,
		`lariv-layout-sidebar.js`,
		`lariv-sidebar-menu.js`,
		`lariv-sidebar-menu-item.js`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in rendered document:\n%s", want, html)
		}
	}
}

func TestDetailShellHasSidebar(t *testing.T) {
	app := newTestApp(t)
	d := deps{app: app}
	c := Company{ID: 1, Name: "Acme"}
	crumbs := []fragments.Crumb{
		{Label: "Companies", Href: routePath(app, nameList)},
		{Label: c.Name},
	}
	page := d.page(c.Name, crumbs, d.detailSidebar(c), fragments.DetailPage(fragments.DetailView{
		IDText: "1",
		Name:   "Acme",
	}), false)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, routePath(app, nameDetail, "1"), nil)
	renderPage(app, rec, req, http.StatusOK, page)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	// /nav/... returns <lariv-layout-sidebar slot="main" data-lariv-title="..."> without topbar/DOCTYPE.
	navRec := httptest.NewRecorder()
	navReq := httptest.NewRequest(http.MethodGet, httplib.NavPath(routePath(app, nameList)), nil)
	renderPage(app, navRec, navReq, http.StatusOK, page)
	if navRec.Code != http.StatusOK {
		t.Fatalf("nav status = %d, want 200: %s", navRec.Code, navRec.Body.String())
	}
	navHTML := navRec.Body.String()
	if strings.Contains(navHTML, "<lariv-layout-topbar>") || strings.Contains(navHTML, "<!DOCTYPE") {
		t.Errorf("nav response should not include topbar or DOCTYPE:\n%s", navHTML)
	}
	if !strings.Contains(navHTML, `<lariv-layout-sidebar slot="main" data-lariv-title="Acme - Lariv">`) {
		t.Errorf("nav response missing sidebar shell with data-lariv-title:\n%s", navHTML)
	}
	html := rec.Body.String()
	for _, want := range []string{
		`<lariv-layout-topbar>`,
		`<lariv-layout-sidebar slot="main"`,
		`<div slot="sidebar">`,
		`<lariv-sidebar-menu title="Company: Acme">`,
		`<lariv-sidebar-menu-item href="/dashboard/companies/1" active>`,
		`<lariv-sidebar-menu title="Companies">`,
		`<lariv-detail-header title="Acme">`,
		`lariv-layout-sidebar.js`,
		`lariv-sidebar-menu.js`,
		`lariv-sidebar-menu-item.js`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in rendered detail document:\n%s", want, html)
		}
	}
}
