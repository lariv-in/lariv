package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"golang.org/x/net/html"
)

var rawElements = map[string]bool{
	"table": true, "form": true, "input": true, "button": true, "nav": true,
	"dl": true, "dd": true, "dt": true, "section": true, "h1": true, "h2": true, "p": true,
}

func renderString(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func TestFragmentsRenderWithoutRawHTML(t *testing.T) {
	t.Parallel()
	cases := map[string]templ.Component{
		"upload form": ArchiveUploadForm(FormView{
			Title: "Sync folder from archive", Action: "/fs/archive-sync", Submit: "Sync archive",
			Error: "bad archive", Cancel: "/fs", Message: "msg", FileAccept: ".zip",
			ProgressID: "123", ProgressURL: "/fs/archive-sync/progress/123",
		}),
		"result": ArchiveResult(ArchiveResultView{
			Title: "Archive synced", Format: "zip", Back: "/fs",
			Rows: []ResultRow{{Label: "Files updated", Value: "2"}},
		}),
		"error page":    ErrorPage("Could not complete that", "db error"),
		"sidebar entry": SidebarModalEntry("/fs/archive-sync", "Sync archive"),
	}
	for name, comp := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			markup := renderString(t, comp)
			doc, err := html.Parse(strings.NewReader(markup))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			var walk func(*html.Node)
			walk = func(n *html.Node) {
				if n.Type == html.ElementNode {
					if rawElements[n.Data] || n.Data == "svg" || n.Data == "a" {
						t.Errorf("raw <%s> rendered in %s", n.Data, name)
					}
					if n.Data == "lariv-form" {
						for c := n.FirstChild; c != nil; c = c.NextSibling {
							if c.Type == html.ElementNode {
								hasSlot := false
								for _, a := range c.Attr {
									if a.Key == "slot" {
										hasSlot = true
										break
									}
								}
								if !hasSlot {
									t.Errorf("<%s> child of lariv-form has no slot", c.Data)
								}
							}
						}
					}
				}
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c)
				}
			}
			walk(doc)
		})
	}
}

func TestBodyWrapsModalAndLoadsScripts(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatal(err)
	}
	reg := map[string]webcomponents.Component{}
	for _, tag := range []string{"lariv-modal", "lariv-form", "lariv-container-column", "lariv-container-error", "lariv-input-file", "lariv-input-text", "lariv-zip-progress", "lariv-container-row", "lariv-button-submit", "lariv-button-link"} {
		reg[tag] = webcomponents.Component{Tag: tag, Source: "export {};", Version: "v1"}
	}
	app.SetItem(&reg, "web_components")

	form := ArchiveUploadForm(FormView{
		Title: "Sync folder from archive", Action: "/fs/archive-sync", Submit: "Sync archive",
		Cancel: "/fs", ProgressID: "1", ProgressURL: "/fs/archive-sync/progress/1",
	})
	modal := renderString(t, webcomponents.Document(app, reg, Body(Page{Modal: true, Main: form})))
	if !strings.Contains(modal, "<lariv-modal>") || !strings.Contains(modal, `src="/web-components/lariv-zip-progress.js?v=v1"`) {
		t.Fatalf("modal markup missing modal or script: %s", modal)
	}
	plain := renderString(t, Body(Page{Modal: false, Main: form}))
	if strings.Contains(plain, "<lariv-modal>") {
		t.Fatalf("plain body must not wrap in <lariv-modal>: %s", plain)
	}
}
