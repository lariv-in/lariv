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
	rawTile, ok := (*apps)["lariv.bank_accounts"]
	if !ok {
		t.Fatal("lariv.bank_accounts tile missing")
	}
	tile, ok := rawTile.(dashboard.AppTile)
	if !ok {
		t.Fatalf("unexpected tile type %T", rawTile)
	}
	if tile.Icon != "building-bank" {
		t.Fatalf("expected building-bank icon, got %q", tile.Icon)
	}

	if _, err := BankAccountModel(app); err != nil {
		t.Fatalf("BankAccountModel: %v", err)
	}
	if _, err := BankModel(app); err != nil {
		t.Fatalf("BankModel: %v", err)
	}

	for _, name := range []string{
		nameList, nameList + "_partial", nameList + "_nav",
		nameListQuery, nameListQuery + "_partial",
		nameCreate, nameCreate + "_partial", nameCreate + "_nav",
		nameCreateSubmit,
		nameSelect, nameSelect + "_partial", nameSelect + "_nav",
		nameSelectQuery, nameSelectQuery + "_partial",
		nameBankSelect, nameBankSelect + "_partial", nameBankSelect + "_nav",
		nameBankSelectQuery, nameBankSelectQuery + "_partial",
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
	req := httptest.NewRequest(http.MethodGet, "/dashboard/bank-accounts", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/dashboard/bank-accounts", nil)
	req.Header.Set("X-Test-User", "2:viewer:0")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed role, got %d", rec.Code)
	}

	// Global IFSC picker allows any authenticated user (e.g. employees editing HR profile), but rejects unauthenticated.
	ifscH := resolveRoute(t, app, nameBankSelect)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/dashboard/bank-accounts/banks/pick", nil)
	ifscH.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated IFSC picker, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/dashboard/bank-accounts/banks/pick", nil)
	req.Header.Set("X-Test-User", "2:viewer:0")
	ifscH.ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
		t.Fatalf("expected IFSC picker to allow authenticated non-admin role, got %d", rec.Code)
	}
}

func TestCreateFormPartialVsFullDocument(t *testing.T) {
	app := newTestApp(t)
	authHeader := "1:" + usersLib.RoleAdmin + ":0"

	// Full-page GET should NOT wrap in <lariv-modal>, even with Sec-Fetch-Dest: empty.
	fullHandler := resolveRoute(t, app, nameCreate)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/dashboard/bank-accounts/create", nil)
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

	// Partial GET should wrap in <lariv-modal>.
	partialHandler := resolveRoute(t, app, nameCreate+"_partial")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, httplib.PartialPath("/dashboard/bank-accounts/create"), nil)
	req.Header.Set("X-Test-User", authHeader)
	partialHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on partial, got %d", rec.Code)
	}
	pbody := rec.Body.String()
	if !strings.Contains(pbody, "<lariv-modal>") {
		t.Fatalf("expected <lariv-modal> on partial GET, got:\n%s", pbody)
	}
	if strings.Count(pbody, "<lariv-modal>") != 1 {
		t.Fatalf("expected exactly one <lariv-modal>")
	}
}

func TestRequestValuesMultipartQuery(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("q", "name:Operating")
	_ = mw.WriteField("sort", "-Name")
	_ = mw.Close()

	req := httptest.NewRequest(httplib.MethodQuery, "/dashboard/bank-accounts?for=bank_account", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	vals := requestValues(req)
	if vals.Get("q") != "name:Operating" {
		t.Fatalf("expected q=name:Operating, got %q", vals.Get("q"))
	}
	if vals.Get("sort") != "-Name" {
		t.Fatalf("expected sort=-Name, got %q", vals.Get("sort"))
	}
	if vals.Get("for") != "bank_account" {
		t.Fatalf("expected fallback query param for=bank_account, got %q", vals.Get("for"))
	}
}

func TestRequestValuesMultipartPost(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("name", "ACME CORP PVT. LTD.")
	_ = mw.WriteField("account_number", "560005000126")
	_ = mw.WriteField("ifsc_code", "ICIC0005600")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/dashboard/bank-accounts/1/edit?for=x", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	write := formToWrite(requestValues(req))
	if write.Name != "ACME CORP PVT. LTD." || write.AccountNumber != "560005000126" || write.IfscCode != "ICIC0005600" {
		t.Fatalf("multipart POST not parsed: %+v", write)
	}
}
