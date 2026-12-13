package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/inventory/lib/fragments"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/spf13/cobra"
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
	commands := map[string]*cobra.Command{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&commands, "commands")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("codemirror components: %v", err)
	}
	if err := codemirror.SeedDefaultLanguages(app); err != nil {
		t.Fatalf("codemirror languages: %v", err)
	}
	if err := usersLib.Install(app); err != nil {
		t.Fatalf("users Install: %v", err)
	}
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	if err := webcomponents.Register(app, webcomponents.Component{Tag: "lariv-typst", Source: "export class LarivTypst {}\n"}); err != nil {
		t.Fatalf("lariv-typst: %v", err)
	}
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func routeHandler(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	key, err := httplib.Key(app, routeOwner, name)
	if err != nil {
		t.Fatal(err)
	}
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes")
	}
	getter, ok := (*routes)[key]
	if !ok {
		t.Fatalf("missing route %s", key)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatalf("route %s: %v", key, err)
	}
	return route.Handler
}

func serve(t *testing.T, app *core.App, name, method, target, actor, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if actor != "" {
		req.Header.Set("X-Test-User", actor)
	}
	rec := httptest.NewRecorder()
	routeHandler(t, app, name).ServeHTTP(rec, req)
	return rec
}

func TestInventoryRoutesAuthAndMarkup(t *testing.T) {
	app := newTestApp(t)

	tile, ok := app.GetItem[dashboard.AppTile]("dashboard", "apps", appTileKey)
	if !ok || tile.Icon != "cube" || tile.VerboseName != "Inventory" {
		t.Fatalf("tile = %+v ok=%v", tile, ok)
	}

	if rec := serve(t, app, nameStocks, http.MethodGet, routePath(app, nameStocks), "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated stocks = %d", rec.Code)
	}
	if rec := serve(t, app, nameStocksQuery, httplib.MethodQuery, routePath(app, nameStocks), "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated query = %d", rec.Code)
	}
	if rec := serve(t, app, nameStocks, http.MethodGet, routePath(app, nameStocks), "2:unassigned:0", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned stocks = %d", rec.Code)
	}
	if rec := serve(t, app, nameStockCreate, http.MethodGet, routePath(app, nameStockCreate), "2:unassigned:0", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned create = %d", rec.Code)
	}

	rec := serve(t, app, nameStockCreate, http.MethodGet, routePath(app, nameStockCreate), "1:admin:0", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<lariv-layout-sidebar") || strings.Contains(rec.Body.String(), "<lariv-modal") || strings.Contains(rec.Body.String(), "<svg") {
		t.Fatalf("full create status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = serve(t, app, nameStockCreate+"_partial", http.MethodGet, httplib.PartialPath(routePath(app, nameStockCreate)), "1:admin:0", "")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "<lariv-modal") || strings.Count(body, "<lariv-modal") != 1 || strings.Contains(body, "<svg") {
		t.Fatalf("partial create status=%d body=%s", rec.Code, body)
	}

	rec = serve(t, app, nameStockCreate+"_nav", http.MethodGet, httplib.NavPath(routePath(app, nameStockCreate)), "1:admin:0", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "New stock") || strings.Contains(rec.Body.String(), "<svg") {
		t.Fatalf("nav create status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = serve(t, app, nameStockCreateSubmit, http.MethodPost, routePath(app, nameStockCreateSubmit), "1:admin:0", "name=")
	body = rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(body, "<lariv-modal") || strings.Contains(body, "<svg") || !strings.Contains(body, "name is required") {
		t.Fatalf("empty name status=%d body=%s", rec.Code, body)
	}

	form := url.Values{"preview": {"in"}, "company_name": {"Acme"}}.Encode()
	rec = serve(t, app, namePrefsPreview, http.MethodPost, routePath(app, namePrefsPreview), "1:admin:0", form)
	body = rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "<lariv-typst") || strings.Contains(body, "<svg") || strings.Contains(body, "<lariv-modal") {
		t.Fatalf("preview status=%d body=%s", rec.Code, body)
	}
	if !strings.Contains(body, "Sample customer") || !strings.Contains(body, "Cement") {
		t.Fatalf("preview source missing sample fields: %s", body)
	}

	req := httptest.NewRequest(http.MethodGet, routePath(app, nameMovementCreate, "kind", "in"), nil)
	req.SetPathValue("kind", "in")
	req.Header.Set("X-Test-User", "1:admin:0")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameMovementCreate).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<lariv-input-movement-lines") || strings.Contains(rec.Body.String(), "<svg") {
		t.Fatalf("movement create status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestParsePageAndPageHrefUsePageSize(t *testing.T) {
	page, size := parsePage(url.Values{"page": {"3"}, "page_size": {"50"}, "size": {"7"}})
	if page != 3 || size != 50 {
		t.Fatalf("got page=%d size=%d", page, size)
	}
	if _, size = parsePage(url.Values{}); size != 12 {
		t.Fatalf("default size = %d, want 12", size)
	}
	if _, size = parsePage(url.Values{"page_size": {"13"}}); size != 12 {
		t.Fatalf("unsupported size = %d, want 12", size)
	}
	if h := pageHref("/x", 2, 25, "", "", nil, nil); !strings.Contains(h, "page_size=25") {
		t.Fatalf("href %q missing page_size", h)
	}
	if h := pageHref("/x", 2, 12, "", "", nil, nil); strings.Contains(h, "page_size") {
		t.Fatalf("href %q should omit default page_size", h)
	}
}

func TestPreferencesFormResolvesFileNamesAndForIDs(t *testing.T) {
	app := newTestApp(t)
	if _, err := httplib.Mount(app, "filesystem", "file_select", http.MethodGet, "/dashboard/filesystem/file-select", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatal(err)
	}
	app.SetItem(filesystem.GetNodeFunc(func(_ context.Context, id int64) (filesystem.NodeInfo, bool, error) {
		switch id {
		case 11:
			return filesystem.NodeInfo{ID: 11, Name: "acme-logo.png"}, true, nil
		case 22:
			return filesystem.NodeInfo{ID: 22, Name: "director-sig.png"}, true, nil
		default:
			return filesystem.NodeInfo{}, false, nil
		}
	}), "filesystem", "services", "get_node")

	logoID, sigID := int64(11), int64(22)
	view := preferencesForm(context.Background(), app, preferences{
		LogoVNodeID:       &logoID,
		SignatureVNodeID:  &sigID,
		DefaultReferences: [][2]string{{"PO", "123"}},
	}, "")
	if view.LogoDisplay != "acme-logo.png" || view.SignatureDisplay != "director-sig.png" {
		t.Fatalf("displays = (%q, %q)", view.LogoDisplay, view.SignatureDisplay)
	}
	if view.DefaultReferencesJSON != `[["PO","123"]]` {
		t.Fatalf("DefaultReferencesJSON = %q", view.DefaultReferencesJSON)
	}
	if view.LogoHref != "/dashboard/filesystem/file-select?for=logo" {
		t.Fatalf("LogoHref = %q", view.LogoHref)
	}
	if view.SignatureHref != "/dashboard/filesystem/file-select?for=signature" {
		t.Fatalf("SignatureHref = %q", view.SignatureHref)
	}
}

func TestModuleSidebarHasStockMovementsDropdown(t *testing.T) {
	app := newTestApp(t)
	var buf bytes.Buffer
	if err := fragments.Sidebar(moduleSidebar(app, "movements_out")).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-sidebar-menu-dropdown title="Stock Movements" open>`,
		`href="/dashboard/inventory/movements/in"`,
		`href="/dashboard/inventory/movements/out" active`,
		`href="/dashboard/inventory/movements/process"`,
		">Stock In<",
		">Stock Out<",
		">Stock Process<",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q:\n%s", want, html)
		}
	}
}

func TestMovementKindsHaveAllColumnSortFilterAndCreate(t *testing.T) {
	app := newTestApp(t)
	for _, kind := range []string{kindIn, kindOut, kindProcess} {
		spec := movementColsForKind(kind)
		cols, enabled, _ := webcomponents.ParseColumns("", spec)
		action := routePath(app, movementListRoute(kind))
		for _, col := range spec {
			key, order, _, param := parseMovementSort(kind, col.Key+":asc")
			if key != col.Key || param != col.Key+":asc" || !strings.Contains(order, "ASC") {
				t.Fatalf("kind %s col %s sort = (%q, %q, %q)", kind, col.Key, key, order, param)
			}
		}
		sortKey, _, sortDir, sortParam := parseMovementSort(kind, "")
		headers := buildMovementSortHeaders(action, url.Values{}, cols, sortKey, sortDir)
		var buf bytes.Buffer
		err := fragments.MovementTable(fragments.TableView{
			Title:       movementListTitle(kind),
			StorageKey:  "inventory-movements-" + kind,
			Action:      action,
			Sort:        sortParam,
			SortHeaders: headers,
			CreateHref:  routePath(app, nameMovementCreate, "kind", kind),
			Columns:     cols,
			Enabled:     enabled,
		}).Render(context.Background(), &buf)
		if err != nil {
			t.Fatalf("render %s: %v", kind, err)
		}
		html := buf.String()
		if !strings.Contains(html, "<lariv-table-enabled-columns") {
			t.Fatalf("%s missing enabled columns picker", kind)
		}
		if !strings.Contains(html, `href="/dashboard/inventory/movements/`+kind+`/create"`) {
			t.Fatalf("%s missing create modal button:\n%s", kind, html)
		}
		for _, col := range spec {
			if !strings.Contains(html, `data-column="`+col.Key+`"`) {
				t.Fatalf("%s missing column option %q", kind, col.Key)
			}
			if !strings.Contains(html, `data-lariv-sort`) || !strings.Contains(html, `sort=`+col.Key) {
				t.Fatalf("%s missing sort link for %q", kind, col.Key)
			}
		}
	}
}

func TestMovementFormsRenderReferencesInput(t *testing.T) {
	app := newTestApp(t)
	h := routeHandler(t, app, nameMovementCreate)
	for _, kind := range []string{kindIn, kindOut, kindProcess} {
		req := httptest.NewRequest(http.MethodGet, "/dashboard/inventory/movements/"+kind+"/create", nil)
		req.SetPathValue("kind", kind)
		req.Header.Set("X-Test-User", "1:admin:1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("create form %s status = %d: %s", kind, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `<lariv-input-key-value name="references" label="References" value="[]"`) {
			t.Fatalf("create form %s missing references input:\n%s", kind, rec.Body.String())
		}
	}
}

func TestPreferencesFormRendersDefaultReferencesInput(t *testing.T) {
	app := newTestApp(t)
	var buf bytes.Buffer
	if err := fragments.PreferencesForm(preferencesForm(context.Background(), app, preferences{
		DefaultReferences: [][2]string{{"Reference", ""}},
	}, "")).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `<lariv-input-key-value name="default_references" label="Default Movement Reference Field" value="[[&#34;Reference&#34;,&#34;&#34;]]"`) {
		t.Fatalf("preferences form missing default_references input:\n%s", buf.String())
	}
}

func TestInvalidReferencesJSONReturnsError(t *testing.T) {
	app := newTestApp(t)
	form := url.Values{
		"datetime":   {"2026-04-02T09:00"},
		"references": {"{not-json"},
	}
	req := httptest.NewRequest(http.MethodPost, "/dashboard/inventory/movements/process/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_, fv, err := processFromRequest(req, app)
	if err == nil || !strings.Contains(err.Error(), "references must be valid JSON") {
		t.Fatalf("expected invalid references error, got %v", err)
	}
	if fv.ReferencesJSON != "{not-json" {
		t.Fatalf("preserved ReferencesJSON = %q", fv.ReferencesJSON)
	}
	if _, err := preferencesFromValuesErr(map[string][]string{"default_references": {"{not-json"}}); err == nil {
		t.Fatal("expected error for invalid default_references")
	}
}
