package lib

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestAccountDetailSidebar(t *testing.T) {
	app := recordSidebarApp(t)
	html := renderSidebar(t, accountRecordSidebar(app, 11, "Cash", "detail"))
	for _, want := range []string{
		`<lariv-sidebar-menu title="Account: Cash">`,
		`href="/dashboard/finance/accounts/11" active`,
		`Account Detail`,
		`href="/dashboard/finance/accounts/11/journal-entries"`,
		`Journal Entries`,
		`href="/dashboard/finance/accounts/11/journal-entry-items"`,
		`Journal Entry Items`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
	if strings.Contains(html, `href="/dashboard/finance/accounts/11/journal-entries" active`) {
		t.Fatalf("journal entries link should be inactive\n%s", html)
	}
}

func TestAccountJournalCrumbs(t *testing.T) {
	app := recordSidebarApp(t)
	parent := Account{ID: 2, Code: 1000, Name: "Assets"}
	acct := Account{ID: 11, Code: 1100, Name: "Cash"}
	crumbs := accountBreadcrumbs(app, "/dashboard/finance", []Account{parent}, &acct, "Journal entries")
	if len(crumbs) != 5 {
		t.Fatalf("len = %d %+v", len(crumbs), crumbs)
	}
	if crumbs[2].Label != "1000 — Assets" || crumbs[2].Href != "/dashboard/finance/accounts/2" {
		t.Fatalf("ancestor = %+v", crumbs[2])
	}
	if crumbs[3].Label != "1100 — Cash" || crumbs[3].Href != "/dashboard/finance/accounts/11" {
		t.Fatalf("account = %+v", crumbs[3])
	}
	if crumbs[4].Label != "Journal entries" || crumbs[4].Href != "" {
		t.Fatalf("action = %+v", crumbs[4])
	}
	entry := journalEntryCrumbs(app, 4, "Sales", 15)
	if len(entry) != 3 || entry[0].Label != "Journals" || entry[1].Label != "Sales (#4)" || entry[1].Href != "/dashboard/finance/journals/4" || entry[2].Label != "#15" {
		t.Fatalf("entry crumbs = %+v", entry)
	}
}

func TestCurrencyDetailSidebar(t *testing.T) {
	app := recordSidebarApp(t)
	html := renderSidebar(t, namedRecordSidebar(app, "currencies", recordTitle("Currency: ", "INR", 1), "Currency Detail", routePath(app, nameCurrencyDetail, "id", "1")))
	assertDetail(t, html, `title="Currency: INR"`, `href="/dashboard/finance/currencies/1" active`, `Currency Detail`)
}

func TestJournalDetailSidebar(t *testing.T) {
	app := recordSidebarApp(t)
	html := renderSidebar(t, namedRecordSidebar(app, "journals", recordTitle("Journal: ", "Sales", 2), "Journal Detail", routePath(app, nameJournalDetail, "id", "2")))
	assertDetail(t, html, `title="Journal: Sales"`, `href="/dashboard/finance/journals/2" active`, `Journal Detail`)
}

func TestJournalEntryDetailSidebar(t *testing.T) {
	app := recordSidebarApp(t)
	html := renderSidebar(t, namedRecordSidebar(app, "journals", "Journal entry #4", "Entry Detail", routePath(app, nameJournalEntryDetail, "id", "4")))
	assertDetail(t, html, `title="Journal entry #4"`, `href="/dashboard/finance/journal-entries/4" active`, `Entry Detail`)
}

func TestTemplateDetailSidebar(t *testing.T) {
	app := recordSidebarApp(t)
	html := renderSidebar(t, namedRecordSidebar(app, "transaction-templates", recordTitle("Template: ", "Opening", 9), "Template Detail", routePath(app, nameTemplateDetail, "id", "9")))
	assertDetail(t, html, `title="Template: Opening"`, `href="/dashboard/finance/transaction-templates/9" active`, `Template Detail`)
}

func assertDetail(t *testing.T, html string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
}

func recordSidebarApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}
	return app
}

func renderSidebar(t *testing.T, component templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := component.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}
