package lib

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/logging/lib/fragments"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestInstallRegistersHooksAndTile(t *testing.T) {
	app := newTestApp(t)

	hooks, err := pgdb.PrepareConnHooks(app)
	if err != nil {
		t.Fatalf("PrepareConnHooks: %v", err)
	}
	if len(hooks) != 1 {
		t.Fatalf("got %d PrepareConn hooks, want 1", len(hooks))
	}

	afterHooks, err := migration.AfterHooks(app)
	if err != nil {
		t.Fatalf("AfterHooks: %v", err)
	}
	if len(afterHooks) != 1 {
		t.Fatalf("got %d AfterHooks, want 1", len(afterHooks))
	}

	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || apps == nil {
		t.Fatal("dashboard.apps missing")
	}
	rawTile, ok := (*apps)["lariv.logging"]
	if !ok {
		t.Fatal("lariv.logging tile missing")
	}
	tile, ok := rawTile.(dashboard.AppTile)
	if !ok {
		t.Fatalf("tile has type %T", rawTile)
	}
	if tile.VerboseName != "Logs" || tile.Icon != "file-description" || tile.Type != dashboard.PluginTypeApp {
		t.Fatalf("unexpected tile: %+v", tile)
	}
	if len(tile.Roles) != 1 || tile.Roles[0] != usersLib.RoleAdmin {
		t.Fatalf("unexpected tile roles: %v", tile.Roles)
	}
}

func TestLogsRoutesAuthAndRoles(t *testing.T) {
	app := newTestApp(t)
	mux := mountRoutes(t, app)

	// Unauthenticated request redirects to login via guard.
	req := httptest.NewRequest(http.MethodGet, "/dashboard/logs", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("unauthenticated status = %d, want 303", rec.Code)
	}

	// Unassigned role is denied.
	req = httptest.NewRequest(http.MethodGet, "/dashboard/logs", nil)
	req.Header.Set("X-Test-User", "2:unassigned:0")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned status = %d, want 403", rec.Code)
	}

	// SetAllowedRoles updates access dynamically.
	SetAllowedRoles(app, []string{"auditor"})
	req = httptest.NewRequest(http.MethodGet, "/dashboard/logs", nil)
	req.Header.Set("X-Test-User", "2:unassigned:0")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned after role change status = %d, want 403", rec.Code)
	}

	// Without a DB pool, authorized roles reach the handler and get 500 (not 403/303).
	req = httptest.NewRequest(http.MethodGet, "/dashboard/logs", nil)
	req.Header.Set("X-Test-User", "3:auditor:0")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden || rec.Code == http.StatusSeeOther {
		t.Fatalf("auditor was unexpectedly rejected with %d", rec.Code)
	}

	// Superuser always passes even with empty allowed roles.
	SetAllowedRoles(app, nil)
	req = httptest.NewRequest(http.MethodGet, "/dashboard/logs", nil)
	req.Header.Set("X-Test-User", "1:superuser:1")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden || rec.Code == http.StatusSeeOther {
		t.Fatalf("superuser was unexpectedly rejected with %d", rec.Code)
	}
}

