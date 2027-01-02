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
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	"github.com/lariv-in/lariv/plugins/hr_overtime/lib/fragments"
)

func formatLeaveFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func loadEmployeeLeaveRows(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) []fragments.LeaveSummaryRow {
	var balances []hrleaves.LeaveBalanceSummary
	if fn, ok := app.GetItem[hrleaves.LeaveBalancesFunc]("hr_leaves", "services", "leave_balances"); ok && fn != nil {
		balances, _ = fn(ctx, userID)
	} else {
		balances, _ = hrleaves.LoadLeaveBalances(ctx, pool, userID)
	}
	leaveRows := make([]fragments.LeaveSummaryRow, 0, len(balances))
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
	return leaveRows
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
