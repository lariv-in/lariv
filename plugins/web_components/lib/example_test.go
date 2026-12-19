package lib_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleRegister() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")

	if err := webcomponents.RegisterRoutes(app); err != nil {
		fmt.Println("routes err:", err)
		return
	}
	_ = webcomponents.Register(app, webcomponents.Component{
		Tag:    "dep-el",
		Source: `export const label = "ok";`,
	})
	_ = webcomponents.Register(app, webcomponents.Component{
		Tag:    "user-card",
		Source: `import { label } from "./dep-el.js"; export const v = label;`,
	})
	// Re-hash components so user-card's version covers dep-el's version.
	_ = webcomponents.RepinVersions(app)

	reg, _ := webcomponents.FromApp(app)
	path, _ := webcomponents.ScriptPath(app, reg["user-card"])
	fmt.Println("has version:", strings.Contains(path, "?v="+reg["user-card"].Version))
	fmt.Println("path prefix:", strings.HasPrefix(path, "/web-components/user-card.js?v="))

	// Output:
	// has version: true
	// path prefix: true
}

func ExampleHandler() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	_ = webcomponents.Register(app, webcomponents.Component{
		Tag:    "dep-el",
		Source: `export const n = 1;`,
	})
	_ = webcomponents.Register(app, webcomponents.Component{
		Tag:    "app-el",
		Source: `import { n } from "./dep-el.js"; export const v = n;`,
	})
	_ = webcomponents.RepinVersions(app)
	reg, _ := webcomponents.FromApp(app)

	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", webcomponents.Handler(reg))

	// Versioned request: immutable cache + rewritten import specifier.
	req := httptest.NewRequest(http.MethodGet, "/web-components/app-el.js?v="+reg["app-el"].Version, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	fmt.Println("status:", rec.Code)
	fmt.Println("cache:", rec.Header().Get("Cache-Control"))
	fmt.Println("rewritten:", strings.Contains(rec.Body.String(), "./dep-el.js?v="+reg["dep-el"].Version))

	// Mismatched version returns 404.
	reqBad := httptest.NewRequest(http.MethodGet, "/web-components/app-el.js?v=stale", nil)
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	fmt.Println("stale status:", recBad.Code)

	// Unversioned request serves with no-cache.
	reqNoV := httptest.NewRequest(http.MethodGet, "/web-components/app-el.js", nil)
	recNoV := httptest.NewRecorder()
	mux.ServeHTTP(recNoV, reqNoV)
	fmt.Println("unversioned cache:", recNoV.Header().Get("Cache-Control"))

	// Output:
	// status: 200
	// cache: public, max-age=31536000, immutable
	// rewritten: true
	// stale status: 404
	// unversioned cache: no-cache
}

func ExampleParseColumns() {
	specs := []webcomponents.ColumnSpec{
		{Key: "name", Label: "Name", Default: true},
		{Key: "email", Label: "Email", Default: true},
		{Key: "notes", Label: "Notes"},
	}

	fmt.Println("defaults:", webcomponents.DefaultColumns(specs))

	_, enabled, encoded := webcomponents.ParseColumns("name,email", specs)
	fmt.Println("default match encoded:", fmt.Sprintf("%q", encoded), "notes:", enabled["notes"])

	_, enabled, encoded = webcomponents.ParseColumns("name,notes", specs)
	fmt.Println("custom encoded:", encoded, "email:", enabled["email"], "notes:", enabled["notes"])

	// Output:
	// defaults: name,email
	// default match encoded: "" notes: false
	// custom encoded: name,notes email: false notes: true
}

func ExamplePageWindow() {
	fmt.Println("window 1/10:", webcomponents.PageWindow(1, 10))
	fmt.Println("window 5/10:", webcomponents.PageWindow(5, 10))
	fmt.Println("pages:", webcomponents.PageCount(50, 12))
	fmt.Println("page size fallback:", webcomponents.ParsePageSize("999"))

	// Output:
	// window 1/10: [1 2 3 4 5 0 10]
	// window 5/10: [1 0 4 5 6 0 10]
	// pages: 5
	// page size fallback: 12
}

func ExampleParseSelectedLinesValues() {
	cols := []webcomponents.SelectedColumn{
		{Key: "name", Label: "Name", Sortable: true},
		{Key: "code", Label: "Code", Sortable: false},
	}
	vals := url.Values{
		"ids":       {"10,20", "10", "abc", "30"},
		"sort":      {"-name"},
		"page":      {"2"},
		"page_size": {"25"},
		"for":       {"picker-1"},
	}

	q := webcomponents.ParseSelectedLinesValues(vals, cols)
	key, desc := q.SortColumn()
	fmt.Println("ids:", q.Int64IDs(), "sort:", key, desc, "page:", q.Page, "size:", q.PageSize, "for:", q.For)

	// Unsortable or unknown columns are dropped.
	bad := webcomponents.ParseSelectedLinesValues(url.Values{"sort": {"code"}}, cols)
	fmt.Println("dropped sort:", fmt.Sprintf("%q", bad.Sort))

	// Output:
	// ids: [10 20 30] sort: name true page: 2 size: 25 for: picker-1
	// dropped sort: ""
}
