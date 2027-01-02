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
		ApproveHref:      "/dashboard/hr/overtime/queue/1/approve",
		RejectHref:       "/dashboard/hr/overtime/queue/1/reject",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, "Alice") || !strings.Contains(html, `<lariv-button-modal href="/dashboard/hr/overtime/queue/1/approve"`) {
		t.Fatalf("unexpected OvertimeEntryDetail html: %s", html)
	}
}

func TestOvertimeQueueBulkActions(t *testing.T) {
	var buf bytes.Buffer
	err := OvertimeQueue(OvertimeQueueView{
		Title:           "Overtime Pending",
		StatusFilter:    "pending",
		ScanHref:        "/dashboard/hr/overtime/queue/scan",
		BulkApproveHref: "/dashboard/hr/overtime/queue/bulk-approve",
		BulkRejectHref:  "/dashboard/hr/overtime/queue/bulk-reject",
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
		`<lariv-selection-action mode="modal" href="/dashboard/hr/overtime/queue/bulk-approve" icon="check" shape="square" size="sm" variant="primary" aria-label="Approve Selected" title="Approve Selected"></lariv-selection-action>`,
		`<lariv-selection-action mode="modal" href="/dashboard/hr/overtime/queue/bulk-reject" icon="x" shape="square" size="sm" variant="error" aria-label="Reject Selected" title="Reject Selected"></lariv-selection-action>`,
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
		{Key: "payout", Label: "Payout", Default: false},
		{Key: "co", Label: "CO", Default: true},
		{Key: "status", Label: "Status", Default: true},
	})
	var buf bytes.Buffer
	err := OvertimeQueue(OvertimeQueueView{
		Title:        "Overtime Pending",
		Action:       "/dashboard/hr/overtime",
		TableKey:     "pending",
		StorageKey:   "hr-overtime-pending",
		StatusFilter: "pending",
		Query:        "alice",
		Schema:       `{"fields":[]}`,
		Sort:         "work_date",
		Columns:      cols,
		Enabled:      enabled,
		EmployeeSort: QueueSortHeader{Label: "Employee", Href: "/dashboard/hr/overtime?table=pending&sort=employee"},
		DateSort:     QueueSortHeader{Label: "Date", Href: "/dashboard/hr/overtime?table=pending&sort=-work_date", Dir: "asc"},
		DayTypeSort:  QueueSortHeader{Label: "Day Type", Href: "/dashboard/hr/overtime?table=pending&sort=day_type"},
		WorkedSort:   QueueSortHeader{Label: "Worked", Href: "/dashboard/hr/overtime?table=pending&sort=worked"},
		OvertimeSort: QueueSortHeader{Label: "Overtime", Href: "/dashboard/hr/overtime?table=pending&sort=overtime"},
		COSort:       QueueSortHeader{Label: "CO", Href: "/dashboard/hr/overtime?table=pending&sort=co"},
		StatusSort:   QueueSortHeader{Label: "Status", Href: "/dashboard/hr/overtime?table=pending&sort=status"},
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
				Href:        "/dashboard/hr/overtime/queue/1",
				ApproveHref: "/dashboard/hr/overtime/queue/1/approve",
				RejectHref:  "/dashboard/hr/overtime/queue/1/reject",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-form method="QUERY" action="/dashboard/hr/overtime">`,
		`name="table" value="pending"`,
		`<lariv-codemirror-singleline slot="search" name="q" language="lucene"`,
		`<input type="hidden" name="sort" value="work_date" slot="search">`,
		`<lariv-table-enabled-columns slot="actions">`,
		`<a data-lariv-sort data-sort="asc" aria-sort="ascending"`,
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/hr/overtime/queue/1/approve" label="Approve" variant="primary"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/hr/overtime/queue/1/reject" label="Reject" variant="error"></lariv-button-modal>`,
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
	payoutSpecs := []webcomponents.ColumnSpec{
		{Key: "employee", Label: "Employee", Default: true},
		{Key: "rate_expr", Label: "Rate Formula", Default: false},
		{Key: "salary", Label: "Basic Salary", Default: false},
		{Key: "hourly_rate", Label: "Rate / hr", Default: false},
		{Key: "approved_ot", Label: "Approved OT", Default: true},
		{Key: "approved_payout", Label: "Approved Payout", Default: false},
		{Key: "pending_ot", Label: "Pending OT", Default: true},
		{Key: "pending_payout", Label: "Pending Payout", Default: false},
		{Key: "unpaid_leave_days", Label: "LWP / Unpaid Days", Default: true},
	}
	rows := []OvertimePayoutRow{
		{
			EmployeeName:    "Alice",
			RateExpr:        "basic_salary / (26 * expected_hours)",
			RateExprHref:    "/dashboard/hr/employees/7/overtime/rate-expression",
			BaseSalary:      "21000.00",
			HourlyRate:      "100.96",
			ApprovedOT:      "10h",
			ApprovedPayout:  "1000.00",
			PendingOT:       "5h",
			PendingPayout:   "500.00",
			UnpaidLeaveDays: "2.5",
		},
		{
			EmployeeName:    "Bob",
			RateExpr:        "net_monthly / 208",
			BaseSalary:      "18000.00",
			HourlyRate:      "86.54",
			ApprovedOT:      "4h",
			ApprovedPayout:  "346.15",
			PendingOT:       "0m",
			PendingPayout:   "0.00",
			UnpaidLeaveDays: "0",
		},
	}

	// Default view shows timings and LWP only; monetary columns are opt-in via column picker.
	defaultCols, defaultEnabled, _ := webcomponents.ParseColumns("", payoutSpecs)
	var defaultBuf bytes.Buffer
	if err := OvertimePayouts(OvertimePayoutsView{
		Title:                "Overtime Payout Summary",
		TableKey:             "payouts",
		StorageKey:           "hr-overtime-payout-summary",
		Action:               "/dashboard/hr/overtime",
		Columns:              defaultCols,
		Enabled:              defaultEnabled,
		TotalApprovedPayout:  "1000.00",
		TotalPendingPayout:   "500.00",
		TotalUnpaidLeaveDays: "2.5",
		Rows:                 rows,
	}).Render(context.Background(), &defaultBuf); err != nil {
		t.Fatal(err)
	}
	defaultHTML := defaultBuf.String()
	for _, want := range []string{
		`name="table" value="payouts"`,
		`<lariv-table-enabled-columns slot="actions">`,
		`<span>Employee</span>`,
		`<span>Approved OT</span>`,
		`<span>Pending OT</span>`,
		`<span>LWP / Unpaid Days</span>`,
		`<span>10h</span>`,
		`<span>5h</span>`,
		`<span>2.5</span>`,
		`data-column="approved_payout"`,
	} {
		if !strings.Contains(defaultHTML, want) {
			t.Fatalf("default payouts missing %q in %s", want, defaultHTML)
		}
	}
	for _, hidden := range []string{
		`<span>Rate Formula</span>`,
		`<span>Basic Salary</span>`,
		`<span>Rate / hr</span>`,
		`<span>Approved Payout</span>`,
		`<span>Pending Payout</span>`,
		`21000.00`,
		`1000.00`,
	} {
		if strings.Contains(defaultHTML, hidden) {
			t.Fatalf("default payouts unexpectedly includes %q in %s", hidden, defaultHTML)
		}
	}

	// Enabling all columns reveals monetary columns and rate formula modal link.
	allCols, allEnabled, _ := webcomponents.ParseColumns("employee,rate_expr,salary,hourly_rate,approved_ot,approved_payout,pending_ot,pending_payout,unpaid_leave_days", payoutSpecs)
	var buf bytes.Buffer
	err := OvertimePayouts(OvertimePayoutsView{
		Title:                "Overtime Payout Summary",
		TableKey:             "payouts",
		StorageKey:           "hr-overtime-payout-summary",
		Action:               "/dashboard/hr/overtime",
		Columns:              allCols,
		Enabled:              allEnabled,
		TotalApprovedPayout:  "1000.00",
		TotalPendingPayout:   "500.00",
		TotalUnpaidLeaveDays: "2.5",
		Rows:                 rows,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<span>Rate Formula</span>`,
		`<span>Basic Salary</span>`,
		`<span>Rate / hr</span>`,
		`<span>Approved Payout</span>`,
		`<span>Pending Payout</span>`,
		`<lariv-button-modal`,
		`label="basic_salary / (26 * expected_hours)"`,
		`net_monthly / 208`,
		`<span>LWP / Unpaid Days</span>`,
		`<span>2.5</span>`,
		`<span><strong>2.5</strong></span>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestOvertimeOverviewRender(t *testing.T) {
	var buf bytes.Buffer
	err := OvertimeOverview(OvertimeOverviewView{
		Title:         "Overtime",
		Notice:        "Scan complete: 3 pending overtime entries recalculated from current schedules and attendances.",
		RateExprLabel: "Rate Formula",
		RateExprHref:  "/dashboard/hr/employees/7/overtime/rate-expression",
		SummaryCards: []OvertimeSummaryCard{
			{Title: "Approved OT", Value: "12h", Subtext: "2 entries", Tone: "success"},
			{Title: "Pending OT", Value: "4h", Subtext: "1 entry", Tone: "selection"},
			{Title: "Undertime", Value: "1h", Subtext: "Recorded across entries", Tone: "default"},
			{Title: "Rejected Entries", Value: "1", Subtext: "Rejected overtime", Tone: "danger"},
			{Title: "LWP / Unpaid Days", Value: "2.5", Subtext: "Unpaid leave taken", Tone: "default"},
		},
		ShowPending: true,
		Pending: OvertimeQueueView{
			Title:        "Overtime Pending",
			TableKey:     "pending",
			StorageKey:   "hr-employee-overtime-pending",
			Action:       "/dashboard/hr/employees/7/overtime",
			StatusFilter: "pending",
			CanDecide:    true,
			Page:         1,
			Pages:        1,
			PageSize:     12,
		},
		ShowApproved: true,
		Approved: OvertimeQueueView{
			Title:        "Overtime Approved",
			TableKey:     "approved",
			StorageKey:   "hr-employee-overtime-approved",
			Action:       "/dashboard/hr/employees/7/overtime",
			StatusFilter: "approved",
			Page:         1,
			Pages:        1,
			PageSize:     12,
		},
		ShowRejected: true,
		Rejected: OvertimeQueueView{
			Title:        "Overtime Rejected",
			TableKey:     "rejected",
			StorageKey:   "hr-employee-overtime-rejected",
			Action:       "/dashboard/hr/employees/7/overtime",
			StatusFilter: "rejected",
			Page:         1,
			Pages:        1,
			PageSize:     12,
		},
		ShowPayouts: true,
		Payouts: OvertimePayoutsView{
			Title:      "Overtime Payout Summary",
			TableKey:   "payouts",
			StorageKey: "hr-employee-overtime-payouts",
			Action:     "/dashboard/hr/employees/7/overtime",
		},
		ShowLeaves: true,
		Leaves: []LeaveSummaryRow{
			{LeaveType: "Casual", PayType: "Paid", Earned: "6", Used: "2", Balance: "4"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`label="Rate Formula"`,
		`Scan complete: 3 pending overtime entries`,
		`Approved OT`,
		`12h`,
		`Pending OT`,
		`Undertime`,
		`Rejected Entries`,
		`LWP / Unpaid Days`,
		`var(--lariv-success-1)`,
		`var(--lariv-selection-1)`,
		`var(--lariv-danger-1)`,
		`var(--lariv-color-1)`,
		`storage-key="hr-employee-overtime-pending"`,
		`storage-key="hr-employee-overtime-approved"`,
		`storage-key="hr-employee-overtime-rejected"`,
		`storage-key="hr-employee-overtime-payouts"`,
		`storage-key="hr-employee-overview-leaves"`,
		`id="hr-overtime-selection-pending"`,
		`name="table" value="pending"`,
		`name="table" value="approved"`,
		`name="table" value="rejected"`,
		`name="table" value="payouts"`,
		`Casual`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("overtime overview missing %q in %s", want, html)
		}
	}

	// Restricted render omits hidden tables, salary toggle, and omitted cards.
	buf.Reset()
	err = OvertimeOverview(OvertimeOverviewView{
		Title: "Overtime",
		SummaryCards: []OvertimeSummaryCard{
			{Title: "Approved OT", Value: "4h", Subtext: "1 entry", Tone: "success"},
		},
		ShowPending: true,
		Pending: OvertimeQueueView{
			Title:        "Overtime Pending",
			TableKey:     "pending",
			StorageKey:   "hr-overtime-pending",
			Action:       "/dashboard/hr/overtime",
			StatusFilter: "pending",
			Page:         1,
			Pages:        1,
			PageSize:     12,
		},
		ShowPayouts: false,
		Payouts: OvertimePayoutsView{
			Title:      "Overtime Payout Summary",
			TableKey:   "payouts",
			StorageKey: "hr-overtime-payout-summary",
			Action:     "/dashboard/hr/overtime",
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	restrictedHTML := buf.String()
	for _, absent := range []string{
		`storage-key="hr-overtime-payout-summary"`,
		`name="table" value="payouts"`,
		`Overtime Payout Summary`,
		`Switch to Base Salary`,
		`storage-key="hr-overtime-rejected"`,
		`Rejected Entries`,
		`storage-key="hr-employee-overview-leaves"`,
	} {
		if strings.Contains(restrictedHTML, absent) {
			t.Fatalf("restricted overtime overview unexpectedly includes %q in %s", absent, restrictedHTML)
		}
	}
}

func TestOvertimeDecisionFormsRenderSummaryAndRows(t *testing.T) {
	summary := OvertimeDecisionSummary{
		Count:           2,
		TotalOvertime:   "6h",
		TotalPayout:     "1200.00",
		TotalProposedCO: "1.5",
		Rows: []OvertimeEntryRow{
			{
				ID:         "10",
				UserName:   "Alice",
				WorkDate:   "2026-12-06",
				DayType:    "weekend",
				Worked:     "4h",
				Expected:   "0m",
				Overtime:   "4h",
				Payout:     "800.00",
				ProposedCO: "1",
				Status:     "Pending",
			},
			{
				ID:         "11",
				UserName:   "Bob",
				WorkDate:   "2026-12-07",
				DayType:    "weekday",
				Worked:     "10h",
				Expected:   "8h",
				Overtime:   "2h",
				Payout:     "400.00",
				ProposedCO: "0.5",
				Status:     "Pending",
			},
		},
	}

	var buf bytes.Buffer
	if err := OvertimeBulkApproveForm("/dashboard/hr/overtime/queue/bulk-approve", summary, "").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`label="Approve Selected Overtime"`,
		`label="Entries">2</lariv-field-text>`,
		`label="Total Overtime">6h</lariv-field-text>`,
		`>1200.00</lariv-field-decimal>`,
		`label="Total CO">1.5</lariv-field-text>`,
		`<span>Alice</span>`,
		`<span>2026-12-06</span>`,
		`<span>Bob</span>`,
		`<span>2026-12-07</span>`,
		`<lariv-input-text slot="inputs" name="id" value="10" hidden></lariv-input-text>`,
		`<lariv-input-text slot="inputs" name="id" value="11" hidden></lariv-input-text>`,
		`<lariv-button-submit slot="actions" variant="primary">Approve Selected</lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("bulk approve missing %q in %s", want, html)
		}
	}

	buf.Reset()
	if err := OvertimeBulkRejectForm("/dashboard/hr/overtime/queue/bulk-reject", summary, "").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html = buf.String()
	for _, want := range []string{
		`label="Reject Selected Overtime"`,
		`<span>Alice</span>`,
		`<span>Bob</span>`,
		`<lariv-input-text slot="inputs" name="id" value="10" hidden></lariv-input-text>`,
		`<lariv-input-text slot="inputs" name="id" value="11" hidden></lariv-input-text>`,
		`<lariv-button-submit slot="actions" variant="error">Reject Selected</lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("bulk reject missing %q in %s", want, html)
		}
	}

	single := OvertimeDecisionSummary{
		Count:           1,
		TotalOvertime:   "4h",
		TotalPayout:     "800.00",
		TotalProposedCO: "1",
		Rows:            summary.Rows[:1],
	}
	buf.Reset()
	if err := OvertimeEntryApproveForm("/dashboard/hr/overtime/queue/10/approve", "1", single, "").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html = buf.String()
	for _, want := range []string{
		`label="Approve Overtime"`,
		`<span>Alice</span>`,
		`name="approved_co"`,
		`<lariv-button-submit slot="actions" variant="primary">Approve &amp; Credit CO</lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("single approve missing %q in %s", want, html)
		}
	}

	buf.Reset()
	if err := OvertimeEntryRejectForm("/dashboard/hr/overtime/queue/10/reject", single, "").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html = buf.String()
	for _, want := range []string{
		`label="Reject Overtime"`,
		`<span>Alice</span>`,
		`<lariv-button-submit slot="actions" variant="error">Reject</lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("single reject missing %q in %s", want, html)
		}
	}

	buf.Reset()
	if err := OvertimeBulkApproveForm("/dashboard/hr/overtime/queue/bulk-approve", OvertimeDecisionSummary{TotalOvertime: "0m", TotalPayout: "-", TotalProposedCO: "0"}, "").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html = buf.String()
	for _, want := range []string{
		`No pending overtime entries selected.`,
		`disabled`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("empty bulk approve missing %q in %s", want, html)
		}
	}
}
