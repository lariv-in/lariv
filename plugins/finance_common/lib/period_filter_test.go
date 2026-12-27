package lib

import (
	"context"
	"testing"
	"time"
)

func TestEnvironmentContextRoundTrip(t *testing.T) {
	if got := EnvironmentFromContext(context.Background()); len(got.Values) != 0 {
		t.Fatalf("empty context should return empty env, got %+v", got)
	}
	env := Environment{Values: map[string]any{"finance_invoices_period_mode": "calendar_year"}}
	ctx := WithEnvironment(context.Background(), env)
	got := EnvironmentFromContext(ctx)
	if v, ok := got.String("finance_invoices_period_mode"); !ok || v != "calendar_year" {
		t.Fatalf("got (%q, %v), want (calendar_year, true)", v, ok)
	}
}

func TestResolvePeriodFilterAllModes(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)

	t.Run("missing and empty default to all time", func(t *testing.T) {
		for _, values := range []map[string]any{
			{},
			{"inv_period_mode": ""},
			{"inv_period_mode": "unknown", "inv_period_unknown": "2026"},
			{"inv_period_mode": "month"},
			{"inv_period_mode": "month", "inv_period_month": "2026-13"},
			{"inv_period_mode": "calendar_year", "inv_period_calendar_year": "1899"},
			{"inv_period_mode": "financial_year", "inv_period_financial_year": "bad"},
			{"inv_period_mode": "calendar_quarter", "inv_period_calendar_quarter": "2026-Q5"},
			{"inv_period_mode": "financial_quarter", "inv_period_financial_quarter": "2025-Q1"},
		} {
			pf := (Environment{Values: values}).ResolvePeriodFilter("inv", time.UTC)
			if pf.Active() || pf.Mode != PeriodModeAll {
				t.Fatalf("values=%v got %+v, want inactive All", values, pf)
			}
		}
	})

	cases := []struct {
		name      string
		values    map[string]any
		loc       *time.Location
		wantMode  string
		wantVal   string
		wantLabel string
		wantStart time.Time
		wantEnd   time.Time
	}{
		{
			name:      "month UTC leap february",
			values:    map[string]any{"inv_period_mode": "month", "inv_period_month": "2024-02"},
			loc:       time.UTC,
			wantMode:  PeriodModeMonth,
			wantVal:   "2024-02",
			wantLabel: "Feb 2024",
			wantStart: time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:      "month IST midnight boundary",
			values:    map[string]any{"inv_period_mode": "month", "inv_period_month": "2026-04"},
			loc:       ist,
			wantMode:  PeriodModeMonth,
			wantVal:   "2026-04",
			wantLabel: "Apr 2026",
			wantStart: time.Date(2026, time.March, 31, 18, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, time.April, 30, 18, 30, 0, 0, time.UTC),
		},
		{
			name:      "calendar year UTC",
			values:    map[string]any{"inv_period_mode": "calendar_year", "inv_period_calendar_year": "2026"},
			loc:       time.UTC,
			wantMode:  PeriodModeCalendarYear,
			wantVal:   "2026",
			wantLabel: "2026",
			wantStart: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:      "financial year IST",
			values:    map[string]any{"inv_period_mode": "financial_year", "inv_period_financial_year": "2025"},
			loc:       ist,
			wantMode:  PeriodModeFinancialYear,
			wantVal:   "2025",
			wantLabel: "FY 2025-26",
			wantStart: time.Date(2025, time.March, 31, 18, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, time.March, 31, 18, 30, 0, 0, time.UTC),
		},
		{
			name:      "calendar quarter Q4",
			values:    map[string]any{"inv_period_mode": "calendar_quarter", "inv_period_calendar_quarter": "2026-Q4"},
			loc:       time.UTC,
			wantMode:  PeriodModeCalendarQuarter,
			wantVal:   "2026-Q4",
			wantLabel: "2026 Q4",
			wantStart: time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:      "financial quarter Q1",
			values:    map[string]any{"inv_period_mode": "financial_quarter", "inv_period_financial_quarter": "2025-FQ1"},
			loc:       time.UTC,
			wantMode:  PeriodModeFinancialQuarter,
			wantVal:   "2025-FQ1",
			wantLabel: "FY 2025-26 Q1",
			wantStart: time.Date(2025, time.April, 1, 0, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2025, time.July, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:      "financial quarter Q4 rollover",
			values:    map[string]any{"inv_period_mode": "financial_quarter", "inv_period_financial_quarter": "2025-FQ4"},
			loc:       time.UTC,
			wantMode:  PeriodModeFinancialQuarter,
			wantVal:   "2025-FQ4",
			wantLabel: "FY 2025-26 Q4",
			wantStart: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pf := (Environment{Values: tc.values}).ResolvePeriodFilter("inv", tc.loc)
			if !pf.Active() {
				t.Fatalf("expected active filter, got %+v", pf)
			}
			if pf.Mode != tc.wantMode || pf.Value != tc.wantVal || pf.Label != tc.wantLabel {
				t.Fatalf("got (%q, %q, %q), want (%q, %q, %q)", pf.Mode, pf.Value, pf.Label, tc.wantMode, tc.wantVal, tc.wantLabel)
			}
			if !pf.Start.Equal(tc.wantStart) || !pf.End.Equal(tc.wantEnd) {
				t.Fatalf("range = [%v, %v), want [%v, %v)", pf.Start, pf.End, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

func TestPeriodOptionBuildersRoundTrip(t *testing.T) {
	now := time.Date(2026, time.December, 27, 12, 0, 0, 0, time.UTC)

	cys := CalendarYearOptionsAround(now, 2, 1)
	if len(cys) != 4 || cys[0].Value != "2027" || cys[3].Value != "2024" {
		t.Fatalf("unexpected calendar year options: %+v", cys)
	}
	fys := FinancialYearPeriodOptionsAround(now, 2, 1)
	if len(fys) != 4 || fys[0].Value != "2027" || fys[0].Label != "FY 2027-28" || fys[3].Value != "2024" {
		t.Fatalf("unexpected financial year options: %+v", fys)
	}
	cqs := CalendarQuarterOptionsAround(now, 1, 0)
	if len(cqs) != 8 || cqs[0].Value != "2026-Q4" || cqs[7].Value != "2025-Q1" {
		t.Fatalf("unexpected calendar quarter options: %+v", cqs)
	}
	fqs := FinancialQuarterOptionsAround(now, 1, 0)
	if len(fqs) != 8 || fqs[0].Value != "2026-FQ4" || fqs[7].Value != "2025-FQ1" {
		t.Fatalf("unexpected financial quarter options: %+v", fqs)
	}

	for _, opt := range cqs {
		pf := (Environment{Values: map[string]any{"p_period_mode": PeriodModeCalendarQuarter, "p_period_calendar_quarter": opt.Value}}).ResolvePeriodFilter("p", time.UTC)
		if !pf.Active() {
			t.Fatalf("calendar quarter option %+v failed to resolve", opt)
		}
	}
	for _, opt := range fqs {
		pf := (Environment{Values: map[string]any{"p_period_mode": PeriodModeFinancialQuarter, "p_period_financial_quarter": opt.Value}}).ResolvePeriodFilter("p", time.UTC)
		if !pf.Active() {
			t.Fatalf("financial quarter option %+v failed to resolve", opt)
		}
	}
}
