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
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	return app
}

func TestRegisterComponents(t *testing.T) {
	app := newTestApp(t)
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	c, ok := reg[Tag]
	if !ok {
		t.Fatalf("component %q not registered", Tag)
	}
	if !strings.Contains(c.Source, Tag) {
		t.Fatalf("component source does not define %q", Tag)
	}
	if err := RegisterComponents(app); err == nil {
		t.Fatal("expected duplicate registration error")
	}
}

func TestDocumentInjectsJsonDiffScript(t *testing.T) {
	app := newTestApp(t)
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	doc := webcomponents.Document(app, reg, templ.Raw(`<!DOCTYPE html><html><head><title>Logs</title></head><body><lariv-json-diff left="null" right="{&quot;a&quot;:1}"></lariv-json-diff></body></html>`))
	var buf bytes.Buffer
	if err := doc.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Document.Render: %v", err)
	}
	html := buf.String()
	scriptPath, err := webcomponents.ScriptPath(app, reg[Tag])
	if err != nil {
		t.Fatalf("ScriptPath: %v", err)
	}
	want := `<script type="module" src="` + scriptPath + `"></script>`
	if !strings.Contains(html, want) {
		t.Fatalf("expected %q in rendered document:\n%s", want, html)
	}
	if !strings.Contains(html, want+"</head>") && !strings.Contains(html, want+"\n</head>") {
		headEnd := strings.Index(html, "</head>")
		scriptPos := strings.Index(html, want)
		if headEnd < 0 || scriptPos < 0 || scriptPos > headEnd {
			t.Fatalf("script tag was not injected inside <head>:\n%s", html)
		}
	}
	// Verify valid HTTP route registration for the component asset.
	if _, err := httplib.Path(app, "web_components", "component", Tag+".js"); err != nil {
		t.Fatalf("component route missing: %v", err)
	}
	_ = http.MethodGet
}
