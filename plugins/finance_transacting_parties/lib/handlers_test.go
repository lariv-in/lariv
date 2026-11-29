package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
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
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	_ = webcomponents.RegisterEmbedded(app)
	_ = webcomponents.RegisterRoutes(app)
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	_ = codemirror.RegisterComponents(app)
	_ = codemirror.SeedDefaultLanguages(app)
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	}))
	app.SetItem(party.SearchTransactingPartiesFunc(func(context.Context, string, int) ([]party.TransactingPartyRecord, error) {
		return []party.TransactingPartyRecord{{ID: 1, Name: "Acme Corp", Kind: "Company"}}, nil
	}), "transacting_party", "services", "search_transacting_parties")
	app.SetItem(party.GetTransactingPartyFunc(func(_ context.Context, id int64) (party.TransactingPartyRecord, error) {
		return party.TransactingPartyRecord{ID: id, Name: "Acme Corp", Kind: "Company", Href: "/dashboard/companies/1"}, nil
	}), "transacting_party", "services", "get_transacting_party")

	SeedExtensions(app)
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func TestTransactingPartyListAndStatementExport(t *testing.T) {
	app := newTestApp(t)
	key, _ := httplib.Key(app, routeOwner, nameList)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	r, _ := (*routes)[key](app)

	req := httptest.NewRequest(http.MethodGet, routePath(app, nameList), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Acme Corp") {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}

	xlsx, err := buildTransactingPartyStatementXLSX(context.Background(), app, "Acme Corp", 1)
	if err != nil || len(xlsx) == 0 {
		t.Fatalf("buildTransactingPartyStatementXLSX failed: %v", err)
	}
}
