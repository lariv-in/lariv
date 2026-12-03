package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestAttendanceListContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := AttendanceList(AttendanceListView{
		Action:   "/dashboard/hr/attendances",
		Page:     1,
		Pages:    1,
		PageSize: 25,
		Rows: []AttendanceRow{
			{
				ID:         1,
				UserName:   "Alice",
				Href:       "/dashboard/hr/attendances/1",
				EditHref:   "/dashboard/hr/attendances/1/edit",
				DeleteHref: "/dashboard/hr/attendances/1/delete",
			},
			{
				ID:       2,
				UserName: "Bob",
				Href:     "/dashboard/hr/attendances/2",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/hr/attendances/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/hr/attendances/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}
}
