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
		LeaveTypes:        []LeaveTypeOption{{Code: "casual", Label: "Casual (3 available)"}, {Code: "lwp", Label: "Leave Without Pay (LWP) (unlimited)"}},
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
		`>Casual (3 available)</option>`,
		`>Leave Without Pay (LWP) (unlimited)</option>`,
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
		LeaveTypes:        []LeaveTypeOption{{Code: "lwp", Label: "Leave Without Pay (LWP) (unlimited)"}},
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
		`>Leave Without Pay (LWP) (unlimited)</option>`,
	} {
		if !strings.Contains(empHTML, want) {
			t.Fatalf("non-superadmin form missing %q in %s", want, empHTML)
		}
	}
	if strings.Contains(empHTML, `name="applied_by_id"`) {
		t.Fatalf("non-superadmin form must not contain applied_by_id: %s", empHTML)
	}
}
