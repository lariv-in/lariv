package lib

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	milkdown "github.com/lariv-in/lariv/plugins/lariv_milkdown/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testActorKey struct{}

func testGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.Header.Get("X-Test-User"), ":")
		var actor usersLib.Actor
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
	actor, ok := ctx.Value(testActorKey{}).(usersLib.Actor)
	if !ok || actor.UserID == 0 {
		return 0, "", false, false
	}
	return actor.UserID, actor.Role, actor.Superuser, true
}

func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("web components routes: %v", err)
	}
	if err := (milkdown.RegisterMilkdownRoutePhase{}).Begin(app); err != nil {
		t.Fatalf("milkdown routes: %v", err)
	}
	if err := (milkdown.RegisterMilkdownComponentPhase{}).Begin(app); err != nil {
		t.Fatalf("milkdown component: %v", err)
	}
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("codemirror components: %v", err)
	}
	if err := codemirror.SeedDefaultLanguages(app); err != nil {
		t.Fatalf("codemirror languages: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	})); err != nil {
		t.Fatalf("users topbar fragment: %v", err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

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

func TestAppTileRoutesModelsAndComponents(t *testing.T) {
	app := newTestApp(t)

	tile, ok := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.documents")
	if !ok {
		t.Fatal("missing dashboard.apps[lariv.documents]")
	}
	if tile.VerboseName != "Documents" || tile.Icon != "file-text" || tile.Route != "GET /dashboard/documents" {
		t.Fatalf("unexpected tile: %+v", tile)
	}
	if _, err := documentModel(app); err != nil {
		t.Fatal(err)
	}
	if _, ok := app.GetItem[*pgdb.Model]("models", "documents", "preferences"); !ok {
		t.Fatal("missing preferences model")
	}
	if _, ok := app.GetItem[*pgdb.Model]("models", "documents", "document_revision"); !ok {
		t.Fatal("missing document_revision model")
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg["lariv-document-print-button"]; !ok {
		t.Fatal("missing lariv-document-print-button web component")
	}
	if _, ok := reg["lariv-document-dirty-form"]; !ok {
		t.Fatal("missing lariv-document-dirty-form web component")
	}
	if _, ok := reg["lariv-document-preview-tab"]; !ok {
		t.Fatal("missing lariv-document-preview-tab web component")
	}
	if _, ok := reg["lariv-document-editor-layout"]; !ok {
		t.Fatal("missing lariv-document-editor-layout web component")
	}
	if _, ok := reg["lariv-milkdown-crepe"]; !ok {
		t.Fatal("missing lariv-milkdown-crepe web component")
	}
	for _, name := range []string{
		nameList, nameList + "_partial", nameList + "_nav", nameListQuery,
		nameCreate, nameDetail, nameDetailSubmit, nameAutosave, namePreview,
		nameHistory, nameHistory + "_partial", nameHistory + "_nav",
		nameHistoryDetail, nameHistoryRestore, nameHistoryPrune,
		nameDelete, nameExportHTML, namePrefsGet, namePrefsPost,
	} {
		if _, err := httplib.Key(app, routeOwner, name); err != nil {
			t.Errorf("missing route %s: %v", name, err)
		}
	}
}

func TestGuardsRejectUnauthenticatedAndDisallowedRoles(t *testing.T) {
	app := newTestApp(t)
	h := routeHandler(t, app, nameList)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/documents", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated status = %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/dashboard/documents", nil)
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("viewer role status = %d, want 403", rec.Code)
	}
}

func TestCreateFormPrefillsDocumentNumber(t *testing.T) {
	app := newTestApp(t)

	getPartialH := routeHandler(t, app, nameCreate+"_partial")
	req := httptest.NewRequest(http.MethodGet, "/partials/dashboard/documents/create", nil)
	req.Header.Set("X-Test-User", "1:admin:0")
	rec := httptest.NewRecorder()
	getPartialH.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET create partial status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<lariv-milkdown-crepe") {
		t.Fatalf("create form missing lariv-milkdown-crepe: %s", body)
	}
	if !strings.Contains(body, `name="document_number"`) || !strings.Contains(body, `value="DOC-`) {
		t.Fatalf("create form missing prefilled document_number: %s", body)
	}
}

func TestDetailSidebarHasDocumentAndModuleSections(t *testing.T) {
	app := newTestApp(t)
	var buf strings.Builder
	comp := detailSidebar(app, Document{ID: 42, DocumentNumber: "DOC-042"})
	if err := comp.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-sidebar-menu title="DOC-042">`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/42" active>Detail</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/42/history">History</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu title="Documents">`,
		`<lariv-sidebar-menu-item href="/dashboard/documents">All Documents</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/preferences">Preferences</lariv-sidebar-menu-item>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in detailSidebar:\n%s", want, html)
		}
	}
}

func TestDefaultHTMLTemplateOverride(t *testing.T) {
	app := &core.App{}
	if got := DefaultHTMLTemplateForApp(app); got != DefaultHTMLTemplate {
		t.Fatalf("expected built-in DefaultHTMLTemplate, got %q", got)
	}

	custom := `<html><body>{{.DocumentNumber}}: {{.Content}}</body></html>`
	SetDefaultHTMLTemplate(app, custom)
	if got := DefaultHTMLTemplateForApp(app); got != custom {
		t.Fatalf("expected custom default template, got %q", got)
	}
	if err := (ProvidePhase{}).End(app); err != nil {
		t.Fatalf("ProvidePhase.End: %v", err)
	}
	if got := DefaultHTMLTemplateForApp(app); got != custom {
		t.Fatalf("expected custom default template to persist after ProvidePhase.End, got %q", got)
	}
}

func TestAutosaveValidationAndTimestampHelpers(t *testing.T) {
	app := newTestApp(t)
	h := routeHandler(t, app, nameAutosave)

	cases := []struct {
		name       string
		pathID     string
		form       url.Values
		wantStatus int
		wantErr    string
	}{
		{
			name:       "empty document number",
			pathID:     "42",
			form:       url.Values{"document_number": {""}, "issued_date": {"2026-12-08"}, "content": {"hi"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantErr:    "Document number is required.",
		},
		{
			name:       "invalid issued date",
			pathID:     "42",
			form:       url.Values{"document_number": {"DOC-042"}, "issued_date": {"not-a-date"}, "content": {"hi"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantErr:    "Issued date must be in YYYY-MM-DD format.",
		},
		{
			name:       "invalid expected_updated_at",
			pathID:     "42",
			form:       url.Values{"document_number": {"DOC-042"}, "expected_updated_at": {"bad-ts"}, "content": {"hi"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantErr:    "invalid expected_updated_at",
		},
		{
			name:       "invalid id",
			pathID:     "abc",
			form:       url.Values{"document_number": {"DOC-042"}},
			wantStatus: http.StatusBadRequest,
			wantErr:    "invalid document id",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/dashboard/documents/"+tc.pathID+"/autosave", strings.NewReader(tc.form.Encode()))
			req.SetPathValue("id", tc.pathID)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("X-Test-User", "1:admin:0")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			var resp autosaveResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("json decode: %v", err)
			}
			if resp.OK || resp.Error != tc.wantErr {
				t.Fatalf("resp = %+v, want ok=false error=%q", resp, tc.wantErr)
			}
		})
	}

	now := time.Date(2026, 12, 8, 10, 0, 0, 123456789, time.UTC)
	truncated := time.Date(2026, 12, 8, 10, 0, 0, 123456000, time.UTC)
	if !sameTimestamp(&now, &truncated) {
		t.Fatal("expected sameTimestamp to compare at microsecond precision")
	}
	parsed, err := parseExpectedUpdatedAt(formatTimestamp(&now))
	if err != nil || parsed == nil || !sameTimestamp(&now, parsed) {
		t.Fatalf("round-trip timestamp failed: parsed=%v err=%v", parsed, err)
	}
	var a, b int64 = 7, 7
	if !sameActor(&a, &b) || sameActor(&a, nil) {
		t.Fatal("unexpected sameActor result")
	}
}
