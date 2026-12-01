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
	cols, enabled, _ := webcomponents.ParseColumns("", []webcomponents.ColumnSpec{{Key: "number", Label: "Number"}, {Key: "total", Label: "Total"}})
	action := "/dashboard/finance/transacting-parties/7/journal/invoices"
	var buf bytes.Buffer
	err := HubPage(HubView{
		Title:      "Invoices",
		StorageKey: "finance-invoices-journal",
		Action:     action,
		Columns:    cols,
		Enabled:    enabled,
		Rows:       []HubRow{{Href: "/i/1", Number: "INV-1", Total: "10.00"}},
		Page:       1,
		Pages:      3,
		PageSize:   12,
		NextHref:   action + "?page=2",
		SortNumber: financecommon.SortHeader{Label: "Number", Href: action + "?sort=number:asc"},
		SortTotal:  financecommon.SortHeader{Label: "Total", Href: action + "?sort=total:asc"},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-form method="QUERY" action="` + action + `"`,
		`storage-key="finance-invoices-journal"`,
		`slot="search"`,
		`lariv-table-enabled-columns`,
		`data-lariv-sort href="` + action + `?sort=number:asc"`,
		`lariv-table-pagination`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("hub table missing %q\n%s", want, html)
		}
	}
}