func TestRouteRelocationAndErrorRender(t *testing.T) {
	app := newTestApp(t)
	if err := httplib.RelocateOwner(app, routeOwner, "/admin/audit"); err != nil {
		t.Fatalf("RelocateOwner: %v", err)
	}
	gotPath, err := httplib.Path(app, routeOwner, nameList)
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	if gotPath != "/admin/audit/dashboard/logs" {
		t.Fatalf("relocated path = %q, want /admin/audit/dashboard/logs", gotPath)
	}

	// Verify 422 error page renders cleanly for full document and QUERY fragments.
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns("", logColumnSpecs)
	req := httptest.NewRequest(http.MethodGet, gotPath+"?q=bad:field", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	rec := httptest.NewRecorder()
	renderListError(app, rec, req, gotPath, `{"fields":[{"name":"table_name"}]}`, "bad:field", "CreatedAt DESC", colOpts, colEnabled, colEncoded, "invalid search", http.StatusUnprocessableEntity)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("document 422 status = %d, want 422", rec.Code)
	}
	docBody := rec.Body.String()
	if !strings.Contains(docBody, "<!doctype html>") && !strings.Contains(docBody, "<!DOCTYPE html>") {
		t.Fatalf("expected full document HTML")
	}
	if strings.Contains(docBody, "<svg") {
		t.Fatalf("unexpected inline <svg> in document")
	}
	if !strings.Contains(docBody, `storage-key="logging-list"`) {
		t.Fatalf("missing storage-key=\"logging-list\"")
	}
	if !strings.Contains(docBody, `lariv-runtime.js`) || !strings.Contains(docBody, `data-lariv-versions`) {
		t.Fatalf("missing runtime script or versions in head")
	}
	headEnd := strings.Index(docBody, "</head>")
	scriptPos := strings.Index(docBody, "lariv-runtime.js")
	if headEnd < 0 || scriptPos < 0 || scriptPos > headEnd {
		t.Fatalf("runtime script was not injected inside <head>")
	}

	// QUERY request renders body fragment without <!DOCTYPE html>, still injecting scripts.
	qReq := httptest.NewRequest(httplib.MethodQuery, gotPath, strings.NewReader("q=bad:field"))
	qReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	qRec := httptest.NewRecorder()
	renderListError(app, qRec, qReq, gotPath, `{"fields":[{"name":"table_name"}]}`, "bad:field", "CreatedAt DESC", colOpts, colEnabled, colEncoded, "invalid search", http.StatusUnprocessableEntity)
	if qRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("query 422 status = %d, want 422", qRec.Code)
	}
	qBody := qRec.Body.String()
	if strings.Contains(qBody, "<!DOCTYPE html>") || strings.Contains(qBody, "<!doctype html>") {
		t.Fatalf("QUERY response should not include DOCTYPE:\n%s", qBody)
	}
	if !strings.Contains(qBody, "invalid search") {
		t.Fatalf("QUERY 422 missing error message")
	}
	if !strings.Contains(qBody, "<lariv-codemirror-singleline") {
		t.Fatalf("QUERY fragment missing codemirror element")
	}
}

func TestDetailRoutesAuthAndNotFound(t *testing.T) {
	app := newTestApp(t)
	mux := mountRoutes(t, app)

	// Unauthenticated request redirects to login via guard.
	req := httptest.NewRequest(http.MethodGet, "/dashboard/logs/1", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("unauthenticated detail status = %d, want 303", rec.Code)
	}

	// Unassigned role is denied.
	req = httptest.NewRequest(http.MethodGet, "/dashboard/logs/1", nil)
	req.Header.Set("X-Test-User", "2:unassigned:0")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned detail status = %d, want 403", rec.Code)
	}

	// Invalid IDs return 404 rendered via ErrorPage without inline SVG.
	for _, path := range []string{"/dashboard/logs/abc", "/dashboard/logs/0"} {
		req = httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-Test-User", "1:admin:0")
		req.Header.Set("Sec-Fetch-Dest", "document")
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Audit log entry not found.") {
			t.Fatalf("%s missing 404 message:\n%s", path, body)
		}
		if strings.Contains(body, "<svg") {
			t.Fatalf("%s contains inline <svg>", path)
		}
	}

	// Route relocation applies to detail route.
	if err := httplib.RelocateOwner(app, routeOwner, "/admin/audit"); err != nil {
		t.Fatalf("RelocateOwner: %v", err)
	}
	gotDetail, err := httplib.Path(app, routeOwner, nameDetail, "42")
	if err != nil {
		t.Fatalf("Path detail: %v", err)
	}
	if gotDetail != "/admin/audit/dashboard/logs/42" {
		t.Fatalf("relocated detail path = %q, want /admin/audit/dashboard/logs/42", gotDetail)
	}
}

