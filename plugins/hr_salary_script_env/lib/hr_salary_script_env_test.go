package lib

import (
	"context"
	"slices"
	"testing"

	"github.com/lariv-in/lariv/core"
	hrsalary "github.com/lariv-in/lariv/plugins/hr_salary/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestHRSalaryScriptEnv(t *testing.T) {
	app := &core.App{}
	_ = scriptenv.Install(app)

	store := map[int64]hrsalary.EmployeeSalary{
		7: {
			ID:           1,
			EmployeeID:   7,
			EmployeeCode: "EMP-007",
			EmployeeName: "Ada Lovelace",
			Gender:       "female",
			BasicSalary:  20000,
			SalaryStructure: []hrsalary.SalarySection{
				{SectionName: "Gross", Rows: []hrsalary.SalaryRow{
					{Name: "Allowance", VariableName: "allowance", Expression: "basic_salary * 0.5", Currency: true},
					{Name: "Gross", VariableName: "gross", Expression: "basic_salary + allowance", Currency: true},
				}},
			},
			HourlySalary: "gross / 208",
			DailySalary:  "gross / 26",
		},
	}
	prefs := hrsalary.Preferences{
		DefaultSalaryStructure: store[7].SalaryStructure,
		DefaultHourlySalary:    "gross / 208",
		DefaultDailySalary:     "gross / 26",
	}

	app.SetItem(hrsalary.GetEmployeeSalaryFunc(func(_ context.Context, empID int64) (hrsalary.EmployeeSalary, bool, error) {
		r, ok := store[empID]
		return r, ok, nil
	}), hrsalary.Namespace, "services", "get_employee_salary")
	app.SetItem(hrsalary.SearchEmployeeSalariesFunc(func(_ context.Context, _ string, _ int) ([]hrsalary.EmployeeSalary, error) {
		var out []hrsalary.EmployeeSalary
		for _, r := range store {
			out = append(out, r)
		}
		return out, nil
	}), hrsalary.Namespace, "services", "search_employee_salaries")
	app.SetItem(hrsalary.SaveEmployeeSalaryFunc(func(_ context.Context, empID int64, in hrsalary.SalaryInput) (hrsalary.EmployeeSalary, error) {
		rec := hrsalary.EmployeeSalary{
			ID:              empID,
			EmployeeID:      empID,
			BasicSalary:     in.BasicSalary,
			Gender:          in.Gender,
			SalaryStructure: in.SalaryStructure,
			HourlySalary:    in.HourlySalary,
			DailySalary:     in.DailySalary,
		}
		store[empID] = rec
		return rec, nil
	}), hrsalary.Namespace, "services", "save_employee_salary")
	app.SetItem(hrsalary.DeleteEmployeeSalaryFunc(func(_ context.Context, empID int64) error {
		delete(store, empID)
		return nil
	}), hrsalary.Namespace, "services", "delete_employee_salary")
	app.SetItem(hrsalary.EvaluateSalaryFunc(hrsalary.ValidateAndEvaluate), hrsalary.Namespace, "services", "evaluate_salary")
	app.SetItem(hrsalary.GetSalaryPreferencesFunc(func(_ context.Context) (hrsalary.Preferences, error) {
		return prefs, nil
	}), hrsalary.Namespace, "services", "get_salary_preferences")
	app.SetItem(hrsalary.SaveSalaryPreferencesFunc(func(_ context.Context, in hrsalary.SalaryInput) error {
		prefs = hrsalary.Preferences{
			DefaultSalaryStructure: in.SalaryStructure,
			DefaultHourlySalary:    in.HourlySalary,
			DefaultDailySalary:     in.DailySalary,
		}
		return nil
	}), hrsalary.Namespace, "services", "save_salary_preferences")

	if err := Install(app); err != nil {
		t.Fatal(err)
	}

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	names := reg.AllNames()
	for _, want := range []string{"get_employee_salary", "search_employee_salaries", "evaluate_salary", "get_salary_preferences"} {
		if !slices.Contains(names, want) {
			t.Fatalf("missing script binding %q in %v", want, names)
		}
	}

	// Read binding returns evaluated salary.
	res, err := scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg,
		`local s = lariv.get_employee_salary({ employee_id = 7 }); return s.employee_code .. ":" .. tostring(s.basic_salary) .. ":" .. tostring(s.evaluated.sections[1].rows[2].value)`,
		scriptenv.DefaultLimits)
	if err != nil || res != "EMP-007:20000:30000" {
		t.Fatalf("get_employee_salary = (%#v, %v)", res, err)
	}

	// Search binding returns list.
	res, err = scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg,
		`return tostring(#lariv.search_employee_salaries({}).results)`,
		scriptenv.DefaultLimits)
	if err != nil || res != "1" {
		t.Fatalf("search_employee_salaries = (%#v, %v)", res, err)
	}

	// Evaluate binding computes inline formula.
	res, err = scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg,
		`local e = lariv.evaluate_salary({ basic_salary = 10000, salary_structure = {}, hourly_salary = "basic_salary / 100" }); return tostring(e.hourly_salary)`,
		scriptenv.DefaultLimits)
	if err != nil || res != "100" {
		t.Fatalf("evaluate_salary = (%#v, %v)", res, err)
	}

	// HITL bindings: create, update, delete, update_salary_preferences, set_salary_preferences.
	hitls := scriptenv.ListHITLBindings(app)
	if len(hitls) != 5 {
		t.Fatalf("expected 5 HITL bindings, got %d", len(hitls))
	}
	byName := map[string]scriptenv.HITLBinding{}
	for _, b := range hitls {
		byName[b.Name] = b
	}

	// Create employee 9 using default preferences.
	created, err := byName["create_employee_salary"].Run(context.Background(), app, nil, []any{
		map[string]any{"employee_id": 9, "basic_salary": 25000},
	})
	if err != nil {
		t.Fatalf("create_employee_salary: %v", err)
	}
	if cm := created.(map[string]any); cm["basic_salary"] != float64(25000) || cm["hourly_salary"] != "gross / 208" {
		t.Fatalf("unexpected created salary: %#v", cm)
	}

	// Duplicate create fails.
	if _, err := byName["create_employee_salary"].Run(context.Background(), app, nil, []any{
		map[string]any{"employee_id": 9, "basic_salary": 25000},
	}); err == nil {
		t.Fatal("expected error when creating duplicate salary")
	}

	// Partial update preserves existing structure and hourly expr.
	updated, err := byName["update_employee_salary"].Run(context.Background(), app, nil, []any{
		map[string]any{"employee_id": 9, "basic_salary": 30000},
	})
	if err != nil {
		t.Fatalf("update_employee_salary: %v", err)
	}
	if um := updated.(map[string]any); um["basic_salary"] != float64(30000) || um["hourly_salary"] != "gross / 208" {
		t.Fatalf("unexpected updated salary: %#v", um)
	}

	// Delete removes employee 9.
	if _, err := byName["delete_employee_salary"].Run(context.Background(), app, nil, []any{
		map[string]any{"employee_id": 9},
	}); err != nil {
		t.Fatalf("delete_employee_salary: %v", err)
	}
	if _, exists := store[9]; exists {
		t.Fatal("employee 9 salary should have been deleted")
	}

	// Preferences partial update.
	upPrefs, err := byName["update_salary_preferences"].Run(context.Background(), app, nil, []any{
		map[string]any{"default_hourly_salary": "basic_salary / 208"},
	})
	if err != nil {
		t.Fatalf("update_salary_preferences: %v", err)
	}
	if pm := upPrefs.(map[string]any); pm["default_hourly_salary"] != "basic_salary / 208" || pm["default_daily_salary"] != "gross / 26" {
		t.Fatalf("unexpected updated preferences: %#v", pm)
	}

	// Preferences full replace via set_salary_preferences resets omitted fields.
	setPrefs, err := byName["set_salary_preferences"].Run(context.Background(), app, nil, []any{
		map[string]any{"default_salary_structure": []any{}, "default_hourly_salary": "basic_salary / 160"},
	})
	if err != nil {
		t.Fatalf("set_salary_preferences: %v", err)
	}
	if pm := setPrefs.(map[string]any); pm["default_hourly_salary"] != "basic_salary / 160" || pm["default_daily_salary"] != "" {
		t.Fatalf("unexpected set preferences: %#v", pm)
	}

	// get_salary_preferences reads the updated preferences back.
	res, err = scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg,
		`local p = lariv.get_salary_preferences(); return p.default_hourly_salary .. ":" .. p.default_daily_salary`,
		scriptenv.DefaultLimits)
	if err != nil || res != "basic_salary / 160:" {
		t.Fatalf("get_salary_preferences = (%#v, %v)", res, err)
	}
}
