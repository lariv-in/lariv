package lib

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Supported period filter modes persisted in the "environment" cookie.
const (
	PeriodModeAll              = ""
	PeriodModeMonth            = "month"
	PeriodModeCalendarYear     = "calendar_year"
	PeriodModeFinancialYear    = "financial_year"
	PeriodModeCalendarQuarter  = "calendar_quarter"
	PeriodModeFinancialQuarter = "financial_quarter"
)

// PeriodOption represents a selectable value/label pair for period dropdowns.
type PeriodOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// PeriodFilter represents a resolved half-open [Start, End) UTC datetime range
// derived from the "environment" cookie. When Active() is false, Start and End are nil.
type PeriodFilter struct {
	Mode  string
	Value string
	Label string
	Start *time.Time
	End   *time.Time
}

// Active reports whether the period filter restricts records by date.
func (p PeriodFilter) Active() bool {
	return p.Start != nil && p.End != nil
}

// ResolvePeriodFilter resolves `<prefix>_period_mode` and `<prefix>_period_<mode>`
// from e using wall-clock boundaries in loc (defaulting to time.UTC) converted to UTC.
// Missing, empty, or invalid values return PeriodFilter{Mode: PeriodModeAll} (unfiltered).
func (e Environment) ResolvePeriodFilter(prefix string, loc *time.Location) PeriodFilter {
	if loc == nil {
		loc = time.UTC
	}
	modeKey := "period_mode"
	valuePrefix := "period_"
	if prefix != "" {
		modeKey = prefix + "_period_mode"
		valuePrefix = prefix + "_period_"
	}
	mode, ok := e.String(modeKey)
	if !ok {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	mode = strings.TrimSpace(mode)
	if mode == PeriodModeAll {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	raw, ok := e.String(valuePrefix + mode)
	if !ok {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	val := strings.TrimSpace(raw)
	if val == "" {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	switch mode {
	case PeriodModeMonth:
		return resolveMonthPeriod(val, loc)
	case PeriodModeCalendarYear:
		return resolveCalendarYearPeriod(val, loc)
	case PeriodModeFinancialYear:
		return resolveFinancialYearPeriod(val, loc)
	case PeriodModeCalendarQuarter:
		return resolveCalendarQuarterPeriod(val, loc)
	case PeriodModeFinancialQuarter:
		return resolveFinancialQuarterPeriod(val, loc)
	default:
		return PeriodFilter{Mode: PeriodModeAll}
	}
}

func resolveMonthPeriod(val string, loc *time.Location) PeriodFilter {
	parts := strings.Split(val, "-")
	if len(parts) != 2 {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	y, errY := strconv.Atoi(parts[0])
	m, errM := strconv.Atoi(parts[1])
	if errY != nil || errM != nil || !ValidStartYear(y) || m < 1 || m > 12 {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	startLocal := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, loc)
	endLocal := startLocal.AddDate(0, 1, 0)
	startUTC, endUTC := startLocal.UTC(), endLocal.UTC()
	return PeriodFilter{
		Mode:  PeriodModeMonth,
		Value: fmt.Sprintf("%04d-%02d", y, m),
		Label: startLocal.Format("Jan 2006"),
		Start: &startUTC,
		End:   &endUTC,
	}
}

func resolveCalendarYearPeriod(val string, loc *time.Location) PeriodFilter {
	y, err := strconv.Atoi(val)
	if err != nil || !ValidStartYear(y) {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	startLocal := time.Date(y, time.January, 1, 0, 0, 0, 0, loc)
	endLocal := time.Date(y+1, time.January, 1, 0, 0, 0, 0, loc)
	startUTC, endUTC := startLocal.UTC(), endLocal.UTC()
	return PeriodFilter{
		Mode:  PeriodModeCalendarYear,
		Value: strconv.Itoa(y),
		Label: strconv.Itoa(y),
		Start: &startUTC,
		End:   &endUTC,
	}
}

func resolveFinancialYearPeriod(val string, loc *time.Location) PeriodFilter {
	y, err := strconv.Atoi(val)
	if err != nil || !ValidStartYear(y) {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	fy := FiscalYearFromStart(y)
	startLocal := time.Date(y, time.April, 1, 0, 0, 0, 0, loc)
	endLocal := time.Date(y+1, time.April, 1, 0, 0, 0, 0, loc)
	startUTC, endUTC := startLocal.UTC(), endLocal.UTC()
	return PeriodFilter{
		Mode:  PeriodModeFinancialYear,
		Value: strconv.Itoa(y),
		Label: fy.Label,
		Start: &startUTC,
		End:   &endUTC,
	}
}

func resolveCalendarQuarterPeriod(val string, loc *time.Location) PeriodFilter {
	parts := strings.Split(val, "-Q")
	if len(parts) != 2 {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	y, errY := strconv.Atoi(parts[0])
	q, errQ := strconv.Atoi(parts[1])
	if errY != nil || errQ != nil || !ValidStartYear(y) || q < 1 || q > 4 {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	startMonth := time.Month((q-1)*3 + 1)
	startLocal := time.Date(y, startMonth, 1, 0, 0, 0, 0, loc)
	endLocal := startLocal.AddDate(0, 3, 0)
	startUTC, endUTC := startLocal.UTC(), endLocal.UTC()
	return PeriodFilter{
		Mode:  PeriodModeCalendarQuarter,
		Value: fmt.Sprintf("%04d-Q%d", y, q),
		Label: fmt.Sprintf("%d Q%d", y, q),
		Start: &startUTC,
		End:   &endUTC,
	}
}

func resolveFinancialQuarterPeriod(val string, loc *time.Location) PeriodFilter {
	parts := strings.Split(val, "-FQ")
	if len(parts) != 2 {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	y, errY := strconv.Atoi(parts[0])
	q, errQ := strconv.Atoi(parts[1])
	if errY != nil || errQ != nil || !ValidStartYear(y) || q < 1 || q > 4 {
		return PeriodFilter{Mode: PeriodModeAll}
	}
	fy := FiscalYearFromStart(y)
	startLocal := time.Date(y, time.April, 1, 0, 0, 0, 0, loc).AddDate(0, (q-1)*3, 0)
	endLocal := startLocal.AddDate(0, 3, 0)
	startUTC, endUTC := startLocal.UTC(), endLocal.UTC()
	return PeriodFilter{
		Mode:  PeriodModeFinancialQuarter,
		Value: fmt.Sprintf("%04d-FQ%d", y, q),
		Label: fmt.Sprintf("%s Q%d", fy.Label, q),
		Start: &startUTC,
		End:   &endUTC,
	}
}

// CalendarYearOptionsAround returns calendar years from (now.Year()+after) down to (now.Year()-before).
func CalendarYearOptionsAround(now time.Time, before, after int) []PeriodOption {
	cur := now.Year()
	out := make([]PeriodOption, 0, before+after+1)
	for y := cur + after; y >= cur-before; y-- {
		if ValidStartYear(y) {
			s := strconv.Itoa(y)
			out = append(out, PeriodOption{Value: s, Label: s})
		}
	}
	return out
}

// FinancialYearPeriodOptionsAround returns April-March fiscal years from (now+after) down to (now-before).
func FinancialYearPeriodOptionsAround(now time.Time, before, after int) []PeriodOption {
	fys := FiscalYearOptionsAround(now, before, after)
	out := make([]PeriodOption, 0, len(fys))
	for _, fy := range fys {
		out = append(out, PeriodOption{Value: strconv.Itoa(fy.StartYear), Label: fy.Label})
	}
	return out
}

// CalendarQuarterOptionsAround returns calendar quarters newest-first across [now.Year()-yearsBefore, now.Year()+yearsAfter].
func CalendarQuarterOptionsAround(now time.Time, yearsBefore, yearsAfter int) []PeriodOption {
	labels := [4]string{"Jan–Mar", "Apr–Jun", "Jul–Sep", "Oct–Dec"}
	cur := now.Year()
	out := make([]PeriodOption, 0, (yearsBefore+yearsAfter+1)*4)
	for y := cur + yearsAfter; y >= cur-yearsBefore; y-- {
		if !ValidStartYear(y) {
			continue
		}
		for q := 4; q >= 1; q-- {
			out = append(out, PeriodOption{
				Value: fmt.Sprintf("%04d-Q%d", y, q),
				Label: fmt.Sprintf("%d Q%d (%s)", y, q, labels[q-1]),
			})
		}
	}
	return out
}

// FinancialQuarterOptionsAround returns financial quarters newest-first across fiscal years around now.
func FinancialQuarterOptionsAround(now time.Time, yearsBefore, yearsAfter int) []PeriodOption {
	labels := [4]string{"Apr–Jun", "Jul–Sep", "Oct–Dec", "Jan–Mar"}
	fys := FiscalYearOptionsAround(now, yearsBefore, yearsAfter)
	out := make([]PeriodOption, 0, len(fys)*4)
	for _, fy := range fys {
		for q := 4; q >= 1; q-- {
			out = append(out, PeriodOption{
				Value: fmt.Sprintf("%04d-FQ%d", fy.StartYear, q),
				Label: fmt.Sprintf("%s Q%d (%s)", fy.Label, q, labels[q-1]),
			})
		}
	}
	return out
}
