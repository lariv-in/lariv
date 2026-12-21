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
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func TestPartyPurchasesRouteAndChrome(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}
	if got := routePath(app, nameTransactingPartyPurchases, "id", "7"); got != "/dashboard/finance/transacting-parties/7/journal/purchases" {
		t.Fatalf("party purchases path = %q", got)
	}
	app.SetItem(financeparties.PartyChromeFunc(func(_ context.Context, id int64, active, action string) (financeparties.PartyChrome, error) {
		return financeparties.PartyChrome{
			Name:   "Acme",
			Crumbs: []financeparties.ChromeCrumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: action}},
			Sections: []financeparties.ChromeSection{{
				Title: "Transacting party: Acme",
				Items: []financeparties.ChromeItem{{Title: "Purchases", Href: "/x", Active: active == "purchases"}},
			}},
		}, nil
	}), "finance_transacting_parties", "services", "party_chrome")

	crumbs, sidebar, ok := partyChrome(app, httptest.NewRequest(http.MethodGet, "/", nil), 7, "purchases", "Purchases")
	if !ok || len(crumbs) != 2 || crumbs[1].Label != "Purchases" {
		t.Fatalf("crumbs = %+v ok=%v", crumbs, ok)
	}
	html := renderPartySidebar(t, sidebar)
	if !strings.Contains(html, `<lariv-sidebar-menu title="Transacting party: Acme">`) || !strings.Contains(html, `href="/x" active`) {
		t.Fatalf("sidebar:\n%s", html)
	}
	if _, _, ok := partyChrome(&core.App{}, httptest.NewRequest(http.MethodGet, "/", nil), 7, "purchases", "Purchases"); ok {
		t.Fatal("partyChrome should report !ok without the party plugin")
	}
}

func TestInstallRegistersPartyPurchasesSidebarAndJournal(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
	app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "journal_sections")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	SeedExtensions(app)
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	link, ok := app.GetItem[financeparties.TransactingPartySidebarLink]("finance_transacting_parties", "sidebar_items", "purchases")
	if !ok || link.Key != "purchases" || link.Title != "Purchases" || link.Order != 60 {
		t.Fatalf("sidebar link = %+v ok=%v", link, ok)
	}
	if got := link.Href(app, 7); got != "/dashboard/finance/transacting-parties/7/journal/purchases" {
		t.Fatalf("sidebar href = %q", got)
	}
	sec, ok := app.GetItem[financeparties.JournalSection]("finance_transacting_parties", "journal_sections", "purchases")
	if !ok || sec.Key != "purchases" || sec.Title != "Purchases" || sec.Order != 60 || sec.Render == nil {
		t.Fatalf("journal section = %+v ok=%v", sec, ok)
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
