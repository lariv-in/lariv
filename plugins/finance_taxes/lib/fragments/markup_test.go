package fragments_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/plugins/finance_taxes/lib/fragments"
)

func TestListPageContextMenuAndPickerOmission(t *testing.T) {
	rows := []fragments.TaxRow{
		{
			IDText:     "1",
			Href:       "/dashboard/finance/taxes/1",
			EditHref:   "/dashboard/finance/taxes/1/edit",
			DeleteHref: "/dashboard/finance/taxes/1/delete",
			Name:       "GST 18%",
			Percentage: "18",
			TaxType:    "Levied",
			Kind:       "levied",
		},
	}

	var listBuf bytes.Buffer
	if err := fragments.ListPage(fragments.ListView{
		Title:      "Taxes",
		StorageKey: "finance-taxes-list",
		Action:     "/dashboard/finance/taxes",
		Rows:       rows,
	}).Render(context.Background(), &listBuf); err != nil {
		t.Fatalf("ListPage Render: %v", err)
	}
	listHTML := listBuf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/finance/taxes/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/finance/taxes/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(listHTML, want) {
			t.Fatalf("ListPage missing %q in:\n%s", want, listHTML)
		}
	}

	var pickerBuf bytes.Buffer
	if err := fragments.PickerPage(fragments.PickerView{
		Title:      "Select Taxes",
		StorageKey: "finance-taxes-picker",
		Action:     "/dashboard/finance/taxes/select",
		ForID:      "tax_ids",
		Rows:       rows,
	}).Render(context.Background(), &pickerBuf); err != nil {
		t.Fatalf("PickerPage Render: %v", err)
	}
	if strings.Contains(pickerBuf.String(), `slot="context-menu"`) {
		t.Fatalf("PickerPage must not render context-menu:\n%s", pickerBuf.String())
	}
}
