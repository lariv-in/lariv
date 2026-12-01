package lib

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestRoutesAndAppTileRegistered(t *testing.T) {
	app := newTestApp(t)

	tiles, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || tiles == nil {
		t.Fatal("dashboard.apps missing")
	}
	raw, exists := (*tiles)["lariv.crm"]
	if !exists {
		t.Fatal("lariv.crm dashboard tile not registered")
	}
	tile, ok := raw.(dashboard.AppTile)
	if !ok {
		t.Fatalf("tile has unexpected type %T", raw)
	}
	if tile.VerboseName != "CRM" || tile.Type != dashboard.PluginTypeApp || len(tile.Roles) != 0 {
		t.Fatalf("unexpected tile: %+v", tile)
	}

	for _, name := range []string{
		nameLeadsList, nameLeadsListQuery,
		nameActiveLeadsList, nameConvertedLeadsList, nameFailedLeadsList,
		nameLeadCreate, nameLeadCreateSubmit,
		nameLeadDetail, nameLeadEdit, nameLeadDelete,
		nameLeadConvert, nameLeadFail,
		nameConvertedLeadDetail, nameConvertedLeadReactivate,
		nameFailedLeadDetail, nameFailedLeadReactivate,
		nameLeadTagsList, nameLeadTagsSelect, nameLeadTagsSelected, nameLeadTagsSelectedQry, nameLeadTagCreate, nameLeadTagDetail,
		nameLeadUpdateAdd, nameLeadUpdateDetail, nameLeadUpdateEdit, nameLeadUpdateDelete,
	} {
		if _, err := httplib.Key(app, routeOwner, name); err != nil {
			t.Errorf("route %q missing: %v", name, err)
		}
	}

	// Verify all mounted routes register on net/http.ServeMux without pattern conflicts.
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes map missing")
	}
	mux := http.NewServeMux()
	for key, getter := range *routes {
		rt, err := getter(app)
		if err != nil {
			t.Fatalf("getter(%s): %v", key, err)
		}
		mux.Handle(rt.Method+" "+rt.Path, rt.Handler)
	}
}

func TestAuthorizationGuards(t *testing.T) {
	app := newTestApp(t)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/crm/leads", nil)
	rec := httptest.NewRecorder()
	routeHandler(t, app, nameLeadsList).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/dashboard/crm/leads", nil)
	req.Header.Set("X-Test-User", "2:admin:0")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameLeadsList).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-superuser status = %d, want 403", rec.Code)
	}
}

func TestSelectedTagsEndpointGuards(t *testing.T) {
	app := newTestApp(t)

	for _, name := range []string{nameLeadTagsSelected, nameLeadTagsSelectedQry} {
		method := http.MethodGet
		if name == nameLeadTagsSelectedQry {
			method = "QUERY"
		}
		req := httptest.NewRequest(method, "/dashboard/crm/lead-tags/selected", nil)
		rec := httptest.NewRecorder()
		routeHandler(t, app, name).ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s unauthenticated status = %d, want 401", name, rec.Code)
		}

		req = httptest.NewRequest(method, "/dashboard/crm/lead-tags/selected", nil)
		req.Header.Set("X-Test-User", "2:admin:0")
		rec = httptest.NewRecorder()
		routeHandler(t, app, name).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s non-superuser status = %d, want 403", name, rec.Code)
		}
	}
}

func TestLeadFormTagsInputUsesSelectedTable(t *testing.T) {
	app := newTestApp(t)
	href := routePath(app, nameLeadTagsSelected)
	if href != "/dashboard/crm/lead-tags/selected" {
		t.Fatalf("selected tags route = %q", href)
	}
	if got := (deps{app: app}).tagSelectedHref(); got != href {
		t.Fatalf("tagSelectedHref = %q, want %q", got, href)
	}
}

func TestModalPartialAnd422NoDoubleModal(t *testing.T) {
	app := newTestApp(t)
	// Seed a nil pool? No, GET /create does not query DB; POST /create validates transacting_party_id before DB.
	// Note: loadDeps requires db.pg, so let's verify renderPage behavior directly with FragBody.
	reqGetPartial := httptest.NewRequest(http.MethodGet, "/partials/dashboard/crm/leads/create", nil)
	rec := httptest.NewRecorder()
	page := deps{app: app}.page("New lead", nil, nil, nil, true)
	renderPage(app, rec, reqGetPartial, http.StatusOK, page)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET partial status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("expected <lariv-modal> in GET partial response, got: %s", rec.Body.String())
	}

	reqPost422 := httptest.NewRequest(http.MethodPost, "/dashboard/crm/leads/create", nil)
	rec422 := httptest.NewRecorder()
	page422 := deps{app: app}.page("New lead", nil, nil, nil, true)
	renderPage(app, rec422, reqPost422, http.StatusUnprocessableEntity, page422)
	if rec422.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST 422 status = %d, want 422", rec422.Code)
	}
	if strings.Contains(rec422.Body.String(), "<lariv-modal>") {
		t.Fatalf("POST 422 must not wrap in <lariv-modal>, got: %s", rec422.Body.String())
	}

	// Full-page GET with Sec-Fetch-Dest: empty must still return full document shell.
	reqFull := httptest.NewRequest(http.MethodGet, "/dashboard/crm/leads", nil)
	reqFull.Header.Set("Sec-Fetch-Dest", "empty")
	recFull := httptest.NewRecorder()
	renderPage(app, recFull, reqFull, http.StatusOK, deps{app: app}.page("Leads", nil, nil, nil, false))
	if !strings.Contains(recFull.Body.String(), "<!doctype html>") && !strings.Contains(recFull.Body.String(), "<!DOCTYPE html>") {
		t.Fatalf("full page GET must return full HTML shell even with Sec-Fetch-Dest: empty")
	}
	if !strings.Contains(recFull.Body.String(), "<head>") {
		t.Fatalf("expected <head> in full page GET")
	}
}

func TestParseLeadSourceAndTagColor(t *testing.T) {
	if s, ok := ParseLeadSource("referral"); !ok || s != LeadSourceReferral {
		t.Fatalf("ParseLeadSource(referral) = (%q, %v)", s, ok)
	}
	if _, ok := ParseLeadSource("bogus"); ok {
		t.Fatal("expected bogus lead source to fail")
	}
	if c, ok := ParseTagColor("AABBCC"); !ok || c != "#aabbcc" {
		t.Fatalf("ParseTagColor(AABBCC) = (%q, %v)", c, ok)
	}
	if _, ok := ParseTagColor("#xyz"); ok {
		t.Fatal("expected invalid hex color to fail")
	}
}

var _ = core.App{}
