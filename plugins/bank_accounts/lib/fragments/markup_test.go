package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func newMarkupTestApp(t *testing.T) (*core.App, map[string]webcomponents.Component) {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("codemirror components: %v", err)
	}
	if err := codemirror.SeedDefaultLanguages(app); err != nil {
		t.Fatalf("codemirror languages: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return nil
	})); err != nil {
		t.Fatalf("users topbar: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	return app, reg
}

func renderHTML(t *testing.T, app *core.App, reg map[string]webcomponents.Component, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	doc := webcomponents.Document(app, reg, c)
	if err := doc.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func TestListPageMarkup(t *testing.T) {
	app, reg := newMarkupTestApp(t)
	cols := []webcomponents.ColumnOption{
		{Key: "name", Label: "Name", Enabled: true},
		{Key: "account_number", Label: "Account Number", Enabled: true},
		{Key: "bank", Label: "Bank", Enabled: true},
	}
	page := Page{
		Title:  "Bank Accounts",
		Crumbs: []Crumb{{Label: "Bank Accounts"}},
		Sidebar: Sidebar(SidebarView{
			Sections: []SidebarSection{{
				Title: "Bank Accounts",
				Items: []SidebarItem{{Title: "Bank Accounts", Href: "/dashboard/bank-accounts", Active: true}},
			}},
		}),
		Main: ListPage(ListView{
			Action:     "/dashboard/bank-accounts",
			CreateHref: "/dashboard/bank-accounts/create",
			Columns:    cols,
			Rows: []BankAccountRow{{
				IDText:        "1",
				Name:          "Operating",
				AccountNumber: "123456",
				Href:          "/dashboard/bank-accounts/1",
			}},
			Page:  1,
			Pages: 1,
		}),
	}

	html := renderHTML(t, app, reg, Nav(page))
	for _, want := range []string{
		`storage-key="bank-accounts-list"`,
		`<lariv-table-enabled-columns`,
		`<lariv-codemirror-singleline`,
		`<lariv-sidebar-menu`,
		`href="/dashboard/bank-accounts/1"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected %q in rendered HTML", want)
		}
	}
	if strings.Contains(html, "<svg") {
		t.Fatalf("unexpected inline <svg> in rendered HTML")
	}
}

func TestPickerHasUniqueStorageKeyAndAllColumns(t *testing.T) {
	app, reg := newMarkupTestApp(t)

	pickerHTML := renderHTML(t, app, reg, PickerPage(PickerView{
		Action: "/dashboard/bank-accounts/pick",
		ForID:  "bank_account",
		Columns: []webcomponents.ColumnOption{
			{Key: "name", Label: "Name", Enabled: true},
			{Key: "account_number", Label: "Account Number", Enabled: true},
		},
		Page:  1,
		Pages: 1,
	}))
	if !strings.Contains(pickerHTML, `storage-key="bank-accounts-picker"`) {
		t.Fatalf("missing bank-accounts-picker storage-key")
	}
	if !strings.Contains(pickerHTML, `<lariv-table-enabled-columns`) || !strings.Contains(pickerHTML, `<lariv-codemirror-singleline`) {
		t.Fatalf("picker missing enabled columns or search bar")
	}
}
