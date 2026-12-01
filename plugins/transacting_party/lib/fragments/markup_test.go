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
		Action:     "/dashboard/transacting-parties/pick",
		CreateHref: "/dashboard/transacting-parties/create",
		ForID:      "transacting_party_id",
		Rows: []TransactingPartyRow{
			{IDText: "1", Name: "Acme Corp", Kind: "Company"},
			{IDText: "2", Name: "Ada Lovelace", Kind: "Contact"},
		},
		Page:     1,
		PageSize: 12,
		Pages:    1,
	}).Render(context.Background(), &pickerBuf)
	if err != nil {
		t.Fatalf("PickerPage render: %v", err)
	}
	html := pickerBuf.String()
	for _, want := range []string{
		`storage-key="transacting-party-picker"`,
		`page-size="12"`,
		`name="page_size" value="12"`,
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
		Action:  "/dashboard/transacting-parties/pick",
		ForID:   "transacting_party_id",
		Columns: cols,
		Enabled: enabled,
		Rows: []TransactingPartyRow{
			{IDText: "1", Name: "Acme Corp", Kind: "Company"},
		},
		Page:     1,
		PageSize: 12,
		Pages:    3,
		PrevHref: "",
		NextHref: "/dashboard/transacting-parties/pick?page=2&page_size=12",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("PickerPage render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-column="name" checked`,
		`<input type="checkbox" data-column="kind">`,
		`<span>Acme Corp</span>`,
		`<lariv-table-pagination slot="pagination">`,
		`href="/dashboard/transacting-parties/pick?page=2&amp;page_size=12"`,
		`page-size="12"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in html:\n%s", want, html)
		}
	}
	if strings.Contains(html, `<span>Company</span>`) {
		t.Errorf("did not expect disabled column Company in html:\n%s", html)
	}
}

func TestTransactingPartyFormHasForeignKeysAndNoSVG(t *testing.T) {
	var buf bytes.Buffer
	err := TransactingPartyForm(FormView{
		Title:             "Create transacting party",
		Action:            "/dashboard/transacting-parties/create",
		Cancel:            "/dashboard/transacting-parties/pick",
		Submit:            "Create transacting party",
		CompanyPickerHref: "/dashboard/companies/pick",
		ContactPickerHref: "/dashboard/contacts/pick",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("TransactingPartyForm render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`name="company_id"`,
		`href="/dashboard/companies/pick"`,
		`name="individual_id"`,
		`href="/dashboard/contacts/pick"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q in TransactingPartyForm:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<svg") {
		t.Errorf("unexpected inline <svg> in TransactingPartyForm")
	}
}
