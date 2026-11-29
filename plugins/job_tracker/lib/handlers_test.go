package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestInstallAndGuard(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	registry := migration.Registry{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&registry, "migrations")
	app.SetItem(&map[string]any{}, "finance_invoices", "transition_hooks")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	app.SetItem(func(context.Context) (int64, string, bool, bool) { return 0, "", false, false }, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	})); err != nil {
		t.Fatalf("topbar: %v", err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if _, ok := app.GetItem[*pgdb.Model]("models", "lariv", "job"); !ok {
		t.Fatal("job model was not registered")
	}
	if _, ok := app.GetItem[*pgdb.Model]("models", "lariv", "job_log"); !ok {
		t.Fatal("job log model was not registered")
	}
	for _, name := range []string{nameJobsList, nameJobLogs} {
		key, err := httplib.Key(app, routeOwner, name)
		if err != nil {
			t.Fatalf("route %s: %v", name, err)
		}
		route, err := routes[key](app)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		req := httptest.NewRequest(http.MethodGet, "/dashboard/jobs", nil)
		if name == nameJobLogs {
			req.SetPathValue("id", "1")
		}
		rec := httptest.NewRecorder()
		route.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s status = %d, want 401", name, rec.Code)
		}
	}
	mux := http.NewServeMux()
	for name, getter := range routes {
		route, err := getter(app)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		mux.Handle(route.String(), route.Handler)
	}
}

func TestInvoiceJobCopySQL(t *testing.T) {
	stmt, ok := invoiceJobCopySQL(financeinvoices.KindQuotation, financeinvoices.KindDraft)
	if !ok {
		t.Fatal("expected quotation to draft copy")
	}
	if !strings.Contains(stmt, "finance_invoices.draft_invoices") || !strings.Contains(stmt, "finance_invoices.quotation_invoices") {
		t.Fatalf("sql missing tables: %s", stmt)
	}
	posted, ok := invoiceJobCopySQL(financeinvoices.KindDraft, financeinvoices.KindPosted)
	if !ok || !strings.Contains(posted, "finance_invoices.posted_invoices") {
		t.Fatalf("posted copy: %s", posted)
	}
	cancelled, ok := invoiceJobCopySQL(financeinvoices.KindPosted, financeinvoices.KindCancelled)
	if !ok || !strings.Contains(cancelled, "finance_invoices.cancelled_invoices") {
		t.Fatalf("cancelled copy: %s", cancelled)
	}
	if _, ok := invoiceJobCopySQL(financeinvoices.DetailKind("nope"), financeinvoices.KindDraft); ok {
		t.Fatal("unknown kind should not produce SQL")
	}
}
