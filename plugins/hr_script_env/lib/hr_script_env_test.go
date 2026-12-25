package lib

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestHRScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}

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

	app.SetItem(hr.CreateJobFormFunc(func(_ context.Context, in hr.JobFormWrite) (hr.JobForm, error) {
		return hr.JobForm{ID: 5, JobTitle: in.JobTitle, Description: in.Description, QuestionsJSON: "[]"}, nil
	}), "hr", "services", "create_job_form")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{
		"get_employee", "employee_for_user", "search_employees", "managed_applicant_ids", "user_is_leave_manager",
		"get_ex_employee", "search_ex_employees",
		"get_applicant", "search_applicants",
		"get_job_form", "search_job_forms", "create_job_form", "update_job_form",
		"get_hr_preferences", "get_leave_calc_preferences",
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
		t.Fatalf("get_employee = (%#v, %v)", res, err)
	}

	res, err = scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local j = lariv.create_job_form({ job_title = "Go Dev", description = "Build services" }); return tostring(j.id) .. ":" .. j.job_title`,
		scriptenv.DefaultLimits,
	)
	if err != nil || res != "5:Go Dev" {
		t.Fatalf("create_job_form = (%#v, %v)", res, err)
	}

	hitls := scriptenv.ListHITLBindings(app)
	wantHITL := []string{
		"create_employee", "update_employee", "delete_employee", "terminate_employee",
		"create_ex_employee", "update_ex_employee", "delete_ex_employee",
		"create_applicant", "update_applicant", "delete_applicant",
		"delete_job_form",
		"update_hr_preferences", "update_leave_calc_preferences",
	}
	for _, want := range wantHITL {
		var found *scriptenv.HITLBinding
		for i := range hitls {
			if hitls[i].Name == want {
				found = &hitls[i]
			}
		}
		if found == nil {
			t.Fatalf("expected %s HITL binding", want)
		}
	}

	// create_employee must require an existing user_id
	var createEmp *scriptenv.HITLBinding
	for i := range hitls {
		if hitls[i].Name == "create_employee" {
			createEmp = &hitls[i]
		}
	}
	if _, err := createEmp.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "user_id") {
		t.Fatalf("expected create_employee missing user_id error, got %v", err)
	}
}
