package lib

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
)

const standardWorkingDaysPerMonth = 26.0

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

func computePayout(weightedOT time.Duration, hourlyRate float64) float64 {
	if weightedOT <= 0 || hourlyRate <= 0 {
		return 0
	}
	return weightedOT.Hours() * hourlyRate
}

// FormatINR formats a rupee amount with standard Indian grouping and 2 decimals (e.g. ₹17,160.10).
func FormatINR(v float64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	rounded := math.Round(v*100) / 100
	intPart := int64(rounded)
	frac := int64(math.Round((rounded - float64(intPart)) * 100))
	if frac == 100 {
		intPart++
		frac = 0
	}
	s := strconv.FormatInt(intPart, 10)
	if len(s) > 3 {
		last3 := s[len(s)-3:]
		rest := s[:len(s)-3]
		var groups []string
		for len(rest) > 2 {
			groups = append([]string{rest[len(rest)-2:]}, groups...)
			rest = rest[:len(rest)-2]
		}
		if len(rest) > 0 {
			groups = append([]string{rest}, groups...)
		}
		s = strings.Join(groups, ",") + "," + last3
	}
	prefix := "₹"
	if neg {
		prefix = "-₹"
	}
	return fmt.Sprintf("%s%s.%02d", prefix, s, frac)
}

// EmployeePayoutSummary holds aggregated overtime hours, INR payout totals, and
// unpaid (LWP) leave days for a single employee.
type EmployeePayoutSummary struct {
	UserID          int64
	EmployeeName    string
	BaseSalary      float64
	HourlyRate      float64
	ApprovedOT      time.Duration
	ApprovedPayout  float64
	PendingOT       time.Duration
	PendingPayout   float64
	UnpaidLeaveDays float64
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

func loadUserHourlyRate(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) (float64, float64) {
	var baseStr, hourlyStr *string
	_ = pool.QueryRow(ctx,
		`SELECT base_salary::text, hourly_wage::text FROM hr.hr_employees WHERE user_id = $1 ORDER BY id LIMIT 1`,
		userID).Scan(&baseStr, &hourlyStr)
	expHours := resolveExpectedHoursForUser(ctx, app, pool, userID)
	return ComputeHourlyRateFromBase(baseStr, hourlyStr, expHours)
}

func buildOvertimePayoutSummaryQuery(filterUserID int64) (string, []any) {
	query := `
		SELECT e.user_id,
		       COALESCE(NULLIF(u.name,''), u.email, 'User #' || e.user_id::text),
		       emp.base_salary::text,
		       emp.hourly_wage::text,
		       COALESCE(SUM(CASE WHEN e.status = 'approved' THEN e.weighted_overtime ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN e.status = 'pending' THEN e.weighted_overtime ELSE 0 END), 0)
		FROM hr_overtime.hr_overtime_entries e
		LEFT JOIN hr.hr_employees emp ON emp.user_id = e.user_id
		LEFT JOIN users.users u ON u.id = e.user_id`
	var args []any
	if filterUserID > 0 {
		query += ` WHERE e.user_id = $1`
		args = append(args, filterUserID)
	}
	query += `
		GROUP BY e.user_id, u.name, u.email, emp.base_salary, emp.hourly_wage
		ORDER BY 2 ASC`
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
		var uid, appNanos, pendNanos int64
		var name string
		var baseStr, hourlyStr *string
		if err := rs.Scan(&uid, &name, &baseStr, &hourlyStr, &appNanos, &pendNanos); err != nil {
			return nil, 0, 0, err
		}
		expHours := resolveExpectedHoursForUser(ctx, app, pool, uid)
		base, rate := ComputeHourlyRateFromBase(baseStr, hourlyStr, expHours)
		appOT := time.Duration(appNanos)
		pendOT := time.Duration(pendNanos)
		appPay := computePayout(appOT, rate)
		pendPay := computePayout(pendOT, rate)
		totalApproved += appPay
		totalPending += pendPay
		out = append(out, EmployeePayoutSummary{
			UserID:         uid,
			EmployeeName:   name,
			BaseSalary:     base,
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
