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

// rawElements are plain HTML elements that the lariv components replace. A fragment must not
// render any of them.
var rawElements = map[string]bool{
	"table": true, "form": true, "input": true, "button": true, "nav": true,
	"dl": true, "dd": true, "dt": true, "section": true, "h1": true, "h2": true, "p": true,
}

// linkHosts are the elements that may hold a plain <a>: the row name link and the pager links.
var linkHosts = map[string]bool{"lariv-table-row": true, "lariv-table-pagination": true}

func renderString(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func assertNoRawHTML(t *testing.T, markup string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var walk func(n *html.Node, inLinkHost bool)
	walk = func(n *html.Node, inLinkHost bool) {
		if n.Type == html.ElementNode {
			if rawElements[n.Data] {
				t.Errorf("raw <%s> rendered; use a lariv component instead", n.Data)
			}
			if n.Data == "a" && !inLinkHost {
				t.Errorf("raw <a> rendered outside lariv-table-row or lariv-table-pagination: %s", markup)
			}
			for _, attr := range n.Attr {
				if attr.Key == "class" && strings.Contains(attr.Val, "fs-") {
					t.Errorf("rendered legacy class %q", attr.Val)
				}
			}
			inLinkHost = inLinkHost || linkHosts[n.Data]
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inLinkHost)
		}
	}
	walk(doc, false)
}

func sampleRows() []Row {
	return []Row{
		{ID: 1, IDText: "1", Name: "docs", Href: "/dashboard/filesystem/1", Kind: "Folder", Size: "", Owner: "Ada", Modified: "today", IsDirectory: true},
		{ID: 2, IDText: "2", Name: "notes.txt", Href: "/dashboard/filesystem/2", Kind: "File", Size: "5 B", Owner: "Ada", Modified: "today"},
	}
}

// A rejected search shows its error in the filter form's inputs slot, above the table.
func TestListPageShowsSearchErrorInFilterForm(t *testing.T) {
	t.Parallel()
	markup := renderString(t, ListPage(ListView{
		Query: "size > 2", Error: "invalid search: bad query", FilterAction: "/fs/browse", Page: 1, Pages: 1,
	}))
	errAt := strings.Index(markup, `<lariv-container-error slot="inputs"`)
	tableAt := strings.Index(markup, "<lariv-table")
	if errAt < 0 || !strings.Contains(markup, `message="invalid search: bad query"`) {
		t.Fatalf("filter form does not show the search error: %s", markup)
	}
	if tableAt < 0 || errAt > tableAt {
		t.Fatalf("search error is not above the table: %s", markup)
	}
}

func TestFragmentsRenderWithoutRawHTML(t *testing.T) {
	t.Parallel()
	cases := map[string]templ.Component{
		"list with bulk and pager": ListPage(ListView{
			Query: "notes", FilterAction: "/fs/1/browse", CreateHref: "/fs/create", BulkDownloadHref: "/fs/bulk-download",
			BulkMoveHref: "/fs/bulk-move", BulkDeleteHref: "/fs/bulk-delete", Rows: sampleRows(),
			Page: 2, Pages: 3, PrevHref: "/fs/1/browse?page=1", NextHref: "/fs/1/browse?page=3",
			CanCreate: true, CanBulk: true,
		}),
		"empty list": ListPage(ListView{FilterAction: "/fs/browse", Page: 1, Pages: 1}),
		"file detail with editor": DetailPage(DetailView{
			Name: "notes.txt", Kind: "File", Size: "5 B", Owner: "Ada", Role: "owner", Access: "private",
			Modified: "today", DownloadHref: "/fs/2/download", EditHref: "/fs/2/edit", MoveHref: "/fs/2/move",
			PermissionsHref: "/fs/2/permissions", DeleteHref: "/fs/2/delete", PdfHref: "/fs/2/pdf",
			EditableText: true, Content: "hello", ContentHref: "/fs/2/content",
			Actions: []ActionLink{{Label: "Open", Href: "/x"}},
		}),
		"folder detail": DetailPage(DetailView{Name: "docs", Kind: "Folder", IsDirectory: true, DownloadHref: "/fs/1/download"}),
		"node form": NodeForm(FormView{
			Title: "New folder or file", Action: "/fs/create", Submit: "Create", Error: "name taken", Cancel: "/fs",
			ShowName: true, ShowParent: true, Parent: FieldValue{ID: 1, Display: "docs", Href: "/pick"},
			ShowFile: true, FileName: "file", FileLabel: "File", FileRequired: true, MultiFile: true,
			ShowMove: true, Destination: FieldValue{ID: 2, Display: "notes", Href: "/pick2"}, IDs: []string{"3"},
		}),
		"delete confirm": DeleteConfirm(FormView{
			Title: "Delete", Action: "/fs/2/delete", Cancel: "/fs/2", Message: "This cannot be undone.", IDs: []string{"2"},
		}),
		"permissions form": PermissionsForm(PermissionsView{
			Title: "Permissions", Action: "/fs/permissions", Cancel: "/fs", Owner: FieldValue{ID: 1, Display: "Ada", Href: "/pick"},
			Role: "staff", OwnerView: true, RoleOpen: true, ShowInside: true, ApplyInside: true, ShowAll: true,
		}),
		"picker":       PickerPage(PickerView{ForID: "destination", Title: "Pick a folder", Root: true, RootName: "Root", Rows: []PickRow{{IDText: "1", Name: "docs", Display: "docs"}}, Empty: "Nothing"}),
		"empty picker": PickerPage(PickerView{ForID: "destination", Title: "Pick a folder", RootName: "Root", Empty: "Nothing here"}),
		"pdf preview":  PDFPage(PDFView{Title: "a.typ", Source: "= Hello", Back: "/fs/3", Args: "{}"}),
		"error page":   ErrorPage("Could not complete that", "Something went wrong. Try again."),
		"sidebar": Sidebar(SidebarView{
			ListHref: "/fs/browse", PermissionsHref: "/fs/permissions", ShowPermissions: true,
		}),
	}
	for name, component := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assertNoRawHTML(t, renderString(t, component))
		})
	}
}

