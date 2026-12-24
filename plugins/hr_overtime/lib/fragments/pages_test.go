package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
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

func TestOvertimeEntryDetailRender(t *testing.T) {
	var buf bytes.Buffer
	if err := OvertimeEntryDetail(OvertimeEntryDetailView{
		Title:            "Overtime Entry #1",
		UserName:         "Alice",
		WorkDate:         "2026-12-06",
		DayType:          "weekend",
		Status:           "Pending",
		Worked:           "4h",
		Expected:         "0m",
		Overtime:         "4h",
		Undertime:        "0m",
		Multiplier:       "1.5x",
		WeightedOvertime: "6h",
		ProposedCO:       "1",
		ApprovedCO:       "1",
		CanDecide:        true,
		ApproveHref:      "/dashboard/hr/overtime-queue/1/approve",
		RejectHref:       "/dashboard/hr/overtime-queue/1/reject",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, "Alice") || !strings.Contains(html, `<lariv-button-modal href="/dashboard/hr/overtime-queue/1/approve"`) {
		t.Fatalf("unexpected OvertimeEntryDetail html: %s", html)
	}
}

func TestOvertimeQueueBulkActions(t *testing.T) {
	var buf bytes.Buffer
	err := OvertimeQueue(OvertimeQueueView{
		Title:           "Overtime Pending",
		StatusFilter:    "pending",
		ScanHref:        "/dashboard/hr/overtime-queue/scan",
		BulkApproveHref: "/dashboard/hr/overtime-queue/bulk-approve",
		BulkRejectHref:  "/dashboard/hr/overtime-queue/bulk-reject",
		CanDecide:       true,
		Page:            1,
		Pages:           1,
		PageSize:        25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-selection-action mode="post" href="/dashboard/hr/overtime-queue/bulk-approve" icon="check" shape="square" size="sm" variant="primary" aria-label="Approve Selected" title="Approve Selected"></lariv-selection-action>`,
		`<lariv-selection-action mode="post" href="/dashboard/hr/overtime-queue/bulk-reject" icon="x" shape="square" size="sm" variant="plain" aria-label="Reject Selected" title="Reject Selected"></lariv-selection-action>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestOvertimeQueueTableActionsAndNoActionsColumn(t *testing.T) {
	cols, enabled, _ := webcomponents.ParseColumns("employee,work_date,day_type,worked,overtime,co,status", []webcomponents.ColumnSpec{
		{Key: "employee", Label: "Employee", Default: true},
		{Key: "work_date", Label: "Date", Default: true},
		{Key: "day_type", Label: "Day Type", Default: true},
		{Key: "worked", Label: "Worked", Default: true},
		{Key: "overtime", Label: "Overtime", Default: true},
		{Key: "payout", Label: "Payout", Default: true},
		{Key: "co", Label: "CO", Default: true},
		{Key: "status", Label: "Status", Default: true},
	})
	var buf bytes.Buffer
	err := OvertimeQueue(OvertimeQueueView{
		Title:        "Overtime Pending",
		Action:       "/dashboard/hr/overtime-queue/pending",
		StatusFilter: "pending",
		Query:        "alice",
		Schema:       `{"fields":[]}`,
		Sort:         "work_date",
		Columns:      cols,
		Enabled:      enabled,
		EmployeeSort: QueueSortHeader{Label: "Employee", Href: "/dashboard/hr/overtime-queue/pending?sort=employee"},
		DateSort:     QueueSortHeader{Label: "Date", Href: "/dashboard/hr/overtime-queue/pending?sort=-work_date", Dir: "asc"},
		DayTypeSort:  QueueSortHeader{Label: "Day Type", Href: "/dashboard/hr/overtime-queue/pending?sort=day_type"},
		WorkedSort:   QueueSortHeader{Label: "Worked", Href: "/dashboard/hr/overtime-queue/pending?sort=worked"},
		OvertimeSort: QueueSortHeader{Label: "Overtime", Href: "/dashboard/hr/overtime-queue/pending?sort=overtime"},
		COSort:       QueueSortHeader{Label: "CO", Href: "/dashboard/hr/overtime-queue/pending?sort=co"},
		StatusSort:   QueueSortHeader{Label: "Status", Href: "/dashboard/hr/overtime-queue/pending?sort=status"},
		CanDecide:    true,
		Page:         1,
		Pages:        1,
		PageSize:     12,
		Rows: []OvertimeEntryRow{
			{
				ID:          "1",
				UserName:    "Alice",
				WorkDate:    "2026-12-06",
				DayType:     "weekend",
				Worked:      "4h",
				Expected:    "0m",
				Overtime:    "4h",
				Payout:      "₹1,000",
				ProposedCO:  "1",
				Status:      "Pending",
				Href:        "/dashboard/hr/overtime-queue/1",
				ApproveHref: "/dashboard/hr/overtime-queue/1/approve",
				RejectHref:  "/dashboard/hr/overtime-queue/1/reject",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-form method="QUERY" action="/dashboard/hr/overtime-queue/pending">`,
		`<lariv-codemirror-singleline slot="search" name="q" language="lucene"`,
		`<input type="hidden" name="sort" value="work_date" slot="search">`,
		`<lariv-table-enabled-columns slot="actions">`,
		`<a data-lariv-sort data-sort="asc" aria-sort="ascending"`,
		`<div slot="context-menu">`,
		`<lariv-button-post href="/dashboard/hr/overtime-queue/1/approve" label="Approve" variant="primary"></lariv-button-post>`,
		`<lariv-button-post href="/dashboard/hr/overtime-queue/1/reject" label="Reject" variant="plain"></lariv-button-post>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	for _, unwanted := range []string{
		`<span>Actions</span>`,
		`<span>Payout</span>`,
		`₹1,000`,
		`aria-label="Approve"`,
		`aria-label="Reject"`,
	} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("unexpected %q in %s", unwanted, html)
		}
	}
}

func TestOvertimePayoutsRendersUnpaidLeaveColumn(t *testing.T) {
	var buf bytes.Buffer
	err := OvertimePayouts(OvertimePayoutsView{
		Title:                "Overtime Payout Summary (from Base Salary)",
		TotalApprovedPayout:  "₹1,000.00",
		TotalPendingPayout:   "₹500.00",
		TotalUnpaidLeaveDays: "2.5",
		Rows: []OvertimePayoutRow{
			{
				EmployeeName:    "Alice",
				BaseSalary:      "₹21,000.00",
				HourlyRate:      "₹100.96",
				ApprovedOT:      "10h",
				ApprovedPayout:  "₹1,000.00",
				PendingOT:       "5h",
				PendingPayout:   "₹500.00",
				UnpaidLeaveDays: "2.5",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<span>LWP / Unpaid Days</span>`,
		`<span>2.5</span>`,
		`<span><strong>2.5</strong></span>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}
