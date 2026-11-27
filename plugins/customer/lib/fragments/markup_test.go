package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestPickerStorageKeyAndNoSVG(t *testing.T) {
	var pickerBuf bytes.Buffer
	err := PickerPage(PickerView{
		Action:     "/dashboard/customers/pick",
		CreateHref: "/dashboard/customers/create",
		ForID:      "customer_id",
		Rows: []CustomerRow{
			{IDText: "1", Name: "Acme Corp", Kind: "Company"},
			{IDText: "2", Name: "Ada Lovelace", Kind: "Contact"},
		},
		Page:  1,
		Pages: 1,
	}).Render(context.Background(), &pickerBuf)
	if err != nil {
		t.Fatalf("PickerPage render: %v", err)
	}
	html := pickerBuf.String()
	for _, want := range []string{
		`storage-key="customer-picker"`,
		`Acme Corp`,
		`Company`,
		`Ada Lovelace`,
		`Contact`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in PickerPage:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<svg") {
		t.Errorf("unexpected inline <svg> in PickerPage")
	}
}

func TestPickerRendersOnlyEnabledColumns(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("name", []webcomponents.ColumnSpec{
		{Key: "name", Label: "Name"},
		{Key: "kind", Label: "Kind"},
	})
	var buf bytes.Buffer
	err := PickerPage(PickerView{
		Action:  "/dashboard/customers/pick",
		ForID:   "customer_id",
		Columns: cols,
		Enabled: enabled,
		Rows: []CustomerRow{
			{IDText: "1", Name: "Acme Corp", Kind: "Company"},
		},
		Page:  1,
		Pages: 1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("PickerPage render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-column="name" checked`,
		`<input type="checkbox" data-column="kind">`,
		`<span>Acme Corp</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in html:\n%s", want, html)
		}
	}
	if strings.Contains(html, `<span>Company</span>`) {
		t.Errorf("did not expect disabled column Company in html:\n%s", html)
	}
}

func TestCustomerFormHasForeignKeysAndNoSVG(t *testing.T) {
	var buf bytes.Buffer
	err := CustomerForm(FormView{
		Title:             "Create customer",
		Action:            "/dashboard/customers/create",
		Cancel:            "/dashboard/customers/pick",
		Submit:            "Create customer",
		CompanyPickerHref: "/dashboard/companies/pick",
		ContactPickerHref: "/dashboard/contacts/pick",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("CustomerForm render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`name="company_id"`,
		`href="/dashboard/companies/pick"`,
		`name="individual_id"`,
		`href="/dashboard/contacts/pick"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in CustomerForm:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<svg") {
		t.Errorf("unexpected inline <svg> in CustomerForm")
	}
}
