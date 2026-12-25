package lib

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func resolveRoute(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	key, err := httplib.Key(app, routeOwner, name)
	if err != nil {
		t.Fatalf("httplib.Key(%q): %v", name, err)
	}
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes not found")
	}
	getter, ok := (*routes)[key]
	if !ok || getter == nil {
		t.Fatalf("route %q not mounted", key)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatalf("route getter %q: %v", key, err)
	}
	return route.Handler
}

func TestInstallRegistersTileAndRoutes(t *testing.T) {
	app := newTestApp(t)

	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || apps == nil {
		t.Fatal("dashboard.apps missing")
	}
	rawTile, ok := (*apps)["lariv.addresses"]
	if !ok {
		t.Fatal("lariv.addresses tile missing")
	}
	tile, ok := rawTile.(dashboard.AppTile)
	if !ok {
		t.Fatalf("unexpected tile type %T", rawTile)
	}
	if _, _, ok := webcomponents.IconSVG(tile.Icon); !ok {
		t.Fatalf("tile icon %q is not a valid Tabler icon", tile.Icon)
	}

	if _, err := AddressModel(app); err != nil {
		t.Fatalf("AddressModel: %v", err)
	}
	if _, err := PinCodeModel(app); err != nil {
		t.Fatalf("PinCodeModel: %v", err)
	}

	for _, name := range []string{
		nameList, nameList + "_partial", nameList + "_nav",
		nameListQuery, nameListQuery + "_partial",
		nameCreate, nameCreate + "_partial", nameCreate + "_nav",
		nameCreateSubmit,
		nameSelect, nameSelect + "_partial", nameSelect + "_nav",
		nameSelectQuery, nameSelectQuery + "_partial",
		namePinCodes, namePinCodes + "_partial", namePinCodes + "_nav",
		namePinCodesQuery, namePinCodesQuery + "_partial",
		namePinCodeSelect, namePinCodeSelect + "_partial", namePinCodeSelect + "_nav",
		namePinCodeSelectQuery, namePinCodeSelectQuery + "_partial",
		namePrefs, namePrefs + "_partial", namePrefs + "_nav",
		namePrefsSubmit,
		nameDetail, nameDetail + "_partial", nameDetail + "_nav",
		nameEdit, nameEdit + "_partial", nameEdit + "_nav",
		nameEditSubmit,
		nameDelete, nameDelete + "_partial", nameDelete + "_nav",
		nameDeleteSubmit,
	} {
		_ = resolveRoute(t, app, name)
	}
}

func TestGuardsRejectUnauthenticatedAndForbidden(t *testing.T) {
	app := newTestApp(t)
	h := resolveRoute(t, app, nameList)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/dashboard/addresses", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/dashboard/addresses", nil)
	req.Header.Set("X-Test-User", "2:viewer:0")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed role, got %d", rec.Code)
	}

	// Preferences upload is strictly admin/superuser only.
	prefsH := resolveRoute(t, app, namePrefsSubmit)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/dashboard/addresses/preferences", nil)
	req.Header.Set("X-Test-User", "2:viewer:0")
	prefsH.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed role on preferences upload, got %d", rec.Code)
	}

	// Global pin-code picker allows any authenticated user, but rejects unauthenticated.
	pinH := resolveRoute(t, app, namePinCodeSelect)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/dashboard/addresses/pin-codes/pick", nil)
	pinH.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated pin-code picker, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/dashboard/addresses/pin-codes/pick", nil)
	req.Header.Set("X-Test-User", "2:viewer:0")
	pinH.ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
		t.Fatalf("expected pin-code picker to allow authenticated non-admin role, got %d", rec.Code)
	}
}

func TestCreateFormPartialVsFullDocument(t *testing.T) {
	app := newTestApp(t)
	authHeader := "1:" + usersLib.RoleAdmin + ":0"

	fullHandler := resolveRoute(t, app, nameCreate)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/dashboard/addresses/create", nil)
	req.Header.Set("X-Test-User", authHeader)
	req.Header.Set("Sec-Fetch-Dest", "empty")
	fullHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<!doctype html>") && !strings.Contains(body, "<!DOCTYPE html>") {
		t.Fatalf("expected full HTML document")
	}
	if strings.Contains(body, "<lariv-modal>") {
		t.Fatalf("full-page GET must not wrap in <lariv-modal>")
	}
	if !strings.Contains(body, `<lariv-input-foreign-key id="address_pincode" name="pincode"`) {
		t.Fatalf("expected pincode foreign-key picker in address form, got:\n%s", body)
	}

	partialHandler := resolveRoute(t, app, nameCreate+"_partial")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, httplib.PartialPath("/dashboard/addresses/create"), nil)
	req.Header.Set("X-Test-User", authHeader)
	partialHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on partial, got %d", rec.Code)
	}
	pbody := rec.Body.String()
	if !strings.Contains(pbody, "<lariv-modal>") || strings.Count(pbody, "<lariv-modal>") != 1 {
		t.Fatalf("expected exactly one <lariv-modal> on partial GET")
	}
}

func TestRequestValuesMultipartPost(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("label", "HQ")
	_ = mw.WriteField("line_1", "12 MG Road")
	_ = mw.WriteField("line_2", "Suite 400")
	_ = mw.WriteField("landmark", "Near Metro")
	_ = mw.WriteField("city", "Hyderabad")
	_ = mw.WriteField("pincode", "504273")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/dashboard/addresses/create", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	write := formToWrite(requestValues(req))
	if write.Label != "HQ" || write.Line1 != "12 MG Road" || write.Line2 != "Suite 400" || write.Landmark != "Near Metro" || write.City != "Hyderabad" || write.PinCode != "504273" {
		t.Fatalf("multipart POST not parsed: %+v", write)
	}
}
