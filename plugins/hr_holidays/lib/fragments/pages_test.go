package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestHolidayListContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := HolidayList(nil, []HolidayRow{
		{
			Title:      "New Year",
			Date:       "2026-01-01",
			Href:       "/dashboard/hr/holidays/1",
			EditHref:   "/dashboard/hr/holidays/1/edit",
			DeleteHref: "/dashboard/hr/holidays/1/delete",
		},
		{
			Title: "Read Only",
			Date:  "2026-01-26",
			Href:  "/dashboard/hr/holidays/2",
		},
	}, "", "", HolidayListView{
		Action:   "/dashboard/hr/holidays",
		Page:     1,
		Pages:    1,
		PageSize: 25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/hr/holidays/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/hr/holidays/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}
}
