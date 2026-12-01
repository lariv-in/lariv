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

func TestTaxDetailSidebar(t *testing.T) {
	app := recordSidebarApp(t)
	html := renderSidebar(t, taxRecordSidebar(app, 5, "GST"))
	for _, want := range []string{
		`<lariv-sidebar-menu title="Tax: GST">`,
		`href="/dashboard/finance-taxes/t/5" active`,
		`Tax Detail`,
	} {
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
