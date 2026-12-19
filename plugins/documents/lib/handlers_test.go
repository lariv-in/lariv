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
	"github.com/lariv-in/lariv/plugins/documents/lib/fragments"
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
	if _, err := documentTemplateModel(app); err != nil {
		t.Fatal(err)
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
	if _, ok := reg["lariv-document-template-sync"]; !ok {
		t.Fatal("missing lariv-document-template-sync web component")
	}
	if _, ok := reg["lariv-document-info-tooltip"]; !ok {
		t.Fatal("missing lariv-document-info-tooltip web component")
	}
	if _, ok := reg["lariv-document-content-editor"]; !ok {
		t.Fatal("missing lariv-document-content-editor web component")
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
		nameTemplateList, nameTemplateCreate, nameTemplateSelect, nameTemplateDetail,
		nameTemplateEdit, nameTemplateDelete, nameTemplateDuplicate, nameTemplateDefaults,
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

	// Preferences and default access still require admin or superuser.
	prefsH := routeHandler(t, app, namePrefsGet)
	req = httptest.NewRequest(http.MethodGet, "/dashboard/documents/preferences", nil)
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec = httptest.NewRecorder()
	prefsH.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("viewer role on preferences status = %d, want 403", rec.Code)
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
	if !strings.Contains(body, "<lariv-document-content-editor") || !strings.Contains(body, "<lariv-milkdown-crepe") {
		t.Fatalf("create form missing dual content editor: %s", body)
	}
	if !strings.Contains(body, `name="document_number"`) || !strings.Contains(body, `value="DOC-`) {
		t.Fatalf("create form missing prefilled document_number: %s", body)
	}
	if !strings.Contains(body, `<lariv-document-template-sync`) || !strings.Contains(body, `name="template_id"`) {
		t.Fatalf("create form missing template sync or template_id field: %s", body)
	}

	defaultsH := routeHandler(t, app, nameTemplateDefaults)
	defReq := httptest.NewRequest(http.MethodGet, "/dashboard/documents/template-defaults", nil)
	defReq.Header.Set("X-Test-User", "1:admin:0")
	defRec := httptest.NewRecorder()
	defaultsH.ServeHTTP(defRec, defReq)
	if defRec.Code != http.StatusOK {
		t.Fatalf("GET template-defaults status = %d", defRec.Code)
	}
	if !strings.Contains(defRec.Body.String(), `"document_number":"DOC-`) || !strings.Contains(defRec.Body.String(), `"tags":[]`) || !strings.Contains(defRec.Body.String(), `"content":""`) || !strings.Contains(defRec.Body.String(), `"lua_script":""`) {
		t.Fatalf("unexpected template-defaults JSON: %s", defRec.Body.String())
	}
}

func TestDetailSidebarHasDocumentAndModuleSections(t *testing.T) {
	app := newTestApp(t)
	var buf strings.Builder
	comp := detailSidebar(app, Document{ID: 42, DocumentNumber: "DOC-042", Access: Access{OwnerID: ptr64(1)}}, usersLib.Actor{UserID: 1})
	if err := comp.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-sidebar-menu title="DOC-042">`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/42" active>Detail</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/42/history">History</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/42/permissions">Permissions</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu title="Documents">`,
		`<lariv-sidebar-menu-item href="/dashboard/documents">All Documents</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/document-templates">Templates</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/preferences">Preferences</lariv-sidebar-menu-item>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in detailSidebar:\n%s", want, html)
		}
	}

	buf.Reset()
	permComp := detailSidebarTab(app, Document{ID: 42, DocumentNumber: "DOC-042", Access: Access{OwnerID: ptr64(1)}}, usersLib.Actor{UserID: 1}, "permissions")
	if err := permComp.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	permHTML := buf.String()
	for _, want := range []string{
		`<lariv-sidebar-menu title="DOC-042">`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/42">Detail</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/42/history">History</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/42/permissions" active>Permissions</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents">All Documents</lariv-sidebar-menu-item>`,
	} {
		if !strings.Contains(permHTML, want) {
			t.Errorf("missing %q in detailSidebarTab permissions:\n%s", want, permHTML)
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

func TestPreviewHTMLWithLuaScript(t *testing.T) {
	app := newTestApp(t)
	h := routeHandler(t, app, namePreview)

	form := url.Values{
		"document_number": {"DOC-LUA-1"},
		"revision_number": {"4"},
		"issued_date":     {"2026-12-11"},
		"lua_script":      {`return { greeting = "Welcome", items = { "one", "two" } }`},
		"content":         {"# {{.greeting}}\n\n{{range .items}}- {{.}}\n{{end}}"},
	}
	req := httptest.NewRequest(http.MethodPost, "/dashboard/documents/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:0")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"DOC-LUA-1", "Rev 4", "Welcome", "<li>one</li>", "<li>two</li>"} {
		if !strings.Contains(body, want) {
			t.Errorf("preview body missing %q:\n%s", want, body)
		}
	}

	// Bad Lua script should return 422 with an error message.
	badForm := url.Values{
		"document_number": {"DOC-LUA-1"},
		"lua_script":      {`return "not-a-table"`},
		"content":         {"hello"},
	}
	badReq := httptest.NewRequest(http.MethodPost, "/dashboard/documents/preview", strings.NewReader(badForm.Encode()))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badReq.Header.Set("X-Test-User", "1:admin:0")
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad lua status = %d, want %d", badRec.Code, http.StatusUnprocessableEntity)
	}
}

func TestDuplicateButtonAndRoute(t *testing.T) {
	app := newTestApp(t)
	view := buildDetailView(app, nil, context.Background(), usersLib.Actor{UserID: 1, Superuser: true}, Document{ID: 7, DocumentNumber: "DOC-7", Name: "Test Doc", RevisionNumber: "1"}, nil, nil, nil, "7", "DOC-7", "Test Doc", "1", "2026-12-11", "# Hi", "return {}", "")
	if view.DuplicateAction != "/dashboard/documents/7/duplicate" {
		t.Fatalf("DuplicateAction = %q, want /dashboard/documents/7/duplicate", view.DuplicateAction)
	}

	var buf strings.Builder
	if err := fragments.DetailPage(view).Render(context.Background(), &buf); err != nil {
		t.Fatalf("DetailPage render: %v", err)
	}
	html := buf.String()
	if !strings.Contains(html, `<lariv-button-post action="/dashboard/documents/7/duplicate"`) || !strings.Contains(html, `icon="copy"`) {
		t.Fatalf("DetailPage missing duplicate button:\n%s", html)
	}

	h := routeHandler(t, app, nameDuplicate)
	req := httptest.NewRequest(http.MethodPost, "/dashboard/documents/invalid/duplicate", nil)
	req.SetPathValue("id", "invalid")
	req.Header.Set("X-Test-User", "1:admin:0")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("invalid id status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
}

func TestDocumentTagHelpersAndMarkup(t *testing.T) {
	u24, ok := hexToU24("#ef4444")
	if !ok || u24ToHex(u24) != "#ef4444" {
		t.Fatalf("hex round-trip failed: ok=%v hex=%q", ok, u24ToHex(u24))
	}
	if _, ok := hexToU24("not-hex"); ok {
		t.Fatal("expected invalid hex to fail")
	}

	ids := parseTagIDs([]string{"3,1", "2", "1", "bad"})
	if len(ids) != 3 || ids[0] != 1 || ids[1] != 2 || ids[2] != 3 {
		t.Fatalf("parseTagIDs = %v, want [1 2 3]", ids)
	}

	tags := []DocumentTag{{ID: 2, Name: "Urgent", Color: 0x00ef4444}, {ID: 1, Name: "Invoice", Color: 0x0022c55e}}
	if got := joinTagIDs(tags); got != "1,2" {
		t.Fatalf("joinTagIDs = %q, want 1,2", got)
	}
	if got := encodeDocumentTagsJSON(tags); !strings.Contains(got, `"Urgent"`) || !strings.Contains(got, `"#ef4444"`) {
		t.Fatalf("encodeDocumentTagsJSON = %s", got)
	}

	var listBuf strings.Builder
	if err := fragments.ListPage(fragments.ListView{
		Action: "/dashboard/documents",
		Rows: []fragments.DocumentRow{{
			IDText:         "1",
			DocumentNumber: "DOC-1",
			Tags:           []fragments.TagBadge{{Name: "Urgent", Color: "#ef4444"}},
		}},
	}).Render(context.Background(), &listBuf); err != nil {
		t.Fatalf("ListPage render: %v", err)
	}
	if !strings.Contains(listBuf.String(), "Urgent") || !strings.Contains(listBuf.String(), "#ef4444") {
		t.Fatalf("ListPage missing tag badge:\n%s", listBuf.String())
	}

	var tagDetailBuf strings.Builder
	if err := fragments.TagDetail(fragments.TagDetailView{
		Name:     "Urgent",
		Color:    "#ef4444",
		EditHref: "/dashboard/documents/tags/2/edit",
		Documents: fragments.ListView{
			Action:     "/dashboard/documents/tags/2",
			CreateHref: "/dashboard/documents/create?tag_id=2",
		},
	}).Render(context.Background(), &tagDetailBuf); err != nil {
		t.Fatalf("TagDetail render: %v", err)
	}
	if !strings.Contains(tagDetailBuf.String(), `/dashboard/documents/create?tag_id=2`) {
		t.Fatalf("TagDetail missing pre-set tag create href:\n%s", tagDetailBuf.String())
	}

	var tagSelectBuf strings.Builder
	if err := fragments.TagSelect(fragments.TagSelectView{
		Action:     "/dashboard/document-tags/select",
		CreateHref: "/dashboard/document-tags/create?for=tags",
		For:        "tags",
	}).Render(context.Background(), &tagSelectBuf); err != nil {
		t.Fatalf("TagSelect render: %v", err)
	}
	if !strings.Contains(tagSelectBuf.String(), `/dashboard/document-tags/create?for=tags`) {
		t.Fatalf("TagSelect missing create button:\n%s", tagSelectBuf.String())
	}
}

func TestRouteTableMountsWithoutServeMuxConflict(t *testing.T) {
	mux := http.NewServeMux()
	noop := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for _, spec := range routeTable() {
		mux.Handle(spec.method+" "+spec.path, noop)
		if !spec.partial {
			continue
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			mux.Handle(spec.method+" "+httplib.PartialPath(spec.path), noop)
		}
		if spec.method == http.MethodGet {
			mux.Handle(spec.method+" "+httplib.NavPath(spec.path), noop)
		}
	}
}

func TestTemplateDefaultContentAndLuaScript(t *testing.T) {
	pool := setupDocumentsDB(t, true)
	app := newDBTestApp(t, pool)
	ctx := context.Background()

	tmplCreateH := routeHandler(t, app, nameTemplateCreatePost)
	form := url.Values{
		"name":                   {"Spec Template"},
		"document_number_format": {"SPEC-{{SEQ}}"},
		"default_content":        {"# Specification\n\n{{.heading}}"},
		"default_lua_script":     {"return { heading = 'Overview' }"},
	}
	req := httptest.NewRequest(http.MethodPost, "/dashboard/document-templates/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	tmplCreateH.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("template create status = %d, body = %s", rec.Code, rec.Body.String())
	}

	tmpl, err := findDocumentTemplate(ctx, pool, 1)
	if err != nil {
		t.Fatalf("findDocumentTemplate: %v", err)
	}
	if tmpl.DefaultContent != "# Specification\n\n{{.heading}}" {
		t.Fatalf("DefaultContent = %q", tmpl.DefaultContent)
	}
	if tmpl.DefaultLuaScript != "return { heading = 'Overview' }" {
		t.Fatalf("DefaultLuaScript = %q", tmpl.DefaultLuaScript)
	}

	defaultsH := routeHandler(t, app, nameTemplateDefaults)
	defReq := httptest.NewRequest(http.MethodGet, "/dashboard/documents/template-defaults?template_id=1", nil)
	defReq.Header.Set("X-Test-User", "1:admin:1")
	defRec := httptest.NewRecorder()
	defaultsH.ServeHTTP(defRec, defReq)
	if defRec.Code != http.StatusOK {
		t.Fatalf("GET template-defaults status = %d", defRec.Code)
	}
	var defResp templateDefaultsResponse
	if err := json.Unmarshal(defRec.Body.Bytes(), &defResp); err != nil {
		t.Fatalf("unmarshal template-defaults: %v", err)
	}
	if defResp.Content != "# Specification\n\n{{.heading}}" {
		t.Fatalf("defaults Content = %q", defResp.Content)
	}
	if defResp.LuaScript != "return { heading = 'Overview' }" {
		t.Fatalf("defaults LuaScript = %q", defResp.LuaScript)
	}

	if err := savePreferences(ctx, pool, Preferences{DefaultTemplateID: ptr64(1)}); err != nil {
		t.Fatalf("savePreferences: %v", err)
	}
	createFormH := routeHandler(t, app, nameCreate)
	cReq := httptest.NewRequest(http.MethodGet, "/dashboard/documents/create", nil)
	cReq.Header.Set("X-Test-User", "1:admin:1")
	cRec := httptest.NewRecorder()
	createFormH.ServeHTTP(cRec, cReq)
	if cRec.Code != http.StatusOK {
		t.Fatalf("GET create form status = %d", cRec.Code)
	}
	cBody := cRec.Body.String()
	if !strings.Contains(cBody, "return { heading = &#39;Overview&#39; }") {
		t.Fatalf("create form missing prefilled default_lua_script:\n%s", cBody)
	}
	if !strings.Contains(cBody, "# Specification") {
		t.Fatalf("create form missing prefilled default_content:\n%s", cBody)
	}

	dup, err := duplicateDocumentTemplate(ctx, pool, 1)
	if err != nil {
		t.Fatalf("duplicateDocumentTemplate: %v", err)
	}
	if dup.DefaultContent != tmpl.DefaultContent || dup.DefaultLuaScript != tmpl.DefaultLuaScript {
		t.Fatalf("duplicated template defaults mismatch: got (%q, %q)", dup.DefaultContent, dup.DefaultLuaScript)
	}

	tmplEditH := routeHandler(t, app, nameTemplateEditPost)
	editForm := url.Values{
		"name":                   {"Spec Template"},
		"document_number_format": {"SPEC-{{SEQ}}"},
		"default_content":        {"# Updated"},
		"default_lua_script":     {"return { heading = 'Updated' }"},
	}
	eReq := httptest.NewRequest(http.MethodPost, "/dashboard/document-templates/1/edit", strings.NewReader(editForm.Encode()))
	eReq.SetPathValue("id", "1")
	eReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	eReq.Header.Set("X-Test-User", "1:admin:1")
	eRec := httptest.NewRecorder()
	tmplEditH.ServeHTTP(eRec, eReq)
	if eRec.Code != http.StatusSeeOther {
		t.Fatalf("template edit status = %d, body = %s", eRec.Code, eRec.Body.String())
	}
	updated, err := findDocumentTemplate(ctx, pool, 1)
	if err != nil {
		t.Fatalf("findDocumentTemplate after edit: %v", err)
	}
	if updated.DefaultContent != "# Updated" || updated.DefaultLuaScript != "return { heading = 'Updated' }" {
		t.Fatalf("updated template defaults mismatch: got (%q, %q)", updated.DefaultContent, updated.DefaultLuaScript)
	}
}

func ptr64(v int64) *int64 { return &v }
