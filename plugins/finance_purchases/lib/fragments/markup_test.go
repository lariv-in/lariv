package fragments_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/plugins/finance_purchases/lib/fragments"
)

func TestHubPageContextMenu(t *testing.T) {
	var buf bytes.Buffer
	if err := fragments.HubPage(fragments.HubView{
		Title:      "Draft Purchases",
		StorageKey: "finance-purchases-drafts",
		Action:     "/dashboard/finance/purchases/drafts",
		Rows: []fragments.HubRow{
			{
				IDText:     "1",
				Href:       "/dashboard/finance/purchases/drafts/1",
				EditHref:   "/dashboard/finance/purchases/drafts/1/edit",
				DeleteHref: "/dashboard/finance/purchases/drafts/1/delete",
				Number:     "PUR-1",
			},
			{
				IDText: "2",
				Href:   "/dashboard/finance/purchases/posted/2",
				Number: "PUR-2",
			},
		},
	}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("HubPage Render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/finance/purchases/drafts/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/finance/purchases/drafts/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HubPage missing %q in:\n%s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu slot (omitted on immutable row), got %d in:\n%s", got, html)
	}
}

func TestPurchaseFormAndDetailHaveDeliveryDate(t *testing.T) {
	var formBuf bytes.Buffer
	if err := fragments.DraftForm(fragments.DraftFormView{
		Title:        "New Draft Purchase",
		Action:       "/dashboard/finance/purchases/drafts/create",
		Submit:       "Create Draft",
		Datetime:     "2026-12-11T10:00",
		DeliveryDate: "2026-12-15",
	}).Render(context.Background(), &formBuf); err != nil {
		t.Fatalf("DraftForm Render: %v", err)
	}
	wantInput := `<lariv-input-date name="delivery_date" label="Delivery Date" value="2026-12-15"></lariv-input-date>`
	if !strings.Contains(formBuf.String(), wantInput) {
		t.Fatalf("DraftForm missing %q in:\n%s", wantInput, formBuf.String())
	}

	var detailBuf bytes.Buffer
	if err := fragments.DetailPage(fragments.DetailView{
		Title:        "PUR-1",
		Date:         "2026-12-11 10:00",
		DeliveryDate: "2026-12-15",
	}).Render(context.Background(), &detailBuf); err != nil {
		t.Fatalf("DetailPage Render: %v", err)
	}
	wantField := `<lariv-field-text label="Delivery date">2026-12-15</lariv-field-text>`
	if !strings.Contains(detailBuf.String(), wantField) {
		t.Fatalf("DetailPage missing %q in:\n%s", wantField, detailBuf.String())
	}
}
