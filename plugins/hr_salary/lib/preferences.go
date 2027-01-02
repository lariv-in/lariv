package lib

import (
	"context"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_salary/lib/fragments"
)

func installPreferencesAddon(app *core.App) {
	hr.RegisterPreferencesAddon(app, hr.PreferencesAddon{
		ID:    "hr_salary",
		Order: 60,
		Title: "Salary Structure",
		Render: func(app *core.App, ctx context.Context) templ.Component {
			pool, err := poolOf(app)
			if err != nil {
				return nil
			}
			prefs, _ := loadPreferences(ctx, pool)
			raw, _ := MarshalSalaryStructureJSON(prefs.DefaultSalaryStructure)
			return fragments.SalaryPreferencesSection(raw, prefs.DefaultHourlySalary, prefs.DefaultDailySalary)
		},
		Save: func(app *core.App, ctx context.Context, values map[string][]string) error {
			pool, err := poolOf(app)
			if err != nil {
				return err
			}
			firstVal := func(k string) string {
				if vs := values[k]; len(vs) > 0 {
					return vs[0]
				}
				return ""
			}
			sections, err := ParseSalaryStructureJSON(firstVal("default_salary_structure"))
			if err != nil {
				return err
			}
			return savePreferences(ctx, pool, SalaryInput{
				SalaryStructure: sections,
				HourlySalary:    firstVal("default_hourly_salary"),
				DailySalary:     firstVal("default_daily_salary"),
			})
		},
	})
}
