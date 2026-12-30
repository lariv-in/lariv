package lib

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	"github.com/lariv-in/lariv/plugins/hr_overtime/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func formatLeaveFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func employeeOverview(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	emp, ok := loadEmployeeForOvertime(app, w, r)
	if !ok {
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var balances []hrleaves.LeaveBalanceSummary
	if fn, ok := app.GetItem[hrleaves.LeaveBalancesFunc]("hr_leaves", "services", "leave_balances"); ok && fn != nil {
		balances, _ = fn(ctx, emp.UserID)
	} else {
		balances, _ = hrleaves.LoadLeaveBalances(ctx, pool, emp.UserID)
	}
	var leaveRows []fragments.LeaveSummaryRow
	for _, b := range balances {
		payType := "Paid"
		if !b.IsPaid {
			payType = "Unpaid (LWP)"
		}
		leaveRows = append(leaveRows, fragments.LeaveSummaryRow{
			LeaveType: b.Name,
			PayType:   payType,
			Earned:    formatLeaveFloat(b.Earned),
			Used:      formatLeaveFloat(b.Used),
			Balance:   formatLeaveFloat(b.Balance),
		})
	}
	unpaidDays := loadUnpaidLeaveDays(ctx, app, pool, emp.UserID)

	var approvedNanos, pendingNanos, undertimeNanos int64
	_ = pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN status = 'approved' THEN weighted_overtime ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'pending' THEN weighted_overtime ELSE 0 END), 0),
			COALESCE(SUM(undertime_duration), 0)
		FROM hr_overtime.hr_overtime_entries
		WHERE user_id = $1`, emp.UserID).Scan(&approvedNanos, &pendingNanos, &undertimeNanos)

	basis, _, hourlyRate := loadUserSalaryBasisAndRate(ctx, app, pool, emp.UserID)
	approvedOT := time.Duration(approvedNanos)
	pendingOT := time.Duration(pendingNanos)
	rateStr := "Not set"
	if hourlyRate > 0 {
		rateStr = strconv.FormatFloat(hourlyRate, 'f', 2, 64)
	}

	_, isSuper := actorInfo(app, r)
	canMutate := isSuper || hr.Allowed(app, AllowMutate, func() string {
		if a, ok := hr.CurrentActor(app, ctx); ok {
			return a.Role
		}
		return ""
	}())
	toggleHref := ""
	toggleLabel := ""
	if canMutate {
		nextBasis := ToggleSalaryBasis(basis)
		toggleLabel = "Switch to " + SalaryBasisLabel(nextBasis)
		toggleHref = webcomponents.AppendQuery(path(app, "employee_salary_basis", emp.ID), "salary_basis", nextBasis)
		toggleHref = webcomponents.AppendQuery(toggleHref, "next", path(app, "employee_overview", emp.ID))
	}

	empName := emp.DisplayName()
	if empName == "" {
		empName = fmt.Sprintf("Employee #%d", emp.ID)
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   empName + " - Overview",
		Sidebar: hr.EmployeeMenu(app, ctx, emp.ID, emp.DisplayName(), "overview"),
		Main: fragments.EmployeeOverview(fragments.EmployeeOverviewView{
			Title:            "Overview",
			EmployeeName:     empName,
			Leaves:           leaveRows,
			CountedOvertime:  formatSignedDuration(approvedOT),
			IgnoredOvertime:  fmt.Sprintf("%s pending / %s undertime", formatSignedDuration(pendingOT), formatSignedDuration(time.Duration(undertimeNanos))),
			SalaryBasisLabel: SalaryBasisLabel(basis),
			ToggleBasisLabel: toggleLabel,
			ToggleBasisHref:  toggleHref,
			HourlyOTRate:     rateStr,
			ApprovedPayout:   strconv.FormatFloat(computePayout(approvedOT, hourlyRate), 'f', 2, 64),
			PendingPayout:    strconv.FormatFloat(computePayout(pendingOT, hourlyRate), 'f', 2, 64),
			UnpaidLeaveDays:  formatLeaveFloat(unpaidDays),
		}),
	})
}

func formatSignedDuration(d time.Duration) string {
	if d == 0 {
		return "0m"
	}
	sign := ""
	if d < 0 {
		sign = "-"
		d = -d
	}
	totalMins := int64(d.Minutes())
	hours := totalMins / 60
	mins := totalMins % 60
	if hours > 0 && mins > 0 {
		return fmt.Sprintf("%s%dh %dm", sign, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%s%dh", sign, hours)
	}
	return fmt.Sprintf("%s%dm", sign, mins)
}
