package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// The party journal embeds this table, so it must carry every table control.
func TestHubPageHasTableControls(t *testing.T) {
	specs := []webcomponents.ColumnSpec{
		{Key: "number", Label: "Number", Default: true},
		{Key: "transacting_party", Label: "Transacting party", Default: true},
		{Key: "date", Label: "Date", Default: true},
		{Key: "references", Label: "References"},
		{Key: "total", Label: "Total", Default: true},
	}
	cols, enabled, _ := webcomponents.ParseColumns("", specs)
	action := "/dashboard/finance/transacting-parties/7/journal/invoices"
	var buf bytes.Buffer
	err := HubPage(HubView{
		Title:          "Invoices",
		StorageKey:     "finance-invoices-journal",
		Action:         action,
		DefaultColumns: webcomponents.DefaultColumns(specs),
		Columns:        cols,
		Enabled:        enabled,
		Rows:           []HubRow{{Href: "/i/1", Number: "INV-1", Customer: "Acme", Date: "2026-01-01", References: "Reference: REF-1", Total: "10.00"}},
		Page:           1,
		Pages:          3,
		PageSize:       12,
		NextHref:       action + "?page=2",
		SortNumber:     financecommon.SortHeader{Label: "Number", Href: action + "?sort=number:asc"},
		SortReferences: financecommon.SortHeader{Label: "References", Href: action + "?sort=references:asc"},
		SortTotal:      financecommon.SortHeader{Label: "Total", Href: action + "?sort=total:asc"},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-form method="QUERY" action="` + action + `"`,
		`storage-key="finance-invoices-journal"`,
		`default-columns="number,transacting_party,date,total"`,
		`slot="search"`,
		`lariv-table-enabled-columns`,
		`data-column="references"`,
		`data-lariv-sort href="` + action + `?sort=number:asc"`,
		`lariv-table-pagination`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("hub table missing %q\n%s", want, html)
		}
	}
	if strings.Contains(html, "REF-1") {
		t.Errorf("non-default column value rendered by default\n%s", html)
	}
}

func TestHubPageContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := HubPage(HubView{
		Title:      "Invoices",
		StorageKey: "finance-invoices-drafts",
		Action:     "/dashboard/finance/invoices/drafts",
		Rows: []HubRow{
			{
				IDText:     "1",
				Href:       "/dashboard/finance/invoices/drafts/1",
				EditHref:   "/dashboard/finance/invoices/drafts/1/edit",
				DeleteHref: "/dashboard/finance/invoices/drafts/1/delete",
				Number:     "DRAFT-1",
			},
			{
				IDText: "2",
				Href:   "/dashboard/finance/invoices/posted/2",
				Number: "INV-2",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/finance/invoices/drafts/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/finance/invoices/drafts/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HubPage missing %q in:\n%s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu slot (omitted on immutable row), got %d in:\n%s", got, html)
	}
}

func TestInvoiceFormHasDeliveryDate(t *testing.T) {
	var buf bytes.Buffer
	if err := InvoiceForm(InvoiceFormView{
		Title:        "New Draft Invoice",
		Action:       "/dashboard/finance/invoices/drafts/create",
		Submit:       "Create Draft",
		Datetime:     "2026-12-11T10:00",
		DeliveryDate: "2026-12-15",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("InvoiceForm Render: %v", err)
	}
	want := `<lariv-input-date name="delivery_date" label="Delivery Date" value="2026-12-15"></lariv-input-date>`
	if !strings.Contains(buf.String(), want) {
		t.Fatalf("InvoiceForm missing %q in:\n%s", want, buf.String())
	}
}

func TestHubPagePeriodFilter(t *testing.T) {
	var emptyBuf bytes.Buffer
	if err := HubPage(HubView{Title: "Draft Invoices"}).Render(context.Background(), &emptyBuf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(emptyBuf.String(), "lariv-environment-period") {
		t.Fatalf("expected period filter omitted when Prefix is empty:\n%s", emptyBuf.String())
	}

	var buf bytes.Buffer
	if err := HubPage(HubView{
		Title: "Posted Invoices",
		PeriodFilter: PeriodFilterView{
			Prefix:                "finance_invoices",
			Mode:                  "month",
			ActiveLabel:           "Dec 2026",
			Month:                 "2026-12",
			CalendarYearsJSON:     `[{"value":"2026","label":"2026"}]`,
			FinancialYearsJSON:    `[{"value":"2026","label":"FY 2026-27"}]`,
			CalendarQuartersJSON:  `[{"value":"2026-Q4","label":"2026 Q4 (Oct–Dec)"}]`,
			FinancialQuartersJSON: `[{"value":"2026-FQ3","label":"FY 2026-27 Q3 (Oct–Dec)"}]`,
		},
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-period-badge`,
		`Dec 2026`,
		`<lariv-table-button-filter slot="actions">`,
		`<lariv-environment-period`,
		`prefix="finance_invoices"`,
		`mode="month"`,
		`month="2026-12"`,
		`data-period-clear`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HubPage period filter missing %q:\n%s", want, html)
		}
	}
}
