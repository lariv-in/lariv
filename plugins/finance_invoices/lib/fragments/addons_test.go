package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func renderHTML(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func hubWithExtra(columns string) HubView {
	specs := []webcomponents.ColumnSpec{{Key: "number", Label: "Number"}, {Key: "sites", Label: "Sites"}}
	cols, enabled, _ := webcomponents.ParseColumns(columns, specs)
	return HubView{
		Title:        "Invoices",
		StorageKey:   "k",
		Action:       "/hub",
		Columns:      cols,
		Enabled:      enabled,
		ExtraColumns: []HubExtraColumn{{Key: "sites", Title: "Sites"}},
		Rows: []HubRow{
			{Href: "/i/1", Number: "INV-1", Extra: map[string]string{"sites": "Foo <b>Tower</b>"}},
			{Href: "/i/2", Number: "INV-2"},
		},
		Page: 1, Pages: 1, PageSize: 12,
	}
}

func TestHubPageRendersExtraColumnsAndRespectsEnabled(t *testing.T) {
	html := renderHTML(t, HubPage(hubWithExtra("")))
	for _, want := range []string{
		`data-column="sites"`,
		`<span>Sites</span>`,
		`<span>Foo &lt;b&gt;Tower&lt;/b&gt;</span>`, // escaped
		`<span></span>`,                             // row without a value
	} {
		if !strings.Contains(html, want) {
			t.Errorf("hub missing %q\n%s", want, html)
		}
	}

	off := renderHTML(t, HubPage(hubWithExtra("number")))
	if strings.Contains(off, "<span>Sites</span>") || strings.Contains(off, "Foo &lt;b&gt;") {
		t.Errorf("disabled extra column rendered\n%s", off)
	}
	if !strings.Contains(off, `data-column="sites"`) {
		t.Errorf("disabled extra column missing from the picker\n%s", off)
	}
}

func TestHubPageWithoutExtraColumnsIsUnchanged(t *testing.T) {
	v := hubWithExtra("")
	v.ExtraColumns = nil
	v.Columns = v.Columns[:1]
	html := renderHTML(t, HubPage(v))
	if strings.Contains(html, "Sites") {
		t.Errorf("unexpected extra column\n%s", html)
	}
}

func TestInvoiceFormRendersAddonSectionsBelowLines(t *testing.T) {
	plain := renderHTML(t, InvoiceForm(InvoiceFormView{Title: "t", Action: "/a", LinesJSON: "[]"}))
	if strings.Contains(plain, `data-slot="addons"`) {
		t.Fatalf("addon area rendered without addons\n%s", plain)
	}
	with := renderHTML(t, InvoiceForm(InvoiceFormView{
		Title: "t", Action: "/a", LinesJSON: "[]",
		Addons: []templ.Component{templ.Raw(`<input name="site">`), templ.Raw(`<i id="second"></i>`)},
	}))
	lines, slot := strings.Index(with, "<lariv-input-invoice-lines"), strings.Index(with, `data-slot="addons"`)
	if lines < 0 || slot < lines || strings.Index(with, `name="site"`) < slot || strings.Index(with, `id="second"`) < strings.Index(with, `name="site"`) {
		t.Fatalf("addon sections misplaced\n%s", with)
	}
}
