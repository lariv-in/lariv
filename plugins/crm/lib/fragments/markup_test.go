package fragments_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/crm/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func newMarkupTestApp(t *testing.T) *core.App {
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
	webcomponents.SeedTopbarButtons(app)
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("codemirror.RegisterComponents: %v", err)
	}
	if err := codemirror.SeedDefaultLanguages(app); err != nil {
		t.Fatalf("codemirror.SeedDefaultLanguages: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	})); err != nil {
		t.Fatalf("users topbar: %v", err)
	}
	if _, err := httplib.Mount(app, "crm", "leads_list", http.MethodGet, "/dashboard/crm/leads", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("mount leads_list: %v", err)
	}
	return app
}

func renderDoc(t *testing.T, app *core.App, comp templ.Component) string {
	t.Helper()
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("webcomponents.FromApp: %v", err)
	}
	var buf bytes.Buffer
	if err := webcomponents.Document(app, reg, comp).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Document.Render: %v", err)
	}
	html := buf.String()
	if strings.Contains(html, "<svg") {
		t.Fatalf("rendered HTML must not contain inline <svg>: %s", html)
	}
	return html
}

func TestLeadsHubMarkup(t *testing.T) {
	app := newMarkupTestApp(t)
	cols, enabled, _ := webcomponents.ParseColumns("", []webcomponents.ColumnSpec{
		{Key: "name", Label: "Name"},
		{Key: "company", Label: "Company"},
		{Key: "email", Label: "Email"},
		{Key: "source", Label: "Source"},
		{Key: "status", Label: "Status"},
	})
	main := fragments.LeadsHubPage(fragments.LeadTableView{
		Title:      "Active",
		Action:     "/dashboard/crm/leads/active",
		Columns:    cols,
		Enabled:    enabled,
		CreateHref: "/dashboard/crm/leads/create",
		Rows: []fragments.LeadRow{
			{ID: 1, Name: "Acme Corp", Company: "Acme Corp", Email: "hi@acme.com", Source: "Referral", Status: "Active", Href: "/dashboard/crm/leads/1"},
		},
		Page:  1,
		Pages: 1,
	})
	page := fragments.Page{
		Title: "Active",
		Crumbs: []fragments.Crumb{
			{Label: "Leads"},
			{Label: "Active"},
		},
		Sidebar: fragments.Sidebar(fragments.SidebarView{
			Sections: []fragments.SidebarSection{
				{
					Title: "CRM",
					Items: []fragments.SidebarItem{
						{
							Title: "Leads",
							Open:  true,
							Children: []fragments.SidebarItem{
								{Title: "Active", Href: "/dashboard/crm/leads/active", Active: true},
								{Title: "Converted", Href: "/dashboard/crm/leads/converted"},
								{Title: "Failed", Href: "/dashboard/crm/leads/failed"},
							},
						},
						{Title: "Tags", Href: "/dashboard/crm/lead-tags"},
					},
				},
			},
		}),
		Main: main,
	}
	html := renderDoc(t, app, fragments.Shell(app, context.Background(), page))

	for _, want := range []string{
		`title="Active" views="Grid,list"`,
		`storage-key="crm-leads-list"`,
		`<lariv-table-enabled-columns slot="actions">`,
		`<lariv-codemirror-singleline`,
		`<lariv-sidebar-menu title="CRM">`,
		`<lariv-sidebar-menu-dropdown title="Leads" open>`,
		`<lariv-sidebar-menu-item href="/dashboard/crm/leads/converted">Converted</lariv-sidebar-menu-item>`,
		`<lariv-table-row href="/dashboard/crm/leads/1">`,
		`data-lariv-routes`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in rendered HTML", want)
		}
	}
}

