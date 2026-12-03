package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestOvertimeListContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := OvertimeList(OvertimeListView{
		Title:      "Overtime Applications",
		Action:     "/dashboard/hr/overtime/applications",
		ShowStatus: true,
		Page:       1,
		Pages:      1,
		PageSize:   25,
		Rows: []OvertimeRow{
			{
				ID:         1,
				UserName:   "Alice",
				StartTime:  "2026-05-01 18:00",
				EndTime:    "2026-05-01 20:00",
				Status:     "Pending",
				Href:       "/dashboard/hr/overtime/1",
				EditHref:   "/dashboard/hr/overtime/1/edit",
				DeleteHref: "/dashboard/hr/overtime/1/delete",
			},
			{
				ID:        2,
				UserName:  "Bob",
				StartTime: "2026-05-02 18:00",
				EndTime:   "2026-05-02 20:00",
				Status:    "Approved",
				Href:      "/dashboard/hr/overtime/2",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/hr/overtime/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/hr/overtime/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu (pending only), got %d", got)
	}
}
