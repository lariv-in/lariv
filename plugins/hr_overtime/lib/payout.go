package lib

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
)

const standardWorkingDaysPerMonth = 26.0

const (
	// SalaryBasisBase uses hr_employees.base_salary for overtime rate calculation.
	SalaryBasisBase = "base_salary"
	// SalaryBasisNetBeforeTax uses hr_employees.net_monthly_salary_before_tax for overtime rate calculation.
	SalaryBasisNetBeforeTax = "net_monthly_salary_before_tax"
)

// NormalizeSalaryBasis returns a valid salary basis, defaulting to SalaryBasisBase.
func NormalizeSalaryBasis(basis string) string {
	if strings.TrimSpace(basis) == SalaryBasisNetBeforeTax {
		return SalaryBasisNetBeforeTax
	}
	return SalaryBasisBase
}

// ParseSalaryBasis validates an explicit salary basis string.
func ParseSalaryBasis(raw string) (string, error) {
	switch strings.TrimSpace(raw) {
	case SalaryBasisBase:
		return SalaryBasisBase, nil
	case SalaryBasisNetBeforeTax:
		return SalaryBasisNetBeforeTax, nil
	default:
		return "", fmt.Errorf("invalid salary_basis %q (must be %q or %q)", raw, SalaryBasisBase, SalaryBasisNetBeforeTax)
	}
}

// ToggleSalaryBasis returns the alternate salary basis value.
func ToggleSalaryBasis(basis string) string {
	if NormalizeSalaryBasis(basis) == SalaryBasisNetBeforeTax {
		return SalaryBasisBase
	}
	return SalaryBasisNetBeforeTax
}

// SalaryBasisLabel returns a human-readable label for a salary basis.
func SalaryBasisLabel(basis string) string {
	if NormalizeSalaryBasis(basis) == SalaryBasisNetBeforeTax {
		return "Net Monthly Salary Before Tax"
	}
	return "Base Salary"
}

// SalaryBasisShortLabel returns a compact label suitable for table cells.
func SalaryBasisShortLabel(basis string) string {
	if NormalizeSalaryBasis(basis) == SalaryBasisNetBeforeTax {
		return "Net Before Tax"
	}
	return "Base Salary"
}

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

// ComputeHourlyRateForBasis selects either baseSalary or netSalary according to basis
// and derives the hourly overtime rate (falling back to hourlyWage if the chosen salary is unset).
func ComputeHourlyRateForBasis(basis string, baseSalary, netSalary, hourlyWage *string, expectedHours time.Duration) (float64, float64) {
	selected := baseSalary
	if NormalizeSalaryBasis(basis) == SalaryBasisNetBeforeTax {
		selected = netSalary
	}
	return ComputeHourlyRateFromBase(selected, hourlyWage, expectedHours)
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
	SalaryBasis     string
	BaseSalary      float64
	HourlyRate      float64
	ApprovedOT      time.Duration
	ApprovedPayout  float64
	PendingOT       time.Duration
	PendingPayout   float64
	UnpaidLeaveDays float64
}

func loadUserSalaryBasis(ctx context.Context, pool *pgxpool.Pool, userID int64) (string, error) {
	var basis string
	err := pool.QueryRow(ctx,
		`SELECT salary_basis FROM hr_overtime.hr_overtime_user_settings WHERE user_id = $1`,
		userID).Scan(&basis)
	if errors.Is(err, pgx.ErrNoRows) {
		return SalaryBasisBase, nil
	}
	if err != nil {
		return SalaryBasisBase, err
	}
	return NormalizeSalaryBasis(basis), nil
}

func saveUserSalaryBasis(ctx context.Context, pool *pgxpool.Pool, userID int64, basis string) error {
	norm, err := ParseSalaryBasis(basis)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO hr_overtime.hr_overtime_user_settings (user_id, salary_basis, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id) DO UPDATE
		SET salary_basis = EXCLUDED.salary_basis, updated_at = now()`,
		userID, norm)
	return err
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

func loadUserSalaryBasisAndRate(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) (string, float64, float64) {
	var baseStr, netStr, hourlyStr *string
	basis := SalaryBasisBase
	_ = pool.QueryRow(ctx, `
		SELECT emp.base_salary::text,
		       emp.net_monthly_salary_before_tax::text,
		       emp.hourly_wage::text,
		       COALESCE(us.salary_basis, 'base_salary')
		FROM hr.hr_employees emp
		LEFT JOIN hr_overtime.hr_overtime_user_settings us ON us.user_id = emp.user_id
		WHERE emp.user_id = $1
		ORDER BY emp.id
		LIMIT 1`,
		userID).Scan(&baseStr, &netStr, &hourlyStr, &basis)
	basis = NormalizeSalaryBasis(basis)
	expHours := resolveExpectedHoursForUser(ctx, app, pool, userID)
	salary, rate := ComputeHourlyRateForBasis(basis, baseStr, netStr, hourlyStr, expHours)
	return basis, salary, rate
}

func loadUserHourlyRate(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) (float64, float64) {
	_, salary, rate := loadUserSalaryBasisAndRate(ctx, app, pool, userID)
	return salary, rate
}

func buildOvertimePayoutSummaryQuery(filterUserID int64) (string, []any) {
	query := `
		SELECT e.user_id,
		       COALESCE(emp.id, 0),
		       COALESCE(NULLIF(u.name,''), u.email, 'User #' || e.user_id::text),
		       emp.base_salary::text,
		       emp.net_monthly_salary_before_tax::text,
		       emp.hourly_wage::text,
		       COALESCE(us.salary_basis, 'base_salary'),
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
		GROUP BY e.user_id, emp.id, u.name, u.email, emp.base_salary, emp.net_monthly_salary_before_tax, emp.hourly_wage, us.salary_basis
		ORDER BY 3 ASC`
	return query, args
}

// LoadOvertimePayoutSummaries aggregates approved and pending overtime payouts
// and unpaid (LWP) leave days per employee.
func LoadOvertimePayoutSummaries(ctx context.Context, app *core.App, pool *pgxpool.Pool, filterUserID int64) ([]EmployeePayoutSummary, float64, float64, error) {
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
		var name, basis string
		var baseStr, netStr, hourlyStr *string
		if err := rs.Scan(&uid, &empID, &name, &baseStr, &netStr, &hourlyStr, &basis, &appNanos, &pendNanos); err != nil {
			return nil, 0, 0, err
		}
		basis = NormalizeSalaryBasis(basis)
		expHours := resolveExpectedHoursForUser(ctx, app, pool, uid)
		selectedSalary, rate := ComputeHourlyRateForBasis(basis, baseStr, netStr, hourlyStr, expHours)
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
			SalaryBasis:    basis,
			BaseSalary:     selectedSalary,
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
