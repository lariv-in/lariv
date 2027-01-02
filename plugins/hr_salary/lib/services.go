package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func loadPreferences(ctx context.Context, pool *pgxpool.Pool) (Preferences, error) {
	var raw, hourly, daily string
	err := pool.QueryRow(ctx, `
		SELECT default_salary_structure::text, COALESCE(default_hourly_salary, ''), COALESCE(default_daily_salary, '')
		FROM hr_salary.hr_salary_preferences
		WHERE id = 1`).Scan(&raw, &hourly, &daily)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preferences{DefaultSalaryStructure: []SalarySection{}}, nil
	}
	if err != nil {
		return Preferences{}, err
	}
	sections, err := ParseSalaryStructureJSON(raw)
	if err != nil {
		return Preferences{}, err
	}
	return Preferences{
		DefaultSalaryStructure: sections,
		DefaultHourlySalary:    hourly,
		DefaultDailySalary:     daily,
	}, nil
}

func loadPreferencesTx(ctx context.Context, tx pgx.Tx) (rawJSON, hourly, daily string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT default_salary_structure::text, COALESCE(default_hourly_salary, ''), COALESCE(default_daily_salary, '')
		FROM hr_salary.hr_salary_preferences
		WHERE id = 1`).Scan(&rawJSON, &hourly, &daily)
	if errors.Is(err, pgx.ErrNoRows) {
		return "[]", "", "", nil
	}
	if err != nil {
		return "", "", "", err
	}
	if strings.TrimSpace(rawJSON) == "" {
		rawJSON = "[]"
	}
	return rawJSON, hourly, daily, nil
}

func savePreferences(ctx context.Context, pool *pgxpool.Pool, input SalaryInput) error {
	sections := NormalizeSalarySections(input.SalaryStructure)
	hourly := strings.TrimSpace(input.HourlySalary)
	daily := strings.TrimSpace(input.DailySalary)
	if _, err := ValidateAndEvaluate(SalaryInput{
		BasicSalary:     0,
		Gender:          "",
		SalaryStructure: sections,
		HourlySalary:    hourly,
		DailySalary:     daily,
	}); err != nil {
		return err
	}
	raw, err := MarshalSalaryStructureJSON(sections)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO hr_salary.hr_salary_preferences (id, created_at, updated_at, default_salary_structure, default_hourly_salary, default_daily_salary)
		VALUES (1, now(), now(), $1::jsonb, $2, $3)
		ON CONFLICT (id) DO UPDATE SET
			default_salary_structure = EXCLUDED.default_salary_structure,
			default_hourly_salary = EXCLUDED.default_hourly_salary,
			default_daily_salary = EXCLUDED.default_daily_salary,
			updated_at = now()`, raw, hourly, daily)
	return err
}

func getEmployeeSalary(ctx context.Context, pool *pgxpool.Pool, employeeID int64) (EmployeeSalary, bool, error) {
	var rec EmployeeSalary
	var raw string
	err := pool.QueryRow(ctx, `
		SELECT s.id, s.created_at, s.updated_at, s.employee_id,
		       COALESCE(e.employee_code, ''), COALESCE(u.name, ''), COALESCE(e.gender, ''),
		       s.basic_salary::double precision, s.salary_structure::text,
		       COALESCE(s.hourly_salary, ''), COALESCE(s.daily_salary, '')
		FROM hr_salary.hr_salary_structures s
		JOIN hr.hr_employees e ON e.id = s.employee_id
		LEFT JOIN users.users u ON u.id = e.user_id
		WHERE s.employee_id = $1`, employeeID).Scan(
		&rec.ID, &rec.CreatedAt, &rec.UpdatedAt, &rec.EmployeeID,
		&rec.EmployeeCode, &rec.EmployeeName, &rec.Gender,
		&rec.BasicSalary, &raw, &rec.HourlySalary, &rec.DailySalary,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return EmployeeSalary{}, false, nil
	}
	if err != nil {
		return EmployeeSalary{}, false, err
	}
	sections, err := ParseSalaryStructureJSON(raw)
	if err != nil {
		return EmployeeSalary{}, false, err
	}
	rec.SalaryStructure = sections
	return rec, true, nil
}

