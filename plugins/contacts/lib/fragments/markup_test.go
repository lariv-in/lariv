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
		Action:     "/dashboard/contacts",
		CreateHref: "/dashboard/contacts/create",
		Rows: []ContactRow{
			{IDText: "1", Name: "Ada", Company: "Acme", Email: "ada@example.com", Href: "/dashboard/contacts/1", EditHref: "/dashboard/contacts/1/edit", DeleteHref: "/dashboard/contacts/1/delete"},
		},
		Page:  1,
		Pages: 1,
	}).Render(context.Background(), &listBuf)
	if err != nil {
		t.Fatalf("ListPage render: %v", err)
	}
	listHTML := listBuf.String()
	if !strings.Contains(listHTML, `storage-key="contacts-list"`) {
		t.Errorf("missing contacts-list storage-key")
	}
	if !strings.Contains(listHTML, `<lariv-table-row href="/dashboard/contacts/1">`) {
		t.Errorf("expected row link to detail page")
	}
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/contacts/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/contacts/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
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
		Action: "/dashboard/contacts/pick",
		ForID:  "contact_id",
		Rows: []ContactRow{
			{IDText: "1", Name: "Ada", EditHref: "/dashboard/contacts/1/edit", DeleteHref: "/dashboard/contacts/1/delete"},
		},
		Page:  1,
		Pages: 1,
	}).Render(context.Background(), &pickerBuf)
	if err != nil {
		t.Fatalf("PickerPage render: %v", err)
	}
	pickerHTML := pickerBuf.String()
	if !strings.Contains(pickerHTML, `storage-key="contacts-picker"`) {
		t.Errorf("missing contacts-picker storage-key")
	}
	if strings.Contains(pickerHTML, `slot="context-menu"`) {
		t.Errorf("unexpected context-menu in PickerPage")
	}
	if strings.Contains(pickerHTML, "<svg") {
		t.Errorf("unexpected inline <svg> in PickerPage")
	}
}

func TestListPageRendersOnlyEnabledColumns(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("name,email", []webcomponents.ColumnSpec{
		{Key: "name", Label: "Name"},
		{Key: "company", Label: "Company"},
		{Key: "email", Label: "Email"},
	})
	var buf bytes.Buffer
	err := ListPage(ListView{
		Action:      "/dashboard/contacts",
		NameHref:    "/dashboard/contacts?sort=Name",
		CompanyHref: "/dashboard/contacts?sort=Company",
		EmailHref:   "/dashboard/contacts?sort=Email",
		Columns:     cols,
		Enabled:     enabled,
		Rows: []ContactRow{
			{IDText: "1", Name: "Ada", Company: "Acme", Email: "ada@example.com", Href: "/dashboard/contacts/1", EditHref: "/dashboard/contacts/1/edit", DeleteHref: "/dashboard/contacts/1/delete"},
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
		`data-column="email" checked`,
		`<input type="checkbox" data-column="company">`,
		`<span>ada@example.com</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in html:\n%s", want, html)
		}
	}
	for _, unwanted := range []string{
		`<span>Acme</span>`,
	} {
		if strings.Contains(html, unwanted) {
			t.Errorf("did not expect disabled column %q in html:\n%s", unwanted, html)
		}
	}
}

func TestDetailPageReachActionsAndCompanyLink(t *testing.T) {
	var buf bytes.Buffer
	err := DetailPage(DetailView{
		IDText:       "1",
		Name:         "Ada Lovelace",
		Company:      "Acme Corp",
		CompanyHref:  "/dashboard/companies/1",
		Email:        "ada@example.com",
		Phone:        "9876543210",
		PrimaryLabel: "Yes",
		TelHref:      "tel:+919876543210",
		WhatsAppHref: "https://wa.me/919876543210",
		MailtoHref:   "mailto:ada@example.com",
		EditHref:     "/dashboard/contacts/1/edit",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("DetailPage render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`href="tel:+919876543210"`,
		`href="https://wa.me/919876543210"`,
		`href="mailto:ada@example.com"`,
		`<lariv-field-link label="Company" href="/dashboard/companies/1">Acme Corp</lariv-field-link>`,
		`href="/dashboard/contacts/1/edit"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in detail html:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<svg") {
		t.Errorf("unexpected inline <svg> in DetailPage")
	}
}
