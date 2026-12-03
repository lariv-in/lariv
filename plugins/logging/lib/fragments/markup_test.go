package fragments_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	jsondifflib "github.com/lariv-in/lariv/plugins/lariv_jsondiff/lib"
	"github.com/lariv-in/lariv/plugins/logging/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestListPageMarkupAndScripts(t *testing.T) {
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
		t.Fatalf("codemirror: %v", err)
	}
	if err := jsondifflib.RegisterComponents(app); err != nil {
		t.Fatalf("jsondiff: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	view := fragments.ListView{
		Query:        "schema_name:users",
		Schema:       `{"fields":[{"name":"schema_name"},{"name":"table_name"}]}`,
		FilterAction: "/dashboard/logs",
		Sort:         "CreatedAt DESC",
		Page:         2,
		Pages:        3,
		PrevHref:     "/dashboard/logs?sort=CreatedAt+DESC",
		NextHref:     "/dashboard/logs?page=3&sort=CreatedAt+DESC",
		SortWhen:     fragments.SortHeader{Label: "When", Dir: "desc", Href: "/dashboard/logs?sort=CreatedAt+ASC"},
		SortSchema:   fragments.SortHeader{Label: "Schema", Dir: "", Href: "/dashboard/logs?sort=SchemaName+ASC"},
		SortTable:    fragments.SortHeader{Label: "Table", Dir: "asc", Href: "/dashboard/logs?sort=TableName+DESC"},
		SortKind:     fragments.SortHeader{Label: "Kind", Dir: "", Href: "/dashboard/logs?sort=LogKind+ASC"},
		Rows: []fragments.LogRow{
			{
				Href:       "/dashboard/logs/99",
				CreatedAt:  "2026-11-26 18:00",
				SchemaName: "users",
				TableName:  "users",
				RowID:      "42",
				LogKind:    "Update",
				User:       "Ada",
			},
		},
	}

	doc := webcomponents.Document(app, reg, fragments.Body(fragments.Page{
		Title: "Logs",
		Main:  fragments.ListPage(view),
	}))
	var buf bytes.Buffer
	if err := doc.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	html := buf.String()

	for _, want := range []string{
		`<lariv-form method="QUERY" action="/dashboard/logs"`,
		`storage-key="logging-list"`,
		`views="list"`,
		`<lariv-codemirror-singleline`,
		`<lariv-table-enabled-columns slot="actions">`,
		`data-column="when"`,
		`data-reset`,
		`<lariv-icon name="arrow-down"></lariv-icon>`,
		`<lariv-icon name="arrow-up"></lariv-icon>`,
		`lariv-codemirror-singleline.js?v=`,
		`<lariv-table-pagination slot="pagination">`,
		`aria-current="page">2</a>`,
		`rel="prev">Previous</a>`,
		`rel="next">Next</a>`,
		`<span>Ada</span>`,
		`href="/dashboard/logs/99"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in rendered HTML:\n%s", want, html)
		}
	}
	if strings.Contains(html, "/users/") {
		t.Fatalf("list row unexpectedly links to user:\n%s", html)
	}
	if strings.Contains(html, "<lariv-json-diff") || strings.Contains(html, `data-column="description"`) {
		t.Fatalf("list page must not render description column:\n%s", html)
	}
	if strings.Contains(html, "<svg") {
		t.Fatalf("rendered HTML contains inline <svg>:\n%s", html)
	}
	if strings.Contains(html, "</script></script>") {
		t.Fatalf("unescaped script tag inside JSON payload")
	}
}

func TestDetailPageMarkupAndScripts(t *testing.T) {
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
	if err := jsondifflib.RegisterComponents(app); err != nil {
		t.Fatalf("jsondiff: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	view := fragments.DetailView{
		ID:           "99",
		Title:        "Update users.users #42",
		CreatedAt:    "2026-11-26 18:00:00 IST",
		CreatedAtUTC: "2026-11-26T12:30:00Z",
		SchemaName:   "users",
		TableName:    "users",
		RowID:        "42",
		LogKind:      "Update",
		User:         "System / Unauthenticated",
		CompanyID:    "None",
		LeftJSON:     `{"name":"Old"}`,
		RightJSON:    `{"name":"New"}`,
		RawJSON:      "{\n  \"before\": {\"name\": \"Old\"},\n  \"after\": {\"name\": \"New\"}\n}",
	}

	doc := webcomponents.Document(app, reg, fragments.Body(fragments.Page{
		Title: view.Title,
		Main:  fragments.DetailPage(view),
	}))
	var buf bytes.Buffer
	if err := doc.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	html := buf.String()

	for _, want := range []string{
		`<lariv-detail-header title="Update users.users #42"></lariv-detail-header>`,
		`<lariv-field-text label="Log ID">99</lariv-field-text>`,
		`<lariv-field-text label="User">System / Unauthenticated</lariv-field-text>`,
		`<lariv-field-text label="Company ID">None</lariv-field-text>`,
		`<lariv-json-diff`,
		`lariv-json-diff.js?v=`,
		`Stored Payload (JSONB)`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("detail markup missing %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "Back to logs") || strings.Contains(html, "<lariv-button-link") {
		t.Fatalf("detail markup unexpectedly contains back button:\n%s", html)
	}
	if strings.Contains(html, "<svg") {
		t.Fatalf("detail markup contains inline <svg>")
	}
}
