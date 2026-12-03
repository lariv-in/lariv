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

// columnPickerElements are the raw controls slotted inside <lariv-table-enabled-columns>.
var columnPickerElements = map[string]bool{"input": true, "button": true}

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
	var walk func(n *html.Node, inLinkHost bool, inColumnPicker bool)
	walk = func(n *html.Node, inLinkHost bool, inColumnPicker bool) {
		if n.Type == html.ElementNode {
			if rawElements[n.Data] && !(inColumnPicker && columnPickerElements[n.Data]) {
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
			inColumnPicker = inColumnPicker || n.Data == "lariv-table-enabled-columns"
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inLinkHost, inColumnPicker)
		}
	}
	walk(doc, false, false)
}

func sampleRows() []Row {
	return []Row{
		{ID: 1, IDText: "1", Name: "docs", Href: "/dashboard/filesystem/1", Kind: "Folder", Size: "", Owner: "Ada", Modified: "today", IsDirectory: true},
		{ID: 2, IDText: "2", Name: "notes.txt", Href: "/dashboard/filesystem/2", Kind: "File", Size: "5 B", Owner: "Ada", Modified: "today"},
	}
}

// A rejected search shows its error in the filter form's inputs slot, above the table.
func TestListContentsShowsSearchErrorInFilterForm(t *testing.T) {
	t.Parallel()
	markup := renderString(t, ListContents(ListView{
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
		"list with bulk and pager": ListContents(ListView{
			Query: "notes", FilterAction: "/fs/1/browse", CreateHref: "/fs/create", BulkDownloadHref: "/fs/bulk-download",
			BulkMoveHref: "/fs/bulk-move", BulkDeleteHref: "/fs/bulk-delete", Rows: sampleRows(),
			Page: 2, Pages: 3, PrevHref: "/fs/1/browse?page=1", NextHref: "/fs/1/browse?page=3",
			CanCreate: true, CanBulk: true,
		}),
		"empty list": ListContents(ListView{FilterAction: "/fs/browse", Page: 1, Pages: 1}),
		"file detail with editor": DetailPage(DetailView{
			Name: "notes.txt", Kind: "File", Size: "5 B", Owner: "Ada", OwnerHref: "/users/1", Role: "owner",
			UserPermissions: "Read and Write", RolePermissions: "Read only", OtherPermissions: "Read only", AllPermissions: "No Permissions Granted",
			Modified: "today", DownloadHref: "/fs/2/download", EditHref: "/fs/2/edit", MoveHref: "/fs/2/move",
			PermissionsHref: "/fs/2/permissions", DeleteHref: "/fs/2/delete", PdfHref: "/fs/2/pdf",
			EditableText: true, Content: "hello", ContentHref: "/fs/2/content",
			Actions: []ActionLink{{Label: "Open", Href: "/x"}},
		}),
		"folder detail": DetailPage(DetailView{
			Name: "docs", Kind: "Directory", IsDirectory: true, DownloadHref: "/fs/1/download",
			UserPermissions: "Read, Write and Execute", RolePermissions: "Read and Execute", OtherPermissions: "Read and Execute", AllPermissions: "No Permissions Granted",
		}),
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
			Role: "staff",
			RoleOptions: []RoleOption{
				{Value: "staff", Label: "Staff", Description: "Staff member", Selected: true},
				{Value: "admin", Label: "Admin"},
			},
			OwnerView: true, RoleOpen: true, ShowInside: true, ShowAll: true,
		}),
		"picker": PickerForm(PickerView{
			ForID: "destination", Title: "Choose a folder", Action: "/fs/move-select",
			UpHref:             "/fs/move-select?for=destination",
			Crumbs:             []Crumb{{Label: "Filesystem", Href: "/fs/move-select"}, {Label: "docs"}},
			CanSelectCurrent:   true,
			CurrentID:          "1",
			CurrentDisplay:     "docs",
			SelectCurrentLabel: "Use docs",
			CanCreate:          true,
			CreateHref:         "/fs/create/in/1?picker=1",
			Rows: []PickRow{{
				ID: 2, IDText: "2", Name: "sub", Href: "/fs/move-select/in/2", Kind: "Directory", Size: "0 B", Owner: "Ada", Modified: "today", IsDirectory: true,
				Display:    "docs/sub",
				Selectable: true,
			}},
			Page: 1, Pages: 2, NextHref: "/fs/move-select/in/1?page=2",
			Empty: "Nothing here yet.",
		}),
		"empty picker":   PickerForm(PickerView{ForID: "destination", Title: "Choose a folder", Action: "/fs/move-select", Empty: "Nothing here"}),
		"picker refresh": PickerRefresh(),
		"pdf preview":    PDFPage(PDFView{Title: "a.typ", Source: "= Hello", Back: "/fs/3", Args: "{}"}),
		"error page":     ErrorPage("Could not complete that", "Something went wrong. Try again."),
		"sidebar": Sidebar(SidebarView{Sections: []SidebarSection{
			{Title: "docs", Items: []MenuEntry{{Href: "/fs/1/upload", Title: "Upload files", Modal: true}, {Href: "/fs/1/permissions", Title: "Permissions", Active: true}}},
			{Title: "Filesystem", Items: []MenuEntry{{Href: "/fs/permissions", Title: "Permissions"}}},
		}}),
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

func TestDetailMissingFileShowsNotice(t *testing.T) {
	t.Parallel()
	markup := renderString(t, DetailPage(DetailView{Name: "app.css", Kind: "File", Size: "-", Missing: true}))
	if !strings.Contains(markup, "This file could not be found in storage.") {
		t.Errorf("missing file detail has no not-found notice: %s", markup)
	}
	if strings.Contains(markup, "lariv-input-code-textarea") || strings.Contains(markup, "cannot be previewed") {
		t.Errorf("missing file detail still shows an editor or preview notice: %s", markup)
	}
}

func TestListContentsRendersSelectionAndModalActions(t *testing.T) {
	t.Parallel()
	markup := renderString(t, ListContents(ListView{
		FilterAction: "/fs/browse", CreateHref: "/fs/create", BulkDownloadHref: "/fs/bulk-download",
		BulkMoveHref: "/fs/bulk-move", BulkDeleteHref: "/fs/bulk-delete", Rows: sampleRows(), Pages: 1, Page: 1,
		CanCreate: true, CanBulk: true,
	}))
	for _, want := range []string{
		`<lariv-form method="QUERY" action="/fs/browse">`,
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
		"list":        ListContents(ListView{FilterAction: "/fs/browse", Pages: 1, Page: 1}),
		"node form":   NodeForm(FormView{Action: "/fs/create", Submit: "Create", Cancel: "/fs", ShowName: true}),
		"delete":      DeleteConfirm(FormView{Action: "/fs/2/delete", Cancel: "/fs/2"}),
		"permissions": PermissionsForm(PermissionsView{Action: "/fs/permissions", Cancel: "/fs"}),
		"picker":      PickerForm(PickerView{ForID: "destination", Title: "Choose a folder", Action: "/fs/move-select", Exclude: "5", Multi: true, Error: "bad query"}),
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
	modalIdx := strings.Index(markup, "<lariv-modal>")
	if modalIdx < 0 {
		t.Fatalf("missing <lariv-modal> in %s", markup)
	}
	for _, tag := range tags {
		want := `src="/web-components/` + tag + `.js?v=v1"`
		idx := strings.Index(markup, want)
		if idx < 0 {
			t.Errorf("modal fragment missing script for %s: %s", tag, markup)
		} else if idx > modalIdx {
			t.Errorf("modal fragment script for %s placed after <lariv-modal>: %s", tag, markup)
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

func TestPickerFormFeatureParityAndRowSemantics(t *testing.T) {
	t.Parallel()
	markup := renderString(t, PickerForm(PickerView{
		ForID:              "file_id",
		Title:              "Choose a file",
		Action:             "/fs/file-select/in/1?for=file_id",
		UpHref:             "/fs/file-select?for=file_id",
		Query:              "notes",
		Error:              "invalid search: bad query",
		Crumbs:             []Crumb{{Label: "Filesystem", Href: "/fs/file-select?for=file_id"}, {Label: "docs"}},
		CanCreate:          true,
		CreateHref:         "/fs/create/in/1?picker=1",
		CanSelectCurrent:   false,
		CurrentID:          "1",
		CurrentDisplay:     "docs",
		SelectCurrentLabel: "",
		Rows: []PickRow{
			{
				ID: 2, IDText: "2", Name: "sub", Href: "/fs/file-select/in/2?for=file_id", Kind: "Directory", Size: "5 B", Owner: "Ada", Modified: "2026-01-01 00:00", IsDirectory: true,
				Display:    "docs/sub",
				Selectable: false,
			},
			{
				ID: 3, IDText: "3", Name: "notes.txt", Kind: "File", Size: "5 B", Owner: "Ada", Modified: "2026-01-01 00:00",
				Display:    "docs/notes.txt",
				Selectable: true,
			},
		},
		Page:     1,
		Pages:    2,
		NextHref: "/fs/file-select/in/1?for=file_id&page=2",
	}))
	for _, want := range []string{
		`<lariv-container-error slot="inputs" message="invalid search: bad query">`,
		`<lariv-fs-picker slot="body"`,
		`up-href="/fs/file-select?for=file_id"`,
		`<lariv-breadcrumbs>`,
		`views="Grid,list" view="list"`,
		`<lariv-codemirror-singleline slot="search"`,
		`<lariv-button-modal slot="actions" href="/fs/create/in/1?picker=1" icon="folder-plus"`,
		`<span>Name</span><span>Type</span><span>Size</span><span>Owner</span><span>Modified</span>`,
		`<lariv-table-row href="/fs/file-select/in/2?for=file_id"><a href="/fs/file-select/in/2?for=file_id" data-lariv-reload>sub</a>`,
		`<lariv-table-row for="file_id" value="3" display="docs/notes.txt"><span>notes.txt</span>`,
		`<lariv-table-pagination slot="pagination">`,
		`<a href="/fs/file-select/in/1?for=file_id&amp;page=2" aria-label="Next page" rel="next">Next</a>`,
	} {
		if !strings.Contains(markup, want) {
			t.Errorf("picker missing %s: %s", want, markup)
		}
	}

	folderMarkup := renderString(t, PickerForm(PickerView{
		ForID:              "destination",
		Title:              "Choose a folder",
		Action:             "/fs/move-select",
		SelectCurrentLabel: "Use Filesystem root",
		CurrentID:          "0",
		CurrentDisplay:     "Filesystem root",
		Rows: []PickRow{{
			ID: 1, IDText: "1", Name: "docs", Href: "/fs/move-select/in/1?for=destination", Kind: "Directory", Size: "5 B", Owner: "Ada", Modified: "2026-01-01 00:00", IsDirectory: true,
			Display:    "docs",
			Selectable: true,
		}},
		Page: 1, Pages: 1,
	}))
	if !strings.Contains(folderMarkup, `select-label="Use Filesystem root"`) {
		t.Errorf("folder picker missing current folder select label: %s", folderMarkup)
	}
	if !strings.Contains(folderMarkup, `<lariv-table-row for="destination" value="1" display="docs"><a href="/fs/move-select/in/1?for=destination" data-lariv-reload>docs</a>`) {
		t.Errorf("folder picker row should be both selectable and navigable: %s", folderMarkup)
	}
}

func TestDetailPageShowsOwnerLinkAndReadablePermissions(t *testing.T) {
	t.Parallel()
	dirMarkup := renderString(t, DetailPage(DetailView{
		Name:             "docs",
		Kind:             "Directory",
		IsDirectory:      true,
		Created:          "2026-01-01 00:00",
		Size:             "12 B",
		Owner:            "Ada",
		OwnerHref:        "/users/1",
		Role:             "staff",
		UserPermissions:  "Read, Write and Execute",
		RolePermissions:  "Read and Write",
		OtherPermissions: "Read only",
		AllPermissions:   "No Permissions Granted",
	}))
	for _, want := range []string{
		`<lariv-field-link label="Owner" href="/users/1">Ada</lariv-field-link>`,
		`<lariv-field-text label="Role">staff</lariv-field-text>`,
		`<lariv-field-text label="Permissions for Users">Read, Write and Execute</lariv-field-text>`,
		`<lariv-field-text label="Permissions for Role">Read and Write</lariv-field-text>`,
		`<lariv-field-text label="Permissions for Others">Read only</lariv-field-text>`,
		`<lariv-field-text label="Permissions for All">No Permissions Granted</lariv-field-text>`,
	} {
		if !strings.Contains(dirMarkup, want) {
			t.Errorf("directory detail missing %s: %s", want, dirMarkup)
		}
	}

	noOwner := renderString(t, DetailPage(DetailView{
		Name:             "notes.txt",
		Kind:             "File",
		Size:             "5 B",
		Modified:         "2026-01-01 00:00",
		UserPermissions:  "No Permissions Granted",
		RolePermissions:  "No Permissions Granted",
		OtherPermissions: "No Permissions Granted",
		AllPermissions:   "No Permissions Granted",
	}))
	if !strings.Contains(noOwner, `<lariv-field-text label="Owner">None</lariv-field-text>`) {
		t.Errorf("file detail without owner should render None: %s", noOwner)
	}
}

func TestPermissionsFormRendersRoleDropdown(t *testing.T) {
	t.Parallel()
	withRole := renderString(t, PermissionsForm(PermissionsView{
		Title:  "Permissions",
		Action: "/fs/permissions",
		Cancel: "/fs",
		Role:   "admin",
		RoleOptions: []RoleOption{
			{Value: "superuser", Label: "Superuser", Description: "Full access"},
			{Value: "admin", Label: "Admin", Description: "Administrator", Selected: true},
		},
	}))
	for _, want := range []string{
		`<lariv-input-select name="role" label="Role" value="admin">`,
		`<option value="">None</option>`,
		`<option value="superuser" description="Full access">Superuser</option>`,
		`<option value="admin" description="Administrator" selected>Admin</option>`,
	} {
		if !strings.Contains(withRole, want) {
			t.Errorf("permissions form missing %s: %s", want, withRole)
		}
	}
	if strings.Contains(withRole, `<lariv-input-text name="role"`) {
		t.Errorf("permissions form still renders plain text role input: %s", withRole)
	}

	withoutRole := renderString(t, PermissionsForm(PermissionsView{
		Title:  "Permissions",
		Action: "/fs/permissions",
		Cancel: "/fs",
		RoleOptions: []RoleOption{
			{Value: "admin", Label: "Admin"},
		},
	}))
	if !strings.Contains(withoutRole, `<option value="" selected>None</option>`) {
		t.Errorf("permissions form without role should select None: %s", withoutRole)
	}
}

func TestPermissionsFormRendersPermissionSubheadings(t *testing.T) {
	t.Parallel()
	withoutRecursive := renderString(t, PermissionsForm(PermissionsView{
		Title:  "Permissions",
		Action: "/fs/1/permissions",
		Cancel: "/fs/1",
	}))
	for _, want := range []string{
		`<lariv-label-newline title="Owner permissions">`,
		`<lariv-label-newline title="Role permissions">`,
		`<lariv-label-newline title="Others permissions">`,
		`<lariv-label-newline title="Anyone permissions">`,
	} {
		if !strings.Contains(withoutRecursive, want) {
			t.Errorf("permissions form missing subheading %s: %s", want, withoutRecursive)
		}
	}
	for _, unwanted := range []string{
		`name="apply_inside"`,
		`name="apply_all"`,
	} {
		if strings.Contains(withoutRecursive, unwanted) {
			t.Errorf("permissions form unexpectedly rendered %s: %s", unwanted, withoutRecursive)
		}
	}

	withInside := renderString(t, PermissionsForm(PermissionsView{
		Title:      "Permissions",
		Action:     "/fs/1/permissions",
		Cancel:     "/fs/1",
		ShowInside: true,
	}))
	if !strings.Contains(withInside, `<lariv-button-submit fit variant="outline" name="apply_inside" value="1" label="Apply recursively"></lariv-button-submit>`) {
		t.Errorf("folder permissions form missing Apply recursively button: %s", withInside)
	}
	if strings.Contains(withInside, `name="apply_all"`) || strings.Contains(withInside, `<lariv-input-checkbox name="apply_inside"`) {
		t.Errorf("folder permissions form rendered unexpected recursive control: %s", withInside)
	}

	withAll := renderString(t, PermissionsForm(PermissionsView{
		Title:   "Root access",
		Action:  "/fs/permissions",
		Cancel:  "/fs",
		ShowAll: true,
	}))
	if !strings.Contains(withAll, `<lariv-button-submit fit variant="outline" name="apply_all" value="1" label="Apply to all items"></lariv-button-submit>`) {
		t.Errorf("root permissions form missing Apply to all items button: %s", withAll)
	}
	if strings.Contains(withAll, `name="apply_inside"`) || strings.Contains(withAll, `<lariv-input-checkbox name="apply_all"`) {
		t.Errorf("root permissions form rendered unexpected recursive control: %s", withAll)
	}
}

func TestVNodeTablesRenderColumnPicker(t *testing.T) {
	t.Parallel()
	listMarkup := renderString(t, ListContents(ListView{
		FilterAction: "/fs/browse", Page: 1, Pages: 1,
	}))
	pickerMarkup := renderString(t, PickerForm(PickerView{
		ForID: "destination", Title: "Choose a folder", Action: "/fs/move-select", Page: 1, Pages: 1,
	}))
	wants := []string{
		`<lariv-table-enabled-columns slot="actions">`,
		`<label><input type="checkbox" data-column="name" checked> Name</label>`,
		`<label><input type="checkbox" data-column="kind" checked> Type</label>`,
		`<label><input type="checkbox" data-column="size" checked> Size</label>`,
		`<label><input type="checkbox" data-column="owner" checked> Owner</label>`,
		`<label><input type="checkbox" data-column="modified" checked> Modified</label>`,
		`<button type="button" data-reset>Reset</button>`,
	}
	for name, markup := range map[string]string{
		"list":   listMarkup,
		"picker": pickerMarkup,
	} {
		for _, want := range wants {
			if !strings.Contains(markup, want) {
				t.Errorf("%s table missing %s: %s", name, want, markup)
			}
		}
	}
	if !strings.Contains(listMarkup, `storage-key="filesystem-list"`) {
		t.Errorf("list table missing storage-key: %s", listMarkup)
	}
	if !strings.Contains(pickerMarkup, `storage-key="filesystem-picker"`) {
		t.Errorf("picker table missing storage-key: %s", pickerMarkup)
	}
}

func TestListContentsContextMenu(t *testing.T) {
	t.Parallel()
	markup := renderString(t, ListContents(ListView{
		FilterAction: "/fs/browse",
		Rows: []Row{
			{ID: 1, IDText: "1", Name: "owned.txt", Href: "/fs/1", EditHref: "/fs/1/edit", DeleteHref: "/fs/1/delete"},
			{ID: 2, IDText: "2", Name: "readonly.txt", Href: "/fs/2"},
		},
		Page: 1, Pages: 1,
	}))
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/fs/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/fs/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(markup, want) {
			t.Errorf("list missing %s: %s", want, markup)
		}
	}
	if got := strings.Count(markup, `slot="context-menu"`); got != 1 {
		t.Errorf("expected 1 context-menu (only for editable row), got %d", got)
	}
	pickerMarkup := renderString(t, PickerForm(PickerView{
		ForID: "file_id", Title: "Choose a file", Action: "/fs/file-select",
		Rows: []PickRow{{ID: 1, IDText: "1", Name: "owned.txt", Display: "owned.txt", Selectable: true}},
		Page: 1, Pages: 1,
	}))
	if strings.Contains(pickerMarkup, `slot="context-menu"`) {
		t.Errorf("picker must not render context-menu: %s", pickerMarkup)
	}
}
