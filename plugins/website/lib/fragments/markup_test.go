package fragments_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/lariv-in/lariv/plugins/website/lib/fragments"
)

func setupFragmentRegistry(t *testing.T) *core.App {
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
	grapejs.SeedBus(app)
	if err := grapejs.SeedDefaults(app); err != nil {
		t.Fatalf("grapejs SeedDefaults: %v", err)
	}
	if err := grapejs.RegisterRoutes(app); err != nil {
		t.Fatalf("grapejs RegisterRoutes: %v", err)
	}
	if src, err := grapejs.ComponentSource(app); err != nil {
		t.Fatalf("grapejs ComponentSource: %v", err)
	} else if err := webcomponents.Register(app, webcomponents.Component{Tag: grapejs.Tag, Source: src}); err != nil {
		t.Fatalf("register lariv-grapejs: %v", err)
	}
	return app
}

func TestShellAndBodyMarkupCompliance(t *testing.T) {
	app := setupFragmentRegistry(t)
	ctx := context.Background()

	listView := fragments.RouteListView{
		FilterAction: "/dashboard/website",
		CreateHref:   "/dashboard/website/create",
		Rows: []fragments.RouteRow{
			{IDText: "1", Path: "/", DetailHref: "/dashboard/website/1", PageName: "home.html", ActiveLabel: "Active", ThemeLabel: "Default", EditHref: "/dashboard/website/1/edit", DeleteHref: "/dashboard/website/1/delete"},
		},
		Page:  1,
		Pages: 1,
	}

	page := fragments.Page{
		Title:  "Website Routes",
		Crumbs: []fragments.Crumb{{Label: "Website"}},
		Sidebar: fragments.Sidebar(fragments.SidebarView{
			Sections: []fragments.SidebarSection{
				{Title: "Website Admin", Items: []fragments.SidebarItem{{Title: "Routes", Href: "/dashboard/website", Active: true}}},
			},
		}),
		Main: fragments.RoutesListPage(listView),
	}

	var shellBuf bytes.Buffer
	if err := fragments.Shell(app, ctx, page).Render(ctx, &shellBuf); err != nil {
		t.Fatalf("render Shell: %v", err)
	}
	shellHTML := shellBuf.String()
	if !strings.Contains(shellHTML, `storage-key="website-routes-list"`) {
		t.Fatalf("expected storage-key=\"website-routes-list\" in Shell output")
	}
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/website/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/website/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(shellHTML, want) {
			t.Fatalf("expected %q in Shell output", want)
		}
	}
	if strings.Contains(strings.ToLower(shellHTML), "<svg") {
		t.Fatalf("unexpected inline <svg> in Shell output")
	}

	// Body fragment (partial, not modal)
	var bodyBuf bytes.Buffer
	if err := fragments.Body(page).Render(ctx, &bodyBuf); err != nil {
		t.Fatalf("render Body: %v", err)
	}
	bodyHTML := bodyBuf.String()
	if strings.Contains(bodyHTML, "<!DOCTYPE html>") || strings.Contains(bodyHTML, "<!--lariv-web-components-slot-->") {
		t.Fatalf("partial Body should not emit full HTML shell or head Slot marker")
	}

	// Route form modal wrapping only when Modal=true
	formPage := fragments.Page{
		Title: "Create Route",
		Modal: true,
		Main: fragments.RouteForm(fragments.RouteFormView{
			Title:      "Create Route",
			Action:     "/dashboard/website/create",
			CancelHref: "/dashboard/website",
			RefsHref:   "/dashboard/filesystem/file-select?for=references&multi=1",
			RefsJSON:   "[]",
		}),
	}
	var modalBuf bytes.Buffer
	if err := fragments.Body(formPage).Render(ctx, &modalBuf); err != nil {
		t.Fatalf("render Modal Body: %v", err)
	}
	if !strings.Contains(modalBuf.String(), "<lariv-modal>") {
		t.Fatalf("expected <lariv-modal> when Modal=true")
	}

	// BuilderDocument escapes </ in inline JSON config script
	var builderBuf bytes.Buffer
	builderView := fragments.BuilderView{
		Title:      "Builder",
		BackHref:   "/dashboard/website/1",
		PagePath:   "/",
		ConfigJSON: `{"blocks":[{"content":"</script><p>hi</p>"}]}`,
	}
	if err := fragments.BuilderDocument(builderView).Render(ctx, &builderBuf); err != nil {
		t.Fatalf("render BuilderDocument: %v", err)
	}
	builderHTML := builderBuf.String()
	if !strings.Contains(builderHTML, `lariv-grapejs`) || strings.Contains(builderHTML, `"content":"</script>`) {
		t.Fatalf("expected escaped config script in BuilderDocument: %s", builderHTML)
	}

	// PreferencesPage renders Save and Refresh Website buttons and refreshed subtitle
	var prefsBuf bytes.Buffer
	prefsView := fragments.PreferencesView{
		Action:    "/dashboard/website/preferences",
		Refreshed: true,
	}
	if err := fragments.PreferencesPage(prefsView).Render(ctx, &prefsBuf); err != nil {
		t.Fatalf("render PreferencesPage: %v", err)
	}
	prefsHTML := prefsBuf.String()
	if !strings.Contains(prefsHTML, `name="action" value="refresh_website" label="Refresh Website"`) {
		t.Fatalf("expected Refresh Website button in PreferencesPage: %s", prefsHTML)
	}
	if !strings.Contains(prefsHTML, "Website cache refreshed.") {
		t.Fatalf("expected refreshed subtitle in PreferencesPage: %s", prefsHTML)
	}

	// Directory RouteDetailPage renders directory-specific fields
	var dirDetailBuf bytes.Buffer
	dirDetailView := fragments.RouteDetailView{
		IDText:          "2",
		Path:            "/docs",
		IsDirectory:     true,
		RouteTypeLabel:  "Directory",
		PageName:        "/sites/docs",
		PageHref:        "/dashboard/filesystem/10",
		IndexName:       "index.html (default)",
		SPAModeLabel:    "Enabled",
		PrettyURLsLabel: "Enabled",
		ActiveLabel:     "Active",
		ThemeLabel:      "None",
		EditHref:        "/dashboard/website/2/edit",
	}
	if err := fragments.RouteDetailPage(dirDetailView).Render(ctx, &dirDetailBuf); err != nil {
		t.Fatalf("render directory RouteDetailPage: %v", err)
	}
	dirDetailHTML := dirDetailBuf.String()
	for _, want := range []string{`label="Type"`, `Directory`, `label="Directory"`, `label="Index File"`, `label="SPA Mode"`, `label="Pretty URLs"`} {
		if !strings.Contains(dirDetailHTML, want) {
			t.Fatalf("expected %q in directory RouteDetailPage: %s", want, dirDetailHTML)
		}
	}

	// RouteForm renders identical page-source tabs for both Create and Edit
	createView := fragments.RouteFormView{
		Title:      "Create Route",
		Action:     "/dashboard/website/create",
		PageSource: "existing",
		PrettyURLs: true,
	}
	editView := fragments.RouteFormView{
		Title:      "Edit Route",
		Action:     "/dashboard/website/2/edit",
		DeleteHref: "/dashboard/website/2/delete",
		PageSource: "directory",
		PrettyURLs: true,
	}
	for name, rv := range map[string]fragments.RouteFormView{"create": createView, "edit": editView} {
		var buf bytes.Buffer
		if err := fragments.RouteForm(rv).Render(ctx, &buf); err != nil {
			t.Fatalf("render RouteForm (%s): %v", name, err)
		}
		out := buf.String()
		for _, want := range []string{
			`<lariv-website-page-source name="page_source" value="` + rv.PageSource + `"`,
			`slot="existing"`,
			`slot="create"`,
			`slot="directory"`,
			`name="page_id"`,
			`name="new_page_name"`,
			`name="directory_id"`,
			`name="index_vnode_id"`,
			`name="spa_mode"`,
			`name="pretty_urls"`,
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("expected %q in %s RouteForm: %s", want, name, out)
			}
		}
		if strings.Contains(out, `name="route_type"`) {
			t.Fatalf("unexpected hidden route_type input in %s RouteForm", name)
		}
	}
}
