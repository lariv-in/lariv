package fragments_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/plugins/finance_products/lib/fragments"
)

func TestListPageContextMenuAndPickerOmission(t *testing.T) {
	rows := []fragments.ProductRow{
		{
			IDText:     "1",
			Href:       "/dashboard/finance/products/1",
			EditHref:   "/dashboard/finance/products/1/edit",
			DeleteHref: "/dashboard/finance/products/1/delete",
			Name:       "Widget",
			Kind:       "Goods",
		},
	}

	var listBuf bytes.Buffer
	if err := fragments.ListPage(fragments.ListView{
		Title:      "Products",
		StorageKey: "finance-products-list",
		Action:     "/dashboard/finance/products",
		Rows:       rows,
	}).Render(context.Background(), &listBuf); err != nil {
		t.Fatalf("ListPage Render: %v", err)
	}
	listHTML := listBuf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/finance/products/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/finance/products/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(listHTML, want) {
			t.Fatalf("ListPage missing %q in:\n%s", want, listHTML)
		}
	}

	var pickerBuf bytes.Buffer
	if err := fragments.PickerPage(fragments.PickerView{
		Title:      "Select Product",
		StorageKey: "finance-products-picker",
		Action:     "/dashboard/finance/products/select",
		ForID:      "product_id",
		Rows:       rows,
	}).Render(context.Background(), &pickerBuf); err != nil {
		t.Fatalf("PickerPage Render: %v", err)
	}
	if strings.Contains(pickerBuf.String(), `slot="context-menu"`) {
		t.Fatalf("PickerPage must not render context-menu:\n%s", pickerBuf.String())
	}
}
