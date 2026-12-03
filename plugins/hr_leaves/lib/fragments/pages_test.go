package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestLeaveListContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := LeaveList(LeaveListView{
		Title:    "Leave Applications",
		Action:   "/dashboard/hr/leaves/applications",
		Page:     1,
		Pages:    1,
		PageSize: 25,
		Rows: []LeaveRow{
			{
				ID:         1,
				UserName:   "Alice",
				Date:       "2026-05-01",
				LeaveType:  "casual",
				Status:     "Pending",
				Href:       "/dashboard/hr/leaves/1",
				EditHref:   "/dashboard/hr/leaves/1/edit",
				DeleteHref: "/dashboard/hr/leaves/1/delete",
			},
			{
				ID:        2,
				UserName:  "Bob",
				Date:      "2026-05-02",
				LeaveType: "sick",
				Status:    "Approved",
				Href:      "/dashboard/hr/leaves/2",
			},
			{
				ID:        3,
				UserName:  "Carol",
				Date:      "2026-05-03",
				LeaveType: "casual",
				Status:    "Rejected",
				Href:      "/dashboard/hr/leaves/3",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/hr/leaves/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/hr/leaves/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu (pending only), got %d", got)
	}
}
