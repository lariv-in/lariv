package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestPartyInvoicesRouteAndChrome(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}
	if got := routePath(app, nameTransactingPartyInvoices, "id", "7"); got != "/dashboard/finance/transacting-parties/7/journal/invoices" {
		t.Fatalf("party invoices path = %q", got)
	}
	app.SetItem(financeparties.PartyChromeFunc(func(_ context.Context, id int64, active, action string) (financeparties.PartyChrome, error) {
		return financeparties.PartyChrome{
			Name:   "Acme",
			Crumbs: []financeparties.ChromeCrumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: action}},
			Sections: []financeparties.ChromeSection{{
				Title: "Transacting party: Acme",
				Items: []financeparties.ChromeItem{{Title: "Invoices", Href: "/x", Active: active == "invoices"}},
			}},
		}, nil
	}), "finance_transacting_parties", "services", "party_chrome")

	crumbs, sidebar, ok := partyChrome(app, httptest.NewRequest(http.MethodGet, "/", nil), 7, "invoices", "Invoices")
	if !ok || len(crumbs) != 2 || crumbs[1].Label != "Invoices" {
		t.Fatalf("crumbs = %+v ok=%v", crumbs, ok)
	}
	html := renderPartySidebar(t, sidebar)
	if !strings.Contains(html, `<lariv-sidebar-menu title="Transacting party: Acme">`) || !strings.Contains(html, `href="/x" active`) {
		t.Fatalf("sidebar:\n%s", html)
	}
	if _, _, ok := partyChrome(&core.App{}, httptest.NewRequest(http.MethodGet, "/", nil), 7, "invoices", "Invoices"); ok {
		t.Fatal("partyChrome should report !ok without the party plugin")
	}
}

func renderPartySidebar(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}
