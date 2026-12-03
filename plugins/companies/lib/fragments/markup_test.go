package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestListAndPickerStorageKeysAndNoSVG(t *testing.T) {
	var listBuf bytes.Buffer
	err := ListPage(ListView{
		Action:     "/dashboard/companies",
		CreateHref: "/dashboard/companies/create",
		SortHeaders: map[string]SortHeader{
			"name": {Label: "Name", Href: "/dashboard/companies?sort=name", Dir: "asc"},
		},
		Rows: []CompanyRow{
			{IDText: "1", Name: "Acme", City: "Bengaluru", Website: "https://acme.example", Href: "/dashboard/companies/1", EditHref: "/dashboard/companies/1/edit", DeleteHref: "/dashboard/companies/1/delete"},
		},
		Page:  1,
		Pages: 1,
	}).Render(context.Background(), &listBuf)
	if err != nil {
		t.Fatalf("ListPage render: %v", err)
	}
	listHTML := listBuf.String()
	if !strings.Contains(listHTML, `storage-key="companies-list"`) {
		t.Errorf("missing companies-list storage-key")
	}
	if !strings.Contains(listHTML, `data-column="name"`) {
		t.Errorf("missing string key data-column=\"name\"")
	}
	if !strings.Contains(listHTML, `data-sort="asc"`) {
		t.Errorf("missing sort indicator data-sort=\"asc\"")
	}
	if !strings.Contains(listHTML, `<lariv-table-row href="/dashboard/companies/1">`) {
		t.Errorf("expected row link to detail page")
	}
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/companies/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/companies/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(listHTML, want) {
			t.Errorf("missing %q in ListPage", want)
		}
	}
	if strings.Contains(listHTML, "<svg") {
		t.Errorf("unexpected inline <svg> in ListPage")
	}

	var pickerBuf bytes.Buffer
	err = PickerPage(PickerView{
		Action: "/dashboard/companies/pick",
		ForID:  "company_id",
		Rows: []CompanyRow{
			{IDText: "1", Name: "Acme", EditHref: "/dashboard/companies/1/edit", DeleteHref: "/dashboard/companies/1/delete"},
		},
		Page:  1,
		Pages: 1,
	}).Render(context.Background(), &pickerBuf)
	if err != nil {
		t.Fatalf("PickerPage render: %v", err)
	}
	pickerHTML := pickerBuf.String()
	if !strings.Contains(pickerHTML, `storage-key="companies-picker"`) {
		t.Errorf("missing companies-picker storage-key")
	}
	if strings.Contains(pickerHTML, `slot="context-menu"`) {
		t.Errorf("unexpected context-menu in PickerPage")
	}
	if strings.Contains(pickerHTML, "<svg") {
		t.Errorf("unexpected inline <svg> in PickerPage")
	}
}

func TestListPageRendersOnlyEnabledColumns(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("name,city", []webcomponents.ColumnSpec{
		{Key: "name", Label: "Name"},
		{Key: "city", Label: "City"},
		{Key: "email", Label: "Email"},
	})
	var buf bytes.Buffer
	err := ListPage(ListView{
		Action: "/dashboard/companies",
		SortHeaders: map[string]SortHeader{
			"name": {Label: "Name", Href: "/dashboard/companies?sort=name"},
		},
		Columns: cols,
		Enabled: enabled,
		Rows: []CompanyRow{
			{IDText: "1", Name: "Acme", City: "Bengaluru", Email: "hi@acme.example", Href: "/dashboard/companies/1"},
		},
		Page:  1,
		Pages: 1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("ListPage render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-column="name" checked`,
		`data-column="city" checked`,
		`<input type="checkbox" data-column="email">`,
		`<span>Bengaluru</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in html:\n%s", want, html)
		}
	}
	for _, unwanted := range []string{
		`<span>Email</span>`,
		`hi@acme.example`,
	} {
		if strings.Contains(html, unwanted) {
			t.Errorf("did not expect disabled column %q in html:\n%s", unwanted, html)
		}
	}
}

func TestDetailPageMarkup(t *testing.T) {
	var buf bytes.Buffer
	err := DetailPage(DetailView{
		IDText:   "1",
		Name:     "Acme",
		City:     "Bengaluru",
		State:    "29 — KARNATAKA",
		EditHref: "/dashboard/companies/1/edit",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("DetailPage render: %v", err)
	}
	html := buf.String()
	if !strings.Contains(html, "29 — KARNATAKA") {
		t.Errorf("expected formatted state in DetailPage")
	}
	if strings.Contains(html, "Members") || strings.Contains(html, "/members") {
		t.Errorf("detail page must not render membership UI")
	}
	if strings.Contains(html, "Back to") {
		t.Errorf("detail header must not contain Back to button")
	}
	if strings.Contains(html, "<svg") {
		t.Errorf("unexpected inline <svg> in DetailPage")
	}
}