func TestDetailViewAndDocumentRender(t *testing.T) {
	app := newTestApp(t)
	uid := int64(7)
	cid := int64(99)
	ts := time.Date(2026, 11, 26, 12, 30, 0, 0, time.UTC)
	entry := Log{
		ID:          42,
		CreatedAt:   ts,
		SchemaName:  "users",
		TableName:   "users",
		RowID:       7,
		LogKind:     KindUpdate,
		UserID:      &uid,
		CompanyID:   &cid,
		Description: json.RawMessage(`{"before":{"name":"Old"},"after":{"name":"Ada"}}`),
	}
	base, err := httplib.Path(app, routeOwner, nameList)
	if err != nil {
		t.Fatalf("Path list: %v", err)
	}
	detailHref, err := httplib.Path(app, routeOwner, nameDetail, "42")
	if err != nil {
		t.Fatalf("Path detail: %v", err)
	}

	view := buildDetailView(app, entry, map[int64]string{7: "Ada"}, base, "Asia/Kolkata")
	if view.User != "Ada (#7)" || view.UserHref != "/users/7" || view.CompanyID != "99" {
		t.Fatalf("unexpected detail view: %+v", view)
	}
	if !strings.Contains(view.CreatedAt, "2026-11-26 18:00:00 IST") {
		t.Fatalf("unexpected local time formatting: %q", view.CreatedAt)
	}
	if view.CreatedAtUTC != "2026-11-26T12:30:00Z" {
		t.Fatalf("unexpected UTC time: %q", view.CreatedAtUTC)
	}

	req := httptest.NewRequest(http.MethodGet, detailHref, nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	rec := httptest.NewRecorder()
	renderPage(app, rec, req, http.StatusOK, buildDetailPage(base, detailHref, entry.ID, view.Title, fragments.DetailPage(view)))
	if rec.Code != http.StatusOK {
		t.Fatalf("detail document status = %d, want 200", rec.Code)
	}
	doc := rec.Body.String()
	for _, want := range []string{
		`Update users.users #7`,
		`<lariv-detail-header title="Update users.users #7"></lariv-detail-header>`,
		`<lariv-field-text label="Log ID">42</lariv-field-text>`,
		`<lariv-field-text label="Timestamp (UTC)">2026-11-26T12:30:00Z</lariv-field-text>`,
		`<lariv-field-text label="Kind">Update</lariv-field-text>`,
		`<lariv-field-text label="Schema">users</lariv-field-text>`,
		`<lariv-field-text label="Table">users</lariv-field-text>`,
		`<lariv-field-text label="Row ID">7</lariv-field-text>`,
		`<lariv-field-link label="User" href="/users/7">Ada (#7)</lariv-field-link>`,
		`<lariv-field-text label="Company ID">99</lariv-field-text>`,
		`<lariv-json-diff`,
		`lariv-runtime.js?v=`,
		`&#34;before&#34;:`,
		`&#34;after&#34;:`,
		`<lariv-breadcrumbs-item href="/dashboard/logs">Logs</lariv-breadcrumbs-item>`,
		`<lariv-sidebar-menu title="Log #42"><lariv-sidebar-menu-item href="/dashboard/logs/42" active>Detail</lariv-sidebar-menu-item></lariv-sidebar-menu><lariv-sidebar-menu title="Logs"><lariv-sidebar-menu-item href="/dashboard/logs">Logs</lariv-sidebar-menu-item></lariv-sidebar-menu>`,
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("detail document missing %q:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "Back to logs") || strings.Contains(doc, "<lariv-button-link") {
		t.Fatalf("detail document unexpectedly contains back button:\n%s", doc)
	}
	if strings.Contains(doc, "<svg") {
		t.Fatalf("detail document contains inline <svg>")
	}
	headEnd := strings.Index(doc, "</head>")
	scriptPos := strings.Index(doc, "lariv-runtime.js")
	if headEnd < 0 || scriptPos < 0 || scriptPos > headEnd {
		t.Fatalf("lariv-runtime.js not injected inside <head>")
	}

	// Nil UserID and CompanyID fall back cleanly.
	anonEntry := Log{
		ID:          43,
		CreatedAt:   ts,
		SchemaName:  "sample",
		TableName:   "items",
		RowID:       1,
		LogKind:     KindDelete,
		Description: json.RawMessage(`{"id":1}`),
	}
	anonView := buildDetailView(app, anonEntry, nil, base, "")
	if anonView.User != "System / Unauthenticated" || anonView.UserHref != "" || anonView.CompanyID != "None" {
		t.Fatalf("unexpected anonymous detail view: %+v", anonView)
	}
}
