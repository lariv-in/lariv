package fragments

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// TestSidebarStacksEachItemsMenu checks the order: the open item's menu first, then each ancestor's
// menu with its own entries, parent first, and the root last.
func TestSidebarStacksEachItemsMenu(t *testing.T) {
	t.Parallel()
	markup := renderString(t, Sidebar(SidebarView{Sections: []SidebarSection{
		{Title: "deep", Items: []MenuEntry{
			{Href: "/fs/3/upload", Title: "Upload files", Modal: true},
			{Href: "/fs/3/permissions", Title: "Permissions", Active: true},
		}},
		{Title: "sub", Items: []MenuEntry{{Href: "/fs/2/upload", Title: "Upload files", Modal: true}}},
		{Title: "Filesystem", Items: []MenuEntry{{Href: "/fs/permissions", Title: "Permissions"}}},
	}}))
	order := []string{
		`<lariv-sidebar-menu title="deep">`,
		`<lariv-sidebar-menu-modal-item href="/fs/3/upload">Upload files</lariv-sidebar-menu-modal-item>`,
		`<lariv-sidebar-menu-item href="/fs/3/permissions" active>Permissions</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu title="sub">`,
		`<lariv-sidebar-menu-modal-item href="/fs/2/upload">Upload files</lariv-sidebar-menu-modal-item>`,
		`<lariv-sidebar-menu title="Filesystem">`,
		`<lariv-sidebar-menu-item href="/fs/permissions">Permissions</lariv-sidebar-menu-item>`,
	}
	assertInOrder(t, markup, order)
}

// TestSidebarKeepsAddonExtrasInTheirMenu checks that an addon entry renders inside the menu of the
// item it belongs to.
func TestSidebarKeepsAddonExtrasInTheirMenu(t *testing.T) {
	t.Parallel()
	markup := renderString(t, Sidebar(SidebarView{Sections: []SidebarSection{
		{Title: "deep", Extras: []templ.Component{templ.Raw("<div>addon</div>")}},
		{Title: "sub"},
	}}))
	assertInOrder(t, markup, []string{`<lariv-sidebar-menu title="deep">`, "<div>addon</div>", `<lariv-sidebar-menu title="sub">`})
}

// TestSidebarHasNoFieldRows checks that the sidebar lists entries only, with no field rows.
func TestSidebarHasNoFieldRows(t *testing.T) {
	t.Parallel()
	markup := renderString(t, Sidebar(SidebarView{Sections: []SidebarSection{
		{Title: "docs", Items: []MenuEntry{{Href: "/fs/1/permissions", Title: "Permissions"}}},
	}}))
	if strings.Contains(markup, "lariv-field-text") {
		t.Errorf("sidebar rendered field rows: %s", markup)
	}
}

// assertInOrder fails unless every want string appears in markup, each after the one before it.
func assertInOrder(t *testing.T, markup string, want []string) {
	t.Helper()
	rest := markup
	for _, w := range want {
		at := strings.Index(rest, w)
		if at < 0 {
			t.Fatalf("missing %s in sidebar: %s", w, markup)
		}
		rest = rest[at+len(w):]
	}
}