// TestFileDetailEditorUsesCodeTextarea checks the editor a file detail page renders: a code textarea
// that carries the file's language, and no "Contents" heading on the form.
func TestFileDetailEditorUsesCodeTextarea(t *testing.T) {
	t.Parallel()
	markup := renderString(t, DetailPage(DetailView{
		Name: "app.js", Kind: "File", EditableText: true, Content: "let x = 1", Language: "js", ContentHref: "/fs/2/content",
	}))
	for _, want := range []string{
		`<lariv-form method="POST" action="/fs/2/content">`,
		`<lariv-input-code-textarea name="content" label="Contents" language="js" value="let x = 1">`,
	} {
		if !strings.Contains(markup, want) {
			t.Errorf("detail missing %s: %s", want, markup)
		}
	}
	if strings.Contains(markup, `title="Contents"`) {
		t.Errorf("detail form still has a Contents title: %s", markup)
	}
}

func TestListPageRendersSelectionAndModalActions(t *testing.T) {
	t.Parallel()
	markup := renderString(t, ListPage(ListView{
		FilterAction: "/fs/browse", CreateHref: "/fs/create", BulkDownloadHref: "/fs/bulk-download",
		BulkMoveHref: "/fs/bulk-move", BulkDeleteHref: "/fs/bulk-delete", Rows: sampleRows(), Pages: 1, Page: 1,
		CanCreate: true, CanBulk: true,
	}))
	for _, want := range []string{
		`<lariv-form method="GET" action="/fs/browse">`,
		`<lariv-selection id="fs-selection"`,
		`<lariv-table-row multi for="fs-selection" value="1" display="docs">`,
		`<lariv-selection-action mode="download" href="/fs/bulk-download"`,
		`<lariv-selection-action mode="modal" href="/fs/bulk-move"`,
		`<lariv-selection-action mode="modal" href="/fs/bulk-delete"`,
		`<lariv-button-modal slot="actions" href="/fs/create"`,
	} {
		if !strings.Contains(markup, want) {
			t.Errorf("list missing %s", want)
		}
	}
}

// TestFormChildrenAreSlotted guards against children that no slot accepts. lariv-form has only
// inputs, actions, and body slots, so an unslotted child is silently not rendered.
func TestFormChildrenAreSlotted(t *testing.T) {
	t.Parallel()
	cases := map[string]templ.Component{
		"list":        ListPage(ListView{FilterAction: "/fs/browse", Pages: 1, Page: 1}),
		"node form":   NodeForm(FormView{Action: "/fs/create", Submit: "Create", Cancel: "/fs", ShowName: true}),
		"delete":      DeleteConfirm(FormView{Action: "/fs/2/delete", Cancel: "/fs/2"}),
		"permissions": PermissionsForm(PermissionsView{Action: "/fs/permissions", Cancel: "/fs"}),
		"detail":      DetailPage(DetailView{Name: "notes.txt", EditableText: true, ContentHref: "/fs/2/content"}),
	}
	for name, component := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			doc, err := html.Parse(strings.NewReader(renderString(t, component)))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			var walk func(n *html.Node)
			walk = func(n *html.Node) {
				if n.Type == html.ElementNode && n.Data == "lariv-form" {
					for c := n.FirstChild; c != nil; c = c.NextSibling {
						if c.Type != html.ElementNode {
							continue
						}
						if !hasAttr(c, "slot") {
							t.Errorf("<%s> child of lariv-form has no slot and would not render", c.Data)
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

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

// TestBodyLoadsComponentScripts guards the modal fix: a fetched modal must carry a script tag for
// every component it uses, or the element stays unregistered after insertion.
func TestBodyLoadsComponentScripts(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	reg := map[string]webcomponents.Component{}
	tags := []string{"lariv-modal", "lariv-container-error", "lariv-field-title"}
	for _, tag := range tags {
		reg[tag] = webcomponents.Component{Tag: tag, Source: "export {};", Version: "v1"}
	}
	app.SetItem(&reg, "web_components")
	markup := renderString(t, webcomponents.Document(app, reg, Body(Page{Modal: true, Main: ErrorPage("Title", "message")})))
	for _, tag := range tags {
		want := `src="/web-components/` + tag + `.js?v=v1"`
		if !strings.Contains(markup, want) {
			t.Errorf("modal fragment missing script for %s: %s", tag, markup)
		}
	}
	if strings.Contains(markup, "lariv:web-components") {
		t.Errorf("slot comment left in output")
	}
}

func TestBodyWrapsModalPagesOnly(t *testing.T) {
	t.Parallel()
	inner := ErrorPage("Title", "message")

	modal := renderString(t, Body(Page{Modal: true, Main: inner}))
	if !strings.HasPrefix(modal, "<lariv-modal>") || !strings.Contains(modal, "</lariv-modal>") {
		t.Fatalf("modal page not wrapped in lariv-modal: %s", modal)
	}

	plain := renderString(t, Body(Page{Main: inner}))
	if strings.Contains(plain, "<lariv-modal>") {
		t.Fatalf("plain page should not be wrapped: %s", plain)
	}
}