func TestTagPickerAndLeadDetailMarkup(t *testing.T) {
	app := newMarkupTestApp(t)
	cols, enabled, _ := webcomponents.ParseColumns("", []webcomponents.ColumnSpec{
		{Key: "name", Label: "Name"},
		{Key: "color", Label: "Color"},
	})
	pickerHTML := renderDoc(t, app, fragments.LeadTagPickerPage(fragments.LeadTagPickerView{
		Action:  "/dashboard/crm/lead-tags/pick",
		ForID:   "tags",
		Multi:   true,
		Columns: cols,
		Enabled: enabled,
		Rows: []fragments.LeadTagRow{
			{ID: 3, IDText: "3", Name: "VIP", Color: "#6366f1"},
		},
		Page:  1,
		Pages: 1,
	}))
	for _, want := range []string{
		`storage-key="crm-lead-tags-picker"`,
		`<lariv-table-enabled-columns slot="actions">`,
		`<lariv-codemirror-singleline`,
		`for="tags"`,
		`multi`,
	} {
		if !strings.Contains(pickerHTML, want) {
			t.Errorf("picker HTML missing %q", want)
		}
	}

	detailHTML := renderDoc(t, app, fragments.LeadDetailPage(fragments.LeadDetailView{
		LeadID:               1,
		Status:               "active",
		DisplayName:          "Acme Corp",
		TransactingPartyHref: "/dashboard/companies/1",
		Email:                "hi@acme.com",
		Source:               "Referral",
		Salesperson:          "Ada",
		OrderExpectedDate:    "2026-12-31",
		Notes:                "Follow up next week",
		Updates:              []fragments.LeadUpdateItemView{{ID: 1, Datetime: "2026-12-03 11:00 UTC", Author: "Ada", Description: "Called client", DetailHref: "/dashboard/crm/lead-updates/1"}},
		Timelines:            []fragments.LeadTimelineItemView{{CreatedAt: "2026-12-03 10:00 UTC", Content: "Lead created"}},
		QuickUpdateAction:    "/dashboard/crm/leads/1/updates",
		ConvertHref:          "/dashboard/crm/leads/1/convert",
		FailHref:             "/dashboard/crm/leads/1/fail",
		EditHref:             "/dashboard/crm/leads/1/edit",
		DeleteHref:           "/dashboard/crm/leads/1/delete",
	}))
	for _, want := range []string{
		`<lariv-detail-header title="Acme Corp">`,
		`<lariv-field-text label="Status">active</lariv-field-text>`,
		`<lariv-field-link label="Transacting party" href="/dashboard/companies/1">`,
		`<lariv-field-text label="Email">hi@acme.com</lariv-field-text>`,
		`<lariv-field-text label="Source">Referral</lariv-field-text>`,
		`<lariv-field-text label="Salesperson">Ada</lariv-field-text>`,
		`<lariv-field-text label="Order expected date">2026-12-31</lariv-field-text>`,
		`<lariv-field-text-area label="Notes">Follow up next week</lariv-field-text-area>`,
		`<lariv-timeline><lariv-field-text label="2026-12-03 10:00 UTC">Lead created</lariv-field-text></lariv-timeline>`,
		`<lariv-timeline><lariv-container-column><lariv-field-link label="2026-12-03 11:00 UTC" href="/dashboard/crm/lead-updates/1">`,
	} {
		if !strings.Contains(detailHTML, want) {
			t.Errorf("detail HTML missing %q", want)
		}
	}
}

func TestContextMenuMarkup(t *testing.T) {
	app := newMarkupTestApp(t)
	leadsHTML := renderDoc(t, app, fragments.LeadsHubPage(fragments.LeadTableView{
		Title:  "Leads",
		Action: "/dashboard/crm/leads",
		Rows: []fragments.LeadRow{
			{ID: 1, Name: "Active Co", Status: "active", Href: "/dashboard/crm/leads/1", EditHref: "/dashboard/crm/leads/1/edit", DeleteHref: "/dashboard/crm/leads/1/delete"},
			{ID: 2, Name: "Won Co", Status: "converted", Href: "/dashboard/crm/converted-leads/9", EditHref: "/dashboard/crm/leads/2/edit"},
		},
		Page:  1,
		Pages: 1,
	}))
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/crm/leads/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/crm/leads/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/crm/leads/2/edit" label="Edit" variant="plain"></lariv-button-modal>`,
	} {
		if !strings.Contains(leadsHTML, want) {
			t.Errorf("leads HTML missing %q", want)
		}
	}
	if strings.Contains(leadsHTML, `/dashboard/crm/leads/2/delete`) {
		t.Errorf("non-active lead must not render delete action")
	}

	tagListHTML := renderDoc(t, app, fragments.LeadTagListPage(fragments.LeadTagListView{
		Title:  "Tags",
		Action: "/dashboard/crm/lead-tags",
		Rows: []fragments.LeadTagRow{
			{ID: 3, IDText: "3", Name: "VIP", Color: "#6366f1", Href: "/dashboard/crm/lead-tags/3", EditHref: "/dashboard/crm/lead-tags/3/edit", DeleteHref: "/dashboard/crm/lead-tags/3/delete"},
		},
		Page:  1,
		Pages: 1,
	}))
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/crm/lead-tags/3/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/crm/lead-tags/3/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(tagListHTML, want) {
			t.Errorf("tag list HTML missing %q", want)
		}
	}

	tagPickerHTML := renderDoc(t, app, fragments.LeadTagPickerPage(fragments.LeadTagPickerView{
		Action: "/dashboard/crm/lead-tags/pick",
		ForID:  "tags",
		Rows: []fragments.LeadTagRow{
			{ID: 3, IDText: "3", Name: "VIP", Color: "#6366f1", EditHref: "/dashboard/crm/lead-tags/3/edit", DeleteHref: "/dashboard/crm/lead-tags/3/delete"},
		},
		Page:  1,
		Pages: 1,
	}))
	if strings.Contains(tagPickerHTML, `slot="context-menu"`) {
		t.Errorf("tag picker must not render context-menu")
	}
}
