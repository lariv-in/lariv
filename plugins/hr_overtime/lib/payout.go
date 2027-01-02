package lib

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/expr-lang/expr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	hrsalary "github.com/lariv-in/lariv/plugins/hr_salary/lib"
)

const standardWorkingDaysPerMonth = 26.0

// DefaultHourlyRateExpression is the built-in expr fallback when neither the
// employee override nor hr_overtime_preferences sets hourly_rate_expression.
const DefaultHourlyRateExpression = "basic_salary / (26 * expected_hours)"

// ComputeHourlyRateFromBase derives hourly overtime rate from monthly base_salary
// using 26 working days/month * daily expectedHours (default 8h), falling back to hourly_wage.
func ComputeHourlyRateFromBase(baseSalary, hourlyWage *string, expectedHours time.Duration) (float64, float64) {
	if expectedHours <= 0 {
		expectedHours = 8 * time.Hour
	}
	var base float64
	if baseSalary != nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(*baseSalary), 64); err == nil && v > 0 {
			base = v
		}
	}
	if base > 0 {
		return base, base / (standardWorkingDaysPerMonth * expectedHours.Hours())
	}
	if hourlyWage != nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(*hourlyWage), 64); err == nil && v > 0 {
			return 0, v
		}
	}
	return 0, 0
}

// ResolveHourlyRateExpression returns the first non-empty expression among the
// user override, preferences default, and DefaultHourlyRateExpression.
func ResolveHourlyRateExpression(userOverride, prefDefault string) string {
	if s := strings.TrimSpace(userOverride); s != "" {
		return s
	}
	if s := strings.TrimSpace(prefDefault); s != "" {
		return s
	}
	return DefaultHourlyRateExpression
}

// BuildSalaryEvalEnv constructs the expr evaluation environment from an
// evaluated hr_salary structure, employee gender, and daily expectedHours.
// Every evaluated row variable in salary_structure plus basic_salary, gender,
// expected_hours, hourly_salary, daily_salary, and math helpers are exposed.
func BuildSalaryEvalEnv(eval hrsalary.EvaluatedSalary, gender string, expectedHours time.Duration) map[string]any {
	if expectedHours <= 0 {
		expectedHours = 8 * time.Hour
	}
	env := map[string]any{
		"basic_salary":   eval.BasicSalary,
		"gender":         strings.ToLower(strings.TrimSpace(gender)),
		"expected_hours": expectedHours.Hours(),
		"min":            func(a, b float64) float64 { return math.Min(a, b) },
		"max":            func(a, b float64) float64 { return math.Max(a, b) },
		"round":          func(a float64) float64 { return math.Round(a) },
		"floor":          func(a float64) float64 { return math.Floor(a) },
		"ceil":           func(a float64) float64 { return math.Ceil(a) },
		"abs":            func(a float64) float64 { return math.Abs(a) },
	}
	for _, sec := range eval.Sections {
		for _, row := range sec.Rows {
			if row.Error == "" && row.VariableName != "" {
				env[row.VariableName] = row.Value
			}
		}
	}
	if eval.HourlySalarySet && eval.HourlySalaryError == "" {
		env["hourly_salary"] = eval.HourlySalary
	}
	if eval.DailySalarySet && eval.DailySalaryError == "" {
		env["daily_salary"] = eval.DailySalary
	}
	return env
}

// ValidateHourlyRateExprSyntax validates that expression parses cleanly as an
// expr formula (allowing arbitrary salary table variable names). An empty
// expression is valid and means "inherit default".
func ValidateHourlyRateExprSyntax(expression string) error {
	f := strings.TrimSpace(expression)
	if f == "" {
		return nil
	}
	if _, err := expr.Compile(f, expr.AllowUndefinedVariables()); err != nil {
		return &hr.ValidationError{Msg: fmt.Sprintf("invalid hourly rate expression %q: %v", f, err)}
	}
	return nil
}

// EvaluateHourlyRateExpr compiles and evaluates expression against env,
// returning a non-negative finite hourly rate.
func EvaluateHourlyRateExpr(expression string, env map[string]any) (float64, error) {
	f := strings.TrimSpace(expression)
	if f == "" {
		return 0, nil
	}
	prog, err := expr.Compile(f, expr.Env(env), expr.AsFloat64())
	if err != nil {
		return 0, &hr.ValidationError{Msg: fmt.Sprintf("invalid hourly rate expression %q: %v", f, err)}
	}
	res, err := expr.Run(prog, env)
	if err != nil {
		return 0, &hr.ValidationError{Msg: fmt.Sprintf("error evaluating hourly rate expression %q: %v", f, err)}
	}
	v, ok := res.(float64)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, &hr.ValidationError{Msg: fmt.Sprintf("hourly rate expression %q did not evaluate to a finite number", f)}
	}
	if v < 0 {
		return 0, &hr.ValidationError{Msg: fmt.Sprintf("hourly rate expression %q evaluated to a negative number", f)}
	}
	return v, nil
}

