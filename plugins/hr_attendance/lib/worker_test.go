package lib

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_attendance/lib/fragments"
)

func TestLoadShiftDurationFromPreferencesService(t *testing.T) {
	app := &core.App{}
	want := 8*time.Hour + 30*time.Minute
	app.SetItem(hr.GetPreferencesFunc(func(ctx context.Context) (hr.Preferences, error) {
		return hr.Preferences{ShiftDuration: &want}, nil
	}), "hr", "services", "get_preferences")

	if got := loadShiftDuration(context.Background(), app, nil); got != want {
		t.Fatalf("loadShiftDuration = %v, want %v", got, want)
	}

	app.SetItem(hr.GetPreferencesFunc(func(ctx context.Context) (hr.Preferences, error) {
		return hr.Preferences{ShiftDuration: nil}, nil
	}), "hr", "services", "get_preferences")

	if got := loadShiftDuration(context.Background(), app, nil); got != 0 {
		t.Fatalf("loadShiftDuration(nil) = %v, want 0", got)
	}
}

func TestTimeoutExpiredAttendancesSkipsWhenUnconfigured(t *testing.T) {
	app := &core.App{}
	app.SetItem(hr.GetPreferencesFunc(func(ctx context.Context) (hr.Preferences, error) {
		return hr.Preferences{ShiftDuration: nil}, nil
	}), "hr", "services", "get_preferences")

	n, err := timeoutExpiredAttendances(context.Background(), app, nil, time.Now().UTC())
	if err != nil || n != 0 {
		t.Fatalf("timeoutExpiredAttendances = (%d, %v), want (0, nil)", n, err)
	}
}

func TestAttendanceListShowsAutoTimeoutWhenPunchedIn(t *testing.T) {
	var buf bytes.Buffer
	err := fragments.AttendanceList(fragments.AttendanceListView{
		PunchInHref:        "/punch-in",
		PunchOutHref:       "/punch-out",
		HasOpenPunch:       true,
		OpenPunchStartedAt: "2026-12-03 09:00",
		AutoTimeoutAt:      "2026-12-03 17:00",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		"Punch Out",
		"Punched in at 2026-12-03 09:00",
		"Automatic timeout at 2026-12-03 17:00",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}

	buf.Reset()
	err = fragments.AttendanceList(fragments.AttendanceListView{
		PunchInHref:  "/punch-in",
		PunchOutHref: "/punch-out",
		HasOpenPunch: false,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "Automatic timeout at") {
		t.Fatalf("unexpected auto-timeout notice when not punched in: %s", buf.String())
	}
}
