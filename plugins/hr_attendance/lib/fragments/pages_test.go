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

func TestAttendanceTableFormRendersFormRoot(t *testing.T) {
	var buf bytes.Buffer
	err := AttendanceTableForm(AttendanceListView{
		Action:      "/dashboard/hr/attendances",
		PunchInHref: "/dashboard/hr/attendances/punch-in",
		Page:        1,
		Pages:       1,
		PageSize:    25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := strings.TrimSpace(buf.String())
	if !strings.HasPrefix(html, `<lariv-form method="QUERY"`) {
		t.Fatalf("expected <lariv-form method=\"QUERY\"> root, got %s", html)
	}
	if strings.Contains(html, "<lariv-attendance-punch") || strings.Contains(html, "<lariv-container-column") {
		t.Fatalf("unexpected outer page wrapper in AttendanceTableForm: %s", html)
	}
}

func TestPunchFormRendersFormRootWithError(t *testing.T) {
	var buf bytes.Buffer
	err := PunchForm("/dashboard/hr/attendances/punch-in", "Punch In", "location is required", true).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := strings.TrimSpace(buf.String())
	if !strings.HasPrefix(html, `<lariv-form method="POST"`) {
		t.Fatalf("expected <lariv-form method=\"POST\"> root, got %s", html)
	}
	if !strings.Contains(html, `<lariv-container-error slot="inputs" message="location is required"></lariv-container-error>`) {
		t.Fatalf("missing punch error in %s", html)
	}
	if strings.Contains(html, "<lariv-attendance-punch") || strings.Contains(html, "<lariv-table") {
		t.Fatalf("unexpected wrapper or table in PunchForm: %s", html)
	}
}

func TestAttendanceListPunchRowActiveAndDisabledStates(t *testing.T) {
	var buf bytes.Buffer
	err := AttendanceList(AttendanceListView{
		Action:       "/dashboard/hr/attendances",
		PunchInHref:  "/dashboard/hr/attendances/punch-in",
		PunchOutHref: "/dashboard/hr/attendances/punch-out",
		HasOpenPunch: false,
		Page:         1,
		Pages:        1,
		PageSize:     25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`class="hr-attendance-punch-row"`,
		`<lariv-attendance-punch data-punch-kind="in" data-punch-active>`,
		`<lariv-attendance-punch data-punch-kind="out">`,
		`<lariv-button-submit slot="actions">Punch In</lariv-button-submit>`,
		`<lariv-button-submit slot="actions" disabled>Punch Out</lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("when not punched in, missing %q in %s", want, html)
		}
	}

	buf.Reset()
	err = AttendanceList(AttendanceListView{
		Action:       "/dashboard/hr/attendances",
		PunchInHref:  "/dashboard/hr/attendances/punch-in",
		PunchOutHref: "/dashboard/hr/attendances/punch-out",
		HasOpenPunch: true,
		Page:         1,
		Pages:        1,
		PageSize:     25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html = buf.String()
	for _, want := range []string{
		`<lariv-attendance-punch data-punch-kind="in">`,
		`<lariv-attendance-punch data-punch-kind="out" data-punch-active>`,
		`<lariv-button-submit slot="actions" disabled>Punch In</lariv-button-submit>`,
		`<lariv-button-submit slot="actions">Punch Out</lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("when punched in, missing %q in %s", want, html)
		}
	}
}

func TestAttendanceListOpenStatusBannerAndCountdown(t *testing.T) {
	var buf bytes.Buffer
	err := AttendanceList(AttendanceListView{
		Action:             "/dashboard/hr/attendances",
		PunchInHref:        "/dashboard/hr/attendances/punch-in",
		PunchOutHref:       "/dashboard/hr/attendances/punch-out",
		HasOpenPunch:       true,
		OpenPunchStartedAt: "2026-12-10 19:03",
		AutoTimeoutAt:      "2026-12-11 04:03",
		AutoTimeoutISO:     "2026-12-10T22:33:00Z",
		Page:               1,
		Pages:              1,
		PageSize:           25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`class="hr-attendance-open-status"`,
		`Punched in at 2026-12-10 19:03 · Automatic timeout at 2026-12-11 04:03`,
		`data-punch-countdown="2026-12-10T22:33:00Z"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, `<lariv-field-subtitle>Punched in at`) {
		t.Fatalf("expected prominent status banner instead of lariv-field-subtitle: %s", html)
	}
}

func TestAttendanceTableColumnControlsAndDefaults(t *testing.T) {
	row := AttendanceRow{
		ID:            1,
		UserName:      "Alice",
		StartedAt:     "2026-12-10 09:00",
		EndedAt:       "2026-12-10 17:00",
		EntryLocation: "12.971700, 77.594700",
		ExitLocation:  "12.971800, 77.594800",
		Href:          "/dashboard/hr/attendances/1",
	}

	var buf bytes.Buffer
	err := AttendanceTableForm(AttendanceListView{
		Action:   "/dashboard/hr/attendances",
		Rows:     []AttendanceRow{row},
		Page:     1,
		Pages:    1,
		PageSize: 25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`default-columns="id,user,started_at,ended_at"`,
		`<input type="checkbox" data-column="id" checked>`,
		`<input type="checkbox" data-column="user" checked>`,
		`<input type="checkbox" data-column="started_at" checked>`,
		`<input type="checkbox" data-column="ended_at" checked>`,
		`<input type="checkbox" data-column="entry_location">`,
		`<input type="checkbox" data-column="exit_location">`,
		`<span>ID</span>`,
		`<span>User</span>`,
		`<span>Started</span>`,
		`<span>Ended</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("default columns missing %q in %s", want, html)
		}
	}
	for _, unwanted := range []string{
		`<span>Entry location</span>`,
		`<span>Exit location</span>`,
		`12.971700, 77.594700`,
		`12.971800, 77.594800`,
	} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("default columns should not render %q in %s", unwanted, html)
		}
	}

	buf.Reset()
	err = AttendanceTableForm(AttendanceListView{
		Action:   "/dashboard/hr/attendances",
		Rows:     []AttendanceRow{row},
		Enabled:  map[string]bool{"id": true, "entry_location": true, "exit_location": true},
		Page:     1,
		Pages:    1,
		PageSize: 25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html = buf.String()
	for _, want := range []string{
		`<input type="checkbox" data-column="entry_location" checked>`,
		`<input type="checkbox" data-column="exit_location" checked>`,
		`<span>Entry location</span>`,
		`<span>Exit location</span>`,
		`12.971700, 77.594700`,
		`12.971800, 77.594800`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("explicit columns missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, `<span>User</span>`) {
		t.Fatalf("unchecked User column should not render in %s", html)
	}
}
