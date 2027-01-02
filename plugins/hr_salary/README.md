# `lariv.hr_salary`

`lariv.hr_salary` (`v0.0.1`, fingerprint `642b9a9f-e08d-4adc-8e47-ce8b569265b2`) provides per-employee 1-1 salary structures stored in `hr_salary.hr_salary_structures`, singleton default preferences in `hr_salary.hr_salary_preferences` (seeded with the KTPL default structure), sequential formula evaluation powered by `github.com/expr-lang/expr`, derived `hourly_salary` and `daily_salary` expression fields, per-row currency rendering, an HR preferences addon, an employee-creation hook, and a custom `<lariv-input-salary-structure>` web component editor.

## Schema

- `hr_salary.hr_salary_preferences` (singleton `id = 1`): `default_salary_structure`, `default_hourly_salary`, `default_daily_salary`.
- `hr_salary.hr_salary_structures` (1-1 with `hr.hr_employees`): `employee_id UNIQUE`, `basic_salary`, `salary_structure`, `hourly_salary`, `daily_salary`.

## Evaluation Order

1. **Stage 0**: `basic_salary` (from `hr_salary.hr_salary_structures.basic_salary`) and `gender` (lowercased/trimmed from `hr.hr_employees.gender`), plus math helpers `min`, `max`, `round`, `floor`, `ceil`, `abs`.
2. **Stage 1**: Each row in `salary_structure` sequentially, seeing only Stage 0, preceding rows, and math helpers.
3. **Stage 2**: `hourly_salary` (bound as `hourly_salary`), seeing Stage 0, the full `salary_structure` table, and math helpers (never `daily_salary` or itself).
4. **Stage 3**: `daily_salary`, seeing Stage 0, the full `salary_structure` table, `hourly_salary` (if set), and math helpers (never itself).

Reserved row variable names: `min`, `max`, `round`, `floor`, `ceil`, `abs`, `basic_salary`, `gender`, `hourly_salary`, `daily_salary`.
