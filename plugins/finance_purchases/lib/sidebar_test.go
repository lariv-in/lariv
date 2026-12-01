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

func TestDraftPurchaseDetailSidebar(t *testing.T) {
	app := recordSidebarApp(t)
	html := renderSidebar(t, purchaseRecordSidebar(app, "draft", 3, "PO/3"))
	for _, want := range []string{
		`<lariv-sidebar-menu title="Purchase: Draft PO/3">`,
		`href="/dashboard/finance-purchases/i/3" active`,
		`Draft Purchase Detail`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
}

func TestPurchaseSectionCrumbs(t *testing.T) {
	app := recordSidebarApp(t)
	draft := purchaseSectionCrumbs(app, "draft", 3, "PO/3", "")
	if len(draft) != 2 || draft[0].Href != "/dashboard/finance-purchases/drafts" || draft[1].Label != "Draft PO/3" || draft[1].Href != "" {
		t.Fatalf("draft crumbs = %+v", draft)
	}
	cancel := purchaseSectionCrumbs(app, "posted", 8, "", "Cancel")
	if len(cancel) != 3 || cancel[1].Label != "#8" || cancel[1].Href != "/dashboard/finance-purchases/posted/8" || cancel[2].Label != "Cancel" {
		t.Fatalf("cancel crumbs = %+v", cancel)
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