func saveEmployeeSalary(ctx context.Context, pool *pgxpool.Pool, employeeID int64, input SalaryInput) (EmployeeSalary, error) {
	if employeeID <= 0 {
		return EmployeeSalary{}, &hr.ValidationError{Msg: "employee_id must be a positive integer"}
	}
	var gender string
	err := pool.QueryRow(ctx, `SELECT COALESCE(gender, '') FROM hr.hr_employees WHERE id = $1`, employeeID).Scan(&gender)
	if errors.Is(err, pgx.ErrNoRows) {
		return EmployeeSalary{}, &hr.NotFoundError{What: fmt.Sprintf("employee #%d", employeeID)}
	}
	if err != nil {
		return EmployeeSalary{}, err
	}
	sections := NormalizeSalarySections(input.SalaryStructure)
	hourly := strings.TrimSpace(input.HourlySalary)
	daily := strings.TrimSpace(input.DailySalary)
	if _, err := ValidateAndEvaluate(SalaryInput{
		BasicSalary:     input.BasicSalary,
		Gender:          gender,
		SalaryStructure: sections,
		HourlySalary:    hourly,
		DailySalary:     daily,
	}); err != nil {
		return EmployeeSalary{}, err
	}
	raw, err := MarshalSalaryStructureJSON(sections)
	if err != nil {
		return EmployeeSalary{}, err
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO hr_salary.hr_salary_structures (created_at, updated_at, employee_id, basic_salary, salary_structure, hourly_salary, daily_salary)
		VALUES (now(), now(), $1, $2, $3::jsonb, $4, $5)
		ON CONFLICT (employee_id) DO UPDATE SET
			basic_salary = EXCLUDED.basic_salary,
			salary_structure = EXCLUDED.salary_structure,
			hourly_salary = EXCLUDED.hourly_salary,
			daily_salary = EXCLUDED.daily_salary,
			updated_at = now()`, employeeID, input.BasicSalary, raw, hourly, daily); err != nil {
		return EmployeeSalary{}, err
	}
	saved, ok, err := getEmployeeSalary(ctx, pool, employeeID)
	if err != nil {
		return EmployeeSalary{}, err
	}
	if !ok {
		return EmployeeSalary{}, &hr.NotFoundError{What: fmt.Sprintf("salary for employee #%d", employeeID)}
	}
	return saved, nil
}

func listEmployeeSalaries(ctx context.Context, pool *pgxpool.Pool, query string, limit, offset int) ([]EmployeeSalary, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	q := strings.TrimSpace(query)
	var where string
	var args []any
	if q != "" {
		pat := pgdb.LikePattern(q)
		where = ` WHERE LOWER(COALESCE(u.name, '')) LIKE $1 OR LOWER(COALESCE(e.employee_code, '')) LIKE $1 OR LOWER(COALESCE(u.email, '')) LIKE $1`
		args = append(args, pat)
	}
	var total int64
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM hr.hr_employees e
		LEFT JOIN users.users u ON u.id = e.user_id
		LEFT JOIN hr_salary.hr_salary_structures s ON s.employee_id = e.id`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	limitArg := len(args) - 1
	offsetArg := len(args)
	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT COALESCE(s.id, 0), s.created_at, s.updated_at, e.id,
		       COALESCE(e.employee_code, ''), COALESCE(u.name, ''), COALESCE(e.gender, ''),
		       COALESCE(s.basic_salary, 0)::double precision, COALESCE(s.salary_structure::text, '[]'),
		       COALESCE(s.hourly_salary, ''), COALESCE(s.daily_salary, '')
		FROM hr.hr_employees e
		LEFT JOIN users.users u ON u.id = e.user_id
		LEFT JOIN hr_salary.hr_salary_structures s ON s.employee_id = e.id%s
		ORDER BY e.id DESC
		LIMIT $%d OFFSET $%d`, where, limitArg, offsetArg), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []EmployeeSalary
	for rows.Next() {
		var rec EmployeeSalary
		var raw string
		if err := rows.Scan(
			&rec.ID, &rec.CreatedAt, &rec.UpdatedAt, &rec.EmployeeID,
			&rec.EmployeeCode, &rec.EmployeeName, &rec.Gender,
			&rec.BasicSalary, &raw, &rec.HourlySalary, &rec.DailySalary,
		); err != nil {
			return nil, 0, err
		}
		sections, err := ParseSalaryStructureJSON(raw)
		if err != nil {
			sections = []SalarySection{}
		}
		rec.SalaryStructure = sections
		out = append(out, rec)
	}
	return out, total, rows.Err()
}

func copyDefaultSalaryToEmployee(_ *core.App, ctx context.Context, tx pgx.Tx, employeeID int64) error {
	rawJSON, hourly, daily, err := loadPreferencesTx(ctx, tx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO hr_salary.hr_salary_structures (created_at, updated_at, employee_id, basic_salary, salary_structure, hourly_salary, daily_salary)
		VALUES (now(), now(), $1, 0, $2::jsonb, $3, $4)
		ON CONFLICT (employee_id) DO NOTHING`, employeeID, rawJSON, hourly, daily)
	return err
}

func deleteEmployeeSalary(ctx context.Context, pool *pgxpool.Pool, employeeID int64) error {
	if employeeID <= 0 {
		return &hr.ValidationError{Msg: "employee_id must be a positive integer"}
	}
	tag, err := pool.Exec(ctx, `DELETE FROM hr_salary.hr_salary_structures WHERE employee_id = $1`, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &hr.NotFoundError{What: fmt.Sprintf("salary for employee #%d", employeeID)}
	}
	return nil
}

func installServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, Namespace, "services", name) }

	set("get_employee_salary", GetEmployeeSalaryFunc(func(ctx context.Context, employeeID int64) (EmployeeSalary, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return EmployeeSalary{}, false, err
		}
		return getEmployeeSalary(ctx, pool, employeeID)
	}))
	set("search_employee_salaries", SearchEmployeeSalariesFunc(func(ctx context.Context, query string, limit int) ([]EmployeeSalary, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		if limit <= 0 {
			limit = 20
		}
		if limit > 50 {
			limit = 50
		}
		rows, _, err := listEmployeeSalaries(ctx, pool, query, limit, 0)
		return rows, err
	}))
	set("save_employee_salary", SaveEmployeeSalaryFunc(func(ctx context.Context, employeeID int64, input SalaryInput) (EmployeeSalary, error) {
		pool, err := poolOf(app)
		if err != nil {
			return EmployeeSalary{}, err
		}
		return saveEmployeeSalary(ctx, pool, employeeID, input)
	}))
	set("delete_employee_salary", DeleteEmployeeSalaryFunc(func(ctx context.Context, employeeID int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteEmployeeSalary(ctx, pool, employeeID)
	}))
	set("evaluate_salary", EvaluateSalaryFunc(ValidateAndEvaluate))
	set("get_salary_preferences", GetSalaryPreferencesFunc(func(ctx context.Context) (Preferences, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Preferences{}, err
		}
		return loadPreferences(ctx, pool)
	}))
	set("save_salary_preferences", SaveSalaryPreferencesFunc(func(ctx context.Context, input SalaryInput) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return savePreferences(ctx, pool, input)
	}))
}
