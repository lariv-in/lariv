package lib

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestHRScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	schedID := int64(4)
	baseSalary := "100000"
	dob := time.Date(1990, 12, 10, 0, 0, 0, 0, time.UTC)
	app.SetItem(hr.GetEmployeeFunc(func(_ context.Context, id int64) (hr.Employee, bool, error) {
		return hr.Employee{
			ID:           id,
			UserID:       7,
			EmployeeCode: "EMP-007",
			ScheduleID:   &schedID,
			User:         usersLib.User{ID: 7, Name: "Ada Lovelace"},
			DateOfBirth:  &dob,
			BaseSalary:   &baseSalary,
		}, true, nil
	}), "hr", "services", "get_employee")

	shiftDur := 8 * time.Hour
	defaultTZ := "Asia/Kolkata"
	app.SetItem(hr.GetPreferencesFunc(func(_ context.Context) (hr.Preferences, error) {
		return hr.Preferences{
			ShiftDuration:     &shiftDur,
			DefaultTimezone:   &defaultTZ,
			DefaultScheduleID: &schedID,
		}, nil
	}), "hr", "services", "get_preferences")

	var punchedLat float64
	app.SetItem(hr.PunchInFunc(func(_ context.Context, userID int64, at *hr.LocationPoint) (hr.Attendance, error) {
		if at != nil {
			punchedLat = at.Latitude
		}
		return hr.Attendance{ID: 11, UserID: userID, StartedAt: time.Unix(1700000000, 0).UTC()}, nil
	}), "hr", "services", "punch_in")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{
		"get_employee", "employee_for_user", "get_ex_employee", "get_applicant",
		"get_hr_preferences", "leave_journal_balances", "evaluate_due_leaves",
		"managed_applicant_ids", "user_is_leave_manager",
		"approve_leave", "revoke_leave_approval", "reject_leave", "revoke_leave_rejection",
		"punch_in", "punch_out",
	} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local e = lariv.get_employee({ id = 9 }); return e.employee_code .. ":" .. tostring(e.schedule_id) .. ":" .. e.date_of_birth .. ":" .. e.base_salary`,
		scriptenv.DefaultLimits,
	)
	if err != nil || res != "EMP-007:4:1990-12-10:100000" {
		t.Fatalf("get_employee = (%#v, %v), want EMP-007:4:1990-12-10:100000", res, err)
	}

	res, err = scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local p = lariv.get_hr_preferences(); return p.shift_duration .. ":" .. p.default_timezone .. ":" .. tostring(p.default_schedule_id)`,
		scriptenv.DefaultLimits,
	)
	if err != nil || res != "8h0m0s:Asia/Kolkata:4" {
		t.Fatalf("get_hr_preferences = (%#v, %v), want 8h0m0s:Asia/Kolkata:4", res, err)
	}

	res, err = scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.punch_in({ user_id = 7, latitude = 12.97, longitude = 77.59 }).id`,
		scriptenv.DefaultLimits,
	)
	if err != nil || punchedLat != 12.97 || (res != int64(11) && res != float64(11)) {
		t.Fatalf("punch_in = (%#v, %v), lat=%v", res, err, punchedLat)
	}

	hitls := llmassistant.ListHITLBindings(app)
	for _, want := range []string{"delete_employee", "terminate_employee"} {
		var found *llmassistant.HITLBinding
		for i := range hitls {
			if hitls[i].Name == want {
				found = &hitls[i]
			}
		}
		if found == nil {
			t.Fatalf("expected %s HITL binding", want)
		}
		if _, err := found.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive") {
			t.Errorf("%s missing id error = %v", want, err)
		}
	}
}
