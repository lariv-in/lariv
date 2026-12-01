package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_creditnotes/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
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

func TestCreditNotesInstallAndGuard(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
	app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	_ = webcomponents.RegisterEmbedded(app)
	_ = webcomponents.RegisterRoutes(app)
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	}))
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	key, _ := httplib.Key(app, routeOwner, nameList)
	r, _ := routes[key](app)
	req := httptest.NewRequest(http.MethodGet, routePath(app, nameList), nil)
	rec := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", rec.Code)
	}
}

func TestCreditNoteSearchCoversTableFields(t *testing.T) {
	m := creditNoteModel()
	schema, err := m.LuceneSchema()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"credit_note_number",
		"datetime",
		"reason",
		"original_note_number",
		"original_note_date",
		"journal_entry_id",
		"reversed_journal_entry_id",
	} {
		if !strings.Contains(schema, `"name":"`+name+`"`) {
			t.Fatalf("schema missing %s: %s", name, schema)
		}
	}
	idField, ok := m.Field("id")
	if !ok {
		t.Fatal("id field missing")
	}
	numberPred, err := m.EvaluateLucene("CN-1")
	if err != nil {
		t.Fatal(err)
	}
	numberSQL, _, err := m.Select(idField).Where(numberPred).SQL()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(numberSQL, `"credit_note_number"`) {
		t.Fatalf("bare term did not search the number: %s", numberSQL)
	}
	reasonPred, err := m.EvaluateLucene("reason:refund")
	if err != nil {
		t.Fatal(err)
	}
	reasonSQL, _, err := m.Select(idField).Where(reasonPred).SQL()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reasonSQL, `"reason"`) {
		t.Fatalf("reason query did not search reason: %s", reasonSQL)
	}
	entryPred, err := m.EvaluateLucene("journal_entry_id:4")
	if err != nil {
		t.Fatal(err)
	}
	entrySQL, _, err := m.Select(idField).Where(entryPred).SQL()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(entrySQL, `"journal_entry_id"`) {
		t.Fatalf("entry query did not search journal_entry_id: %s", entrySQL)
	}

	var buf bytes.Buffer
	err = fragments.ListPage(fragments.ListView{
		Title:  "Credit Notes",
		Action: "/dashboard/finance-credit-notes",
		Query:  "reason:refund",
		Schema: schema,
		Sort:   "date:desc",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`slot="search"`,
		`language="lucene"`,
		`placeholder="Search credit notes"`,
		`credit_note_number`,
		`original_note_date`,
		`journal_entry_id`,
		`value="reason:refund"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("list page missing %s", want)
		}
	}
}
