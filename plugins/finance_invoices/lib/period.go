package lib

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const invoicePeriodEnvPrefix = "finance_invoices"

func resolveInvoicePeriod(ctx context.Context, app *core.App) (financecommon.Environment, financecommon.PeriodFilter) {
	env := financecommon.EnvironmentFromContext(ctx)
	return env, env.ResolvePeriodFilter(invoicePeriodEnvPrefix, usersLib.Location(app, ctx))
}

func buildPeriodFilterView(env financecommon.Environment, pf financecommon.PeriodFilter, now time.Time) fragments.PeriodFilterView {
	get := func(suffix string) string {
		v, _ := env.String(invoicePeriodEnvPrefix + "_period_" + suffix)
		return strings.TrimSpace(v)
	}
	return fragments.PeriodFilterView{
		Prefix:                invoicePeriodEnvPrefix,
		Mode:                  pf.Mode,
		ActiveLabel:           pf.Label,
		Month:                 get(financecommon.PeriodModeMonth),
		CalendarYear:          get(financecommon.PeriodModeCalendarYear),
		FinancialYear:         get(financecommon.PeriodModeFinancialYear),
		CalendarQuarter:       get(financecommon.PeriodModeCalendarQuarter),
		FinancialQuarter:      get(financecommon.PeriodModeFinancialQuarter),
		CalendarYearsJSON:     marshalPeriodOptions(financecommon.CalendarYearOptionsAround(now, 10, 2)),
		FinancialYearsJSON:    marshalPeriodOptions(financecommon.FinancialYearPeriodOptionsAround(now, 10, 2)),
		CalendarQuartersJSON:  marshalPeriodOptions(financecommon.CalendarQuarterOptionsAround(now, 5, 1)),
		FinancialQuartersJSON: marshalPeriodOptions(financecommon.FinancialQuarterOptionsAround(now, 5, 1)),
	}
}

func marshalPeriodOptions(opts []financecommon.PeriodOption) string {
	b, err := json.Marshal(opts)
	if err != nil {
		return "[]"
	}
	return string(b)
}
