package lib

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// serve fetches a component script as the loader does, without ?v=. The path comes from the route
// that web_components mounted, and the app's mounted routes serve it the way the http server would.
func serve(t *testing.T, app *core.App, tag string) string {
	t.Helper()
	path, err := httplib.Path(app, "web_components", "component", tag+".js")
	if err != nil {
		t.Fatalf("component route: %v", err)
	}
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	mux := http.NewServeMux()
	for _, get := range *routes {
		route, err := get(app)
		if err != nil {
			t.Fatal(err)
		}
		mux.Handle(route.String(), route.Handler)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d", path, rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	return string(body)
}

func TestRegisterComponents(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	reg := registry(t, app)

	for _, tag := range []string{"lariv-input-code-textarea", "lariv-codemirror-singleline"} {
		if _, ok := reg[tag]; !ok {
			t.Fatalf("expected %s in the registry", tag)
		}
	}

	textarea := serve(t, app, "lariv-input-code-textarea")
	if !strings.Contains(textarea, `customElements.define("lariv-input-code-textarea"`) {
		t.Fatal("textarea missing define")
	}
	// The textarea is the shared editor, so it must not import anything relative.
	if strings.Contains(textarea, "./lariv-") {
		t.Fatal("textarea bundle has a relative import")
	}
	// Language modules and the singleline element import these names from the textarea.
	for _, name := range []string{"registerCodeLanguage", "findCodeLanguage", "loadCodeLanguage", "StreamLanguage", "classHighlighter", "EditorState", "HighlightStyle"} {
		if !strings.Contains(textarea, " as "+name) {
			t.Fatalf("textarea does not export %s", name)
		}
	}
	// Language modules load through the route template the page provides, never a hardcoded path.
	if !strings.Contains(textarea, "script[data-lariv-routes]") {
		t.Fatal("textarea does not read the route template from the page")
	}
	if strings.Contains(textarea, "/web-components/") {
		t.Fatal("textarea hardcodes the web-components path")
	}
}

func TestSinglelineElement(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)

	single := serve(t, app, "lariv-codemirror-singleline")
	if !strings.Contains(single, `customElements.define("lariv-codemirror-singleline"`) {
		t.Fatal("singleline missing define")
	}
	if !strings.Contains(single, "lariv-codemirror-singleline-submit") {
		t.Fatal("singleline does not dispatch lariv-codemirror-singleline-submit")
	}
	if strings.Contains(single, "lariv-filter-submit") || strings.Contains(single, "lariv-input-filter") {
		t.Fatal("singleline still uses the old filter name")
	}
	// It shares the editor's copy of CodeMirror and its language registry.
	if !strings.Contains(single, `from"./lariv-input-code-textarea.js?v=`) {
		t.Fatal("singleline does not import the shared editor module")
	}
	if strings.Contains(single, "@codemirror/state") || strings.Contains(single, "@lezer/") {
		t.Fatal("singleline bundles its own copy of CodeMirror")
	}
}