func computePayout(weightedOT time.Duration, hourlyRate float64) float64 {
	if weightedOT <= 0 || hourlyRate <= 0 {
		return 0
	}
	return weightedOT.Hours() * hourlyRate
}

// EmployeePayoutSummary holds aggregated overtime hours, INR payout totals, and
// unpaid (LWP) leave days for a single employee.
type EmployeePayoutSummary struct {
	UserID          int64
	EmployeeID      int64
	EmployeeName    string
	RateExpression  string
	RateError       string
	BaseSalary      float64
	HourlyRate      float64
	ApprovedOT      time.Duration
	ApprovedPayout  float64
	PendingOT       time.Duration
	PendingPayout   float64
	UnpaidLeaveDays float64
}

func loadUserRateExpressionOverride(ctx context.Context, pool *pgxpool.Pool, userID int64) (string, error) {
	var raw string
	err := pool.QueryRow(ctx,
		`SELECT COALESCE(hourly_rate_expression, '') FROM hr_overtime.hr_overtime_user_settings WHERE user_id = $1`,
		userID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(raw), nil
}

func saveUserRateExpressionOverride(ctx context.Context, pool *pgxpool.Pool, userID int64, expression string) error {
	trimmed := strings.TrimSpace(expression)
	if err := ValidateHourlyRateExprSyntax(trimmed); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO hr_overtime.hr_overtime_user_settings (user_id, hourly_rate_expression, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id) DO UPDATE
		SET hourly_rate_expression = EXCLUDED.hourly_rate_expression, updated_at = now()`,
		userID, trimmed)
	return err
}

func loadEmployeeSalaryInput(ctx context.Context, app *core.App, pool *pgxpool.Pool, empID int64, gender string) (hrsalary.SalaryInput, bool) {
	if empID <= 0 {
		return hrsalary.SalaryInput{Gender: gender}, false
	}
	if app != nil {
		if fn, ok := app.GetItem[hrsalary.GetEmployeeSalaryFunc](hrsalary.Namespace, "services", "get_employee_salary"); ok && fn != nil {
			rec, found, err := fn(ctx, empID)
			if err == nil && found {
				g := rec.Gender
				if strings.TrimSpace(g) == "" {
					g = gender
				}
				return hrsalary.SalaryInput{
					BasicSalary:     rec.BasicSalary,
					Gender:          g,
					SalaryStructure: rec.SalaryStructure,
					HourlySalary:    rec.HourlySalary,
					DailySalary:     rec.DailySalary,
				}, true
			}
		}
	}
	if pool == nil {
		return hrsalary.SalaryInput{Gender: gender}, false
	}
	// Best-effort direct query if hr_salary service isn't mounted on the bus.
	var basic float64
	var raw, hourly, daily string
	err := pool.QueryRow(ctx, `
		SELECT s.basic_salary::double precision, s.salary_structure::text,
		       COALESCE(s.hourly_salary, ''), COALESCE(s.daily_salary, '')
		FROM hr_salary.hr_salary_structures s
		WHERE s.employee_id = $1`, empID).Scan(&basic, &raw, &hourly, &daily)
	if err != nil {
		return hrsalary.SalaryInput{Gender: gender}, false
	}
	sections, err := hrsalary.ParseSalaryStructureJSON(raw)
	if err != nil {
		sections = []hrsalary.SalarySection{}
	}
	return hrsalary.SalaryInput{
		BasicSalary:     basic,
		Gender:          gender,
		SalaryStructure: sections,
		HourlySalary:    hourly,
		DailySalary:     daily,
	}, true
}

func evaluateUserRateFromSalary(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	userID, empID int64,
	gender, userOverride, prefDefault string,
) (effectiveExpr string, basicSalary, hourlyRate float64, rateErr string) {
	effectiveExpr = ResolveHourlyRateExpression(userOverride, prefDefault)
	expHours := resolveExpectedHoursForUser(ctx, app, pool, userID)
	input, hasSalary := loadEmployeeSalaryInput(ctx, app, pool, empID, gender)
	if !hasSalary {
		return effectiveExpr, 0, 0, ""
	}
	eval := hrsalary.EvaluateBestEffort(input)
	basicSalary = eval.BasicSalary
	env := BuildSalaryEvalEnv(eval, input.Gender, expHours)
	rate, err := EvaluateHourlyRateExpr(effectiveExpr, env)
	if err != nil {
		return effectiveExpr, basicSalary, 0, err.Error()
	}
	return effectiveExpr, basicSalary, rate, ""
}

func loadUnpaidLeaveDays(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) float64 {
	if app != nil {
		if fn, ok := app.GetItem[hrleaves.UnpaidLeaveDaysFunc]("hr_leaves", "services", "unpaid_leave_days"); ok && fn != nil {
			if days, err := fn(ctx, userID, time.Time{}, time.Time{}); err == nil {
				return days
			}
		}
	}
	if pool != nil {
		if days, err := hrleaves.ComputeUnpaidLeaveDays(ctx, app, pool, userID, time.Time{}, time.Time{}); err == nil {
			return days
		}
	}
	return 0
}

func resolveExpectedHoursForUser(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) time.Duration {
	if app != nil {
		if fn, ok := app.GetItem[hrholidays.EffectiveScheduleFunc]("hr_holidays", "services", "effective_schedule"); ok && fn != nil {
			if sched, err := fn(ctx, userID); err == nil {
				if exp := scheduleExpectedHours(sched); exp > 0 {
					return exp
				}
			}
		}
	}
	if pool != nil {
		if sched, err := hrholidays.ResolveDay(ctx, pool, userID, time.Now()); err == nil && sched.ExpectedHours > 0 {
			return sched.ExpectedHours
		}
	}
	return 8 * time.Hour
}

func loadUserRateExprAndRate(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) (string, float64, float64, string) {
	var empID int64
	var gender, userOverride string
	_ = pool.QueryRow(ctx, `
		SELECT emp.id, COALESCE(emp.gender, ''), COALESCE(us.hourly_rate_expression, '')
		FROM hr.hr_employees emp
		LEFT JOIN hr_overtime.hr_overtime_user_settings us ON us.user_id = emp.user_id
		WHERE emp.user_id = $1
		ORDER BY emp.id
		LIMIT 1`,
		userID).Scan(&empID, &gender, &userOverride)
	var prefDefault string
	if prefs, err := loadOvertimePreferences(ctx, pool); err == nil {
		prefDefault = prefs.HourlyRateExpression
	}
	return evaluateUserRateFromSalary(ctx, app, pool, userID, empID, gender, userOverride, prefDefault)
}

func loadUserHourlyRate(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) (float64, float64) {
	_, salary, rate, _ := loadUserRateExprAndRate(ctx, app, pool, userID)
	return salary, rate
}

func buildOvertimePayoutSummaryQuery(filterUserID int64) (string, []any) {
	query := `
		SELECT e.user_id,
		       COALESCE(emp.id, 0),
		       COALESCE(NULLIF(u.name,''), u.email, 'User #' || e.user_id::text),
		       COALESCE(emp.gender, ''),
		       COALESCE(us.hourly_rate_expression, ''),
		       COALESCE(SUM(CASE WHEN e.status = 'approved' THEN e.weighted_overtime ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN e.status = 'pending' THEN e.weighted_overtime ELSE 0 END), 0)
		FROM hr_overtime.hr_overtime_entries e
		LEFT JOIN hr.hr_employees emp ON emp.user_id = e.user_id
		LEFT JOIN hr_overtime.hr_overtime_user_settings us ON us.user_id = e.user_id
		LEFT JOIN users.users u ON u.id = e.user_id`
	var args []any
	if filterUserID > 0 {
		query += ` WHERE e.user_id = $1`
		args = append(args, filterUserID)
	}
	query += `
		GROUP BY e.user_id, emp.id, u.name, u.email, emp.gender, us.hourly_rate_expression
		ORDER BY 3 ASC`
	return query, args
}

// LoadOvertimePayoutSummaries aggregates approved and pending overtime payouts
// and unpaid (LWP) leave days per employee.
func LoadOvertimePayoutSummaries(ctx context.Context, app *core.App, pool *pgxpool.Pool, filterUserID int64) ([]EmployeePayoutSummary, float64, float64, error) {
	var prefDefault string
	if prefs, err := loadOvertimePreferences(ctx, pool); err == nil {
		prefDefault = prefs.HourlyRateExpression
	}

	query, args := buildOvertimePayoutSummaryQuery(filterUserID)
	rs, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rs.Close()

	var out []EmployeePayoutSummary
	var totalApproved, totalPending float64
	for rs.Next() {
		var uid, empID, appNanos, pendNanos int64
		var name, gender, userOverride string
		if err := rs.Scan(&uid, &empID, &name, &gender, &userOverride, &appNanos, &pendNanos); err != nil {
			return nil, 0, 0, err
		}
		exprUsed, basicSalary, rate, rateErr := evaluateUserRateFromSalary(ctx, app, pool, uid, empID, gender, userOverride, prefDefault)
		appOT := time.Duration(appNanos)
		pendOT := time.Duration(pendNanos)
		appPay := computePayout(appOT, rate)
		pendPay := computePayout(pendOT, rate)
		totalApproved += appPay
		totalPending += pendPay
		out = append(out, EmployeePayoutSummary{
			UserID:         uid,
			EmployeeID:     empID,
			EmployeeName:   name,
			RateExpression: exprUsed,
			RateError:      rateErr,
			BaseSalary:     basicSalary,
			HourlyRate:     rate,
			ApprovedOT:     appOT,
			ApprovedPayout: appPay,
			PendingOT:      pendOT,
			PendingPayout:  pendPay,
		})
	}
	if err := rs.Err(); err != nil {
		return nil, 0, 0, err
	}
	for i := range out {
		out[i].UnpaidLeaveDays = loadUnpaidLeaveDays(ctx, app, pool, out[i].UserID)
	}
	return out, totalApproved, totalPending, nil
}
