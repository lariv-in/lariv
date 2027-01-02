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

func TestEmployeeLeaveAllocationsRender(t *testing.T) {
	var buf bytes.Buffer
	err := EmployeeLeaveAllocations(EmployeeLeaveAllocationsView{
		Title:           "Leave Allocation",
		EmployeeName:    "Alice",
		ProbationStatus: "Not set (privilege leave disallowed)",
		Action:          "/dashboard/hr/leaves/employees/1/allocations",
		RunAction:       "/dashboard/hr/leaves/employees/1/allocations/run",
		CanMutate:       true,
		Balances: []LeaveBalanceRowView{
			{Name: "Leave Without Pay (LWP)", PayType: "Unpaid (LWP)", Earned: "0", Used: "2", Balance: "-2"},
		},
		Items: []LeaveAllocationItemView{
			{
				Code:                "casual",
				Name:                "Casual",
				AccrualMode:         "periodic",
				DefaultEnabled:      "Enabled",
				DefaultAmount:       "1",
				DefaultScheduleKind: "monthly",
				DefaultMonth:        "1",
				DefaultDay:          "1",
				DefaultConsecutive:  "1",
				EffectiveSummary:    "1 monthly (day 1)",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`Run Accrual Now`,
		`/dashboard/hr/leaves/employees/1/allocations/run`,
		`Not set (privilege leave disallowed)`,
		`Leave Without Pay (LWP)`,
		`Unpaid (LWP)`,
		`name="casual_enabled"`,
		`name="casual_accrual_amount"`,
		`name="casual_schedule_kind"`,
		`name="casual_schedule_month"`,
		`name="casual_schedule_day"`,
		`name="casual_consecutive_required"`,
		`name="casual_max_balance"`,
		`Save Overrides`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestLeaveFormSuperadminVsNonSuperadmin(t *testing.T) {
	// Superadmin sees the user foreign-key input and sync element.
	var superBuf bytes.Buffer
	err := LeaveForm(LeaveFormView{
		Title:             "New leave application",
		Action:            "/dashboard/hr/leaves/create",
		CanSelectUser:     true,
		UserID:            "1",
		UserDisplay:       "Admin",
		UserHref:          "/users/select?for=applied_by_id",
		DayPart:           "full",
		WorkingDays:       "2.5",
		LeaveTypes:        []LeaveTypeOption{{Code: "casual", Label: "Casual", Description: "3 available"}, {Code: "lwp", Label: "Leave Without Pay (LWP)", Description: "Unlimited"}},
		EligibleTypesHref: "/dashboard/hr/leaves/eligible-types",
	}).Render(context.Background(), &superBuf)
	if err != nil {
		t.Fatal(err)
	}
	superHTML := superBuf.String()
	for _, want := range []string{
		`<lariv-input-foreign-key slot="inputs" id="applied_by_id" name="applied_by_id" label="User" value="1" display="Admin" href="/users/select?for=applied_by_id" placeholder="Select user…" required></lariv-input-foreign-key>`,
		`<lariv-field-text slot="inputs" label="Days consumed" data-leave-working-days>2.5</lariv-field-text>`,
		`<lariv-leave-type-sync slot="inputs" endpoint="/dashboard/hr/leaves/eligible-types" hidden></lariv-leave-type-sync>`,
		`<option value="casual" description="3 available">Casual</option>`,
		`<option value="lwp" description="Unlimited">Leave Without Pay (LWP)</option>`,
	} {
		if !strings.Contains(superHTML, want) {
			t.Fatalf("superadmin form missing %q in %s", want, superHTML)
		}
	}
	if strings.Contains(superHTML, `<lariv-input-select slot="inputs" name="applied_by_id"`) {
		t.Fatalf("superadmin form must not use select dropdown for applied_by_id: %s", superHTML)
	}

	// Non-superadmin sees disabled User text field and NO applied_by_id input.
	var empBuf bytes.Buffer
	err = LeaveForm(LeaveFormView{
		Title:             "New leave application",
		Action:            "/dashboard/hr/leaves/create",
		CanSelectUser:     false,
		UserDisplay:       "Alice",
		DayPart:           "full",
		LeaveTypes:        []LeaveTypeOption{{Code: "lwp", Label: "Leave Without Pay (LWP)", Description: "Unlimited"}},
		EligibleTypesHref: "/dashboard/hr/leaves/eligible-types",
	}).Render(context.Background(), &empBuf)
	if err != nil {
		t.Fatal(err)
	}
	empHTML := empBuf.String()
	for _, want := range []string{
		`<lariv-input-text slot="inputs" name="user_display" label="User" value="Alice" disabled></lariv-input-text>`,
		`<lariv-field-text slot="inputs" label="Days consumed" data-leave-working-days>-</lariv-field-text>`,
		`<lariv-leave-type-sync slot="inputs" endpoint="/dashboard/hr/leaves/eligible-types" hidden></lariv-leave-type-sync>`,
		`value="lwp"`,
		`<option value="lwp" description="Unlimited">Leave Without Pay (LWP)</option>`,
	} {
		if !strings.Contains(empHTML, want) {
			t.Fatalf("non-superadmin form missing %q in %s", want, empHTML)
		}
	}
	if strings.Contains(empHTML, `name="applied_by_id"`) {
		t.Fatalf("non-superadmin form must not contain applied_by_id: %s", empHTML)
	}
}

func TestLeaveJournalListRender(t *testing.T) {
	// Global view shows Employee column and links rows with application_id.
	var globalBuf bytes.Buffer
	err := LeaveJournalList(LeaveJournalListView{
		Title:             "Leave Journal",
		StorageKey:        "hr-leave-journal",
		ShowUser:          true,
		CanMutate:         true,
		RecalculateAction: "/dashboard/hr/leaves/journal/recalculate",
		Notice:            "Leave journal recalculated.",
		Action:            "/dashboard/hr/leaves/journal",
		Page:              1,
		Pages:             1,
		PageSize:          25,
		Rows: []LeaveJournalRow{
			{ID: 1, DateTime: "2026-12-01 09:00", UserName: "Alice", LeaveType: "Casual", Amount: "+1", Note: "Periodic accrual (monthly:2026-12)", ApplicationText: "-", EditHref: "/dashboard/hr/leaves/journal/1/edit", DeleteHref: "/dashboard/hr/leaves/journal/1/delete"},
			{ID: 2, DateTime: "2026-12-05 14:30", UserName: "Alice", LeaveType: "Casual", Amount: "-1", Note: "Leave approved", ApplicationText: "#12", Href: "/dashboard/hr/leaves/12"},
		},
	}).Render(context.Background(), &globalBuf)
	if err != nil {
		t.Fatal(err)
	}
	globalHTML := globalBuf.String()
	for _, want := range []string{
		`<span>Employee</span>`,
		`Alice`,
		`+1`,
		`-1`,
		`Periodic accrual (monthly:2026-12)`,
		`<lariv-table-row href="/dashboard/hr/leaves/12">`,
		`#12`,
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/hr/leaves/journal/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/hr/leaves/journal/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
		`href="/dashboard/hr/leaves/journal/recalculate" label="Recalculate"`,
		`Leave journal recalculated.`,
	} {
		if !strings.Contains(globalHTML, want) {
			t.Fatalf("global journal missing %q in %s", want, globalHTML)
		}
	}
	if got := strings.Count(globalHTML, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}

	// Per-employee view shows Employee detail header and omits redundant Employee column.
	var empBuf bytes.Buffer
	err = LeaveJournalList(LeaveJournalListView{
		Title:             "Leave Journal",
		StorageKey:        "hr-employee-leave-journal",
		EmployeeName:      "Alice",
		ShowUser:          false,
		CanMutate:         true,
		RecalculateAction: "/dashboard/hr/leaves/employees/1/journal/recalculate",
		Action:            "/dashboard/hr/leaves/employees/1/journal",
		Page:              1,
		Pages:             1,
		PageSize:          25,
	}).Render(context.Background(), &empBuf)
	if err != nil {
		t.Fatal(err)
	}
	empHTML := empBuf.String()
	if strings.Contains(empHTML, `<span>Employee</span>`) {
		t.Fatalf("per-employee journal should omit Employee column: %s", empHTML)
	}
	for _, want := range []string{
		`<lariv-field-text label="Employee">Alice</lariv-field-text>`,
		`href="/dashboard/hr/leaves/employees/1/journal/recalculate" label="Recalculate"`,
		`No leave journal entries yet.`,
	} {
		if !strings.Contains(empHTML, want) {
			t.Fatalf("per-employee journal missing %q in %s", want, empHTML)
		}
	}
}

func TestLeaveJournalEditFormRender(t *testing.T) {
	var buf bytes.Buffer
	err := LeaveJournalEditForm(LeaveJournalEditView{
		Title:       "Edit journal entry #5",
		Action:      "/dashboard/hr/leaves/journal/5/edit",
		DeleteHref:  "/dashboard/hr/leaves/journal/5/delete?next=%2Fdashboard%2Fhr%2Fleaves%2Fjournal",
		Next:        "/dashboard/hr/leaves/journal",
		UserDisplay: "Alice",
		DateTime:    "2026-12-01 09:00",
		LeaveType:   "casual",
		Amount:      "1.5",
		Note:        "Adjustment",
		LeaveTypes:  []LeaveTypeOption{{Code: "casual", Label: "Casual"}, {Code: "sick", Label: "Sick"}},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`action="/dashboard/hr/leaves/journal/5/edit"`,
		`name="next" value="/dashboard/hr/leaves/journal"`,
		`name="leave_type"`,
		`name="amount"`,
		`value="1.5"`,
		`name="note"`,
		`label="Delete"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("edit form missing %q in %s", want, html)
		}
	}
}

func TestLeavesOverviewRender(t *testing.T) {
	var buf bytes.Buffer
	err := LeavesOverview(LeavesOverviewView{
		Title:  "Leaves",
		Notice: "Leave journal recalculated.",
		SummaryCards: []LeaveSummaryCard{
			{Title: "Total Available", Value: "6.5", Subtext: "Earned: 9", Tone: "success"},
			{Title: "Total Used", Value: "2.5", Subtext: "Paid leaves", Tone: "selection"},
			{Title: "Casual", Value: "4", Subtext: "Used: 2 · Earned: 6", Tone: "default"},
		},
		Pending: LeaveListView{
			Title:      "Pending Applications",
			TableKey:   "pending",
			StorageKey: "hr-leaves-pending",
			EmptyText:  "No pending leave applications.",
			Action:     "/dashboard/hr/leaves",
			CreateHref: "/dashboard/hr/leaves/create",
			Page:       1,
			Pages:      1,
			PageSize:   12,
		},
		Approved: LeaveListView{
			Title:      "Leaves Approved",
			TableKey:   "approved",
			StorageKey: "hr-leaves-approved",
			EmptyText:  "No approved leaves.",
			Action:     "/dashboard/hr/leaves",
			Page:       1,
			Pages:      1,
			PageSize:   12,
		},
		Rejected: LeaveListView{
			Title:      "Leaves Rejected",
			TableKey:   "rejected",
			StorageKey: "hr-leaves-rejected",
			EmptyText:  "No rejected leaves.",
			Action:     "/dashboard/hr/leaves",
			Page:       1,
			Pages:      1,
			PageSize:   12,
		},
		ShowJournal: true,
		Journal: LeaveJournalListView{
			Title:             "Leave Journal",
			TableKey:          "journal",
			StorageKey:        "hr-leave-journal",
			ShowUser:          true,
			CanMutate:         true,
			RecalculateAction: "/dashboard/hr/leaves/journal/recalculate",
			Action:            "/dashboard/hr/leaves",
			Page:              1,
			Pages:             1,
			PageSize:          12,
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`Leave journal recalculated.`,
		`Total Available`,
		`6.5`,
		`Earned: 9`,
		`Total Used`,
		`2.5`,
		`Casual`,
		`var(--lariv-success-1)`,
		`var(--lariv-success-1-text)`,
		`var(--lariv-selection-1)`,
		`var(--lariv-selection-1-text)`,
		`var(--lariv-color-1)`,
		`var(--lariv-color-1-text)`,
		`storage-key="hr-leaves-pending"`,
		`storage-key="hr-leaves-approved"`,
		`storage-key="hr-leaves-rejected"`,
		`storage-key="hr-leave-journal"`,
		`action="/dashboard/hr/leaves"`,
		`name="table" value="pending"`,
		`name="table" value="approved"`,
		`name="table" value="rejected"`,
		`name="table" value="journal"`,
		`href="/dashboard/hr/leaves/create"`,
		`href="/dashboard/hr/leaves/journal/recalculate"`,
		`No pending leave applications.`,
		`No approved leaves.`,
		`No rejected leaves.`,
		`No leave journal entries yet.`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("leaves overview missing %q in %s", want, html)
		}
	}

	buf.Reset()
	err = LeavesOverview(LeavesOverviewView{
		Title: "Leaves",
		Pending: LeaveListView{
			Title:      "Pending Applications",
			TableKey:   "pending",
			StorageKey: "hr-leaves-pending",
			EmptyText:  "No pending leave applications.",
			Action:     "/dashboard/hr/leaves",
			Page:       1,
			Pages:      1,
			PageSize:   12,
		},
		ShowJournal: false,
		Journal: LeaveJournalListView{
			Title:             "Leave Journal",
			TableKey:          "journal",
			StorageKey:        "hr-leave-journal",
			RecalculateAction: "/dashboard/hr/leaves/journal/recalculate",
			Action:            "/dashboard/hr/leaves",
			Page:              1,
			Pages:             1,
			PageSize:          12,
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	nonSuperHTML := buf.String()
	for _, absent := range []string{
		`storage-key="hr-leave-journal"`,
		`name="table" value="journal"`,
		`Leave Journal`,
		`journal/recalculate`,
	} {
		if strings.Contains(nonSuperHTML, absent) {
			t.Fatalf("non-superuser leaves overview includes %q in %s", absent, nonSuperHTML)
		}
	}
}
