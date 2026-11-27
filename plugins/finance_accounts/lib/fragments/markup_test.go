package fragments_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestShellAndListMarkup(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	}))
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	page := fragments.Page{
		Title: "Accounts",
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Chart of Accounts",
			StorageKey: "finance-accounts-list",
			Action:     "/dashboard/finance",
			Schema:     "{}",
		}),
	}
	var buf bytes.Buffer
	if err := webcomponents.Document(app, reg, fragments.Shell(app, context.Background(), page)).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	html := buf.String()
	if strings.Contains(html, "<svg") {
		t.Fatalf("rendered HTML must not contain inline <svg>")
	}
	if !strings.Contains(html, `storage-key="finance-accounts-list"`) {
		t.Fatalf("expected storage-key in rendered HTML")
	}
}
