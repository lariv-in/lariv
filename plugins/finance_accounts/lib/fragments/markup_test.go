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

	picker := fragments.PickerPage(fragments.PickerView{
		Title:      "Select account",
		StorageKey: "finance-accounts-picker",
		Action:     "/accounts/select",
		ForID:      "parent_id",
		OnlyGroup:  true,
		Schema:     "{}",
		ColHeaders: []fragments.Column{{Key: "code", Label: "Code"}, {Key: "name", Label: "Name"}},
		Enabled:    map[string]bool{"code": true, "name": true},
		Rows: []fragments.TableRow{
			{Href: "/accounts/select?for=parent_id&group=1", Title: "..", Cells: []string{"", ".."}},
			{IDText: "10", DrillHref: "/accounts/select?for=parent_id&group=1&parent_id=10", Title: "1000 — Assets", Cells: []string{"1000", "Assets"}},
		},
	})
	var pbuf bytes.Buffer
	if err := picker.Render(context.Background(), &pbuf); err != nil {
		t.Fatalf("PickerPage Render: %v", err)
	}
	phtml := pbuf.String()
	if !strings.Contains(phtml, `<lariv-table-row href="/accounts/select?for=parent_id&amp;group=1">`) {
		t.Fatalf("expected parent-up row in picker HTML: %s", phtml)
	}
	if !strings.Contains(phtml, `value="10"`) || !strings.Contains(phtml, `data-lariv-reload>Open</a>`) {
		t.Fatalf("expected selectable group row with Open drill link in picker HTML: %s", phtml)
	}
}
