package lib

import (
	"fmt"
	"time"
)

const (
	// MinFiscalStartYear bounds the minimum accepted fiscal year start year to
	// prevent out-of-range time calculations from untrusted cookies or queries.
	MinFiscalStartYear = 1900
	// MaxFiscalStartYear bounds the maximum accepted fiscal year start year.
	MaxFiscalStartYear = 2200
)

// FiscalYear represents an April 1 - March 31 accounting fiscal year.
type FiscalYear struct {
	StartYear int    // Calendar year of April 1 (e.g. 2025 for FY 2025-26).
	Code      string // Short code formatted as "YY-YY" (e.g. "25-26").
	Label     string // Display label formatted as "FY YYYY-YY" (e.g. "FY 2025-26").
}

// ValidStartYear reports whether year is within the supported fiscal year bounds.
func ValidStartYear(year int) bool {
	return year >= MinFiscalStartYear && year <= MaxFiscalStartYear
}

// FiscalYearFromStart builds a FiscalYear for startYear, clamping invalid years
// to the current fiscal year.
func FiscalYearFromStart(startYear int) FiscalYear {
	if !ValidStartYear(startYear) {
		return FiscalYearForTime(time.Now().UTC())
	}
	y0 := startYear % 100
	y1 := (startYear + 1) % 100
	return FiscalYear{
		StartYear: startYear,
		Code:      fmt.Sprintf("%02d-%02d", y0, y1),
		Label:     fmt.Sprintf("FY %d-%02d", startYear, y1),
	}
}

// FiscalYearForTime returns the fiscal year containing t (Apr-Mar).
func FiscalYearForTime(t time.Time) FiscalYear {
	utc := t.UTC()
	year := utc.Year()
	if utc.Month() < time.April {
		year--
	}
	if !ValidStartYear(year) {
		year = time.Now().UTC().Year()
		if time.Now().UTC().Month() < time.April {
			year--
		}
	}
	return FiscalYearFromStart(year)
}

// DatetimeRange returns the half-open [start, end) UTC range for fy.
func (fy FiscalYear) DatetimeRange() (time.Time, time.Time) {
	y := fy.StartYear
	if !ValidStartYear(y) {
		y = FiscalYearForTime(time.Now().UTC()).StartYear
	}
	start := time.Date(y, time.April, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(y+1, time.April, 1, 0, 0, 0, 0, time.UTC)
	return start, end
}

// FiscalYearOptionsAround returns fiscal years from (now + after) down to (now - before).
func FiscalYearOptionsAround(now time.Time, before, after int) []FiscalYear {
	cur := FiscalYearForTime(now).StartYear
	out := make([]FiscalYear, 0, before+after+1)
	for y := cur + after; y >= cur-before; y-- {
		if ValidStartYear(y) {
			out = append(out, FiscalYearFromStart(y))
		}
	}
	return out
}
