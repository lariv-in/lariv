package lib

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	ns       int64 = 1
	us       int64 = 1_000
	ms       int64 = 1_000_000
	sec      int64 = 1_000_000_000
	minuteNS int64 = 60 * sec
	hour     int64 = 60 * minuteNS
	day      int64 = 24 * hour
	week     int64 = 7 * day
	// month and year match the Rust duration helper: 30 and 365 days.
	month int64 = 30 * day
	year  int64 = 365 * day

	minFrequencyNS int64 = sec
)

type durationUnit struct {
	names []string
	nanos int64
}

// Longest names first so "months" wins over "m".
var durationUnits = []durationUnit{
	{[]string{"nanoseconds", "nanosecond"}, ns},
	{[]string{"microseconds", "microsecond", "µs"}, us},
	{[]string{"us"}, us},
	{[]string{"milliseconds", "millisecond"}, ms},
	{[]string{"ms"}, ms},
	{[]string{"seconds", "second", "secs", "sec"}, sec},
	{[]string{"minutes", "minute", "mins", "min"}, minuteNS},
	{[]string{"hours", "hour", "hrs", "hr"}, hour},
	{[]string{"years", "year", "yrs", "yr"}, year},
	{[]string{"months", "month"}, month},
	{[]string{"weeks", "week", "wks", "wk"}, week},
	{[]string{"days", "day"}, day},
	{[]string{"s"}, sec},
	{[]string{"m"}, minuteNS},
	{[]string{"h"}, hour},
	{[]string{"d"}, day},
	{[]string{"w"}, week},
	{[]string{"ns"}, ns},
}

var formatUnits = []struct {
	singular, plural string
	nanos            int64
}{
	{"year", "years", year},
	{"month", "months", month},
	{"week", "weeks", week},
	{"day", "days", day},
	{"hour", "hours", hour},
	{"minute", "minutes", minuteNS},
	{"second", "seconds", sec},
}

// parseDuration parses a human duration into nanoseconds. The result must be positive.
func parseDuration(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("duration is required")
	}
	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = strings.TrimSpace(strings.TrimPrefix(s, "-"))
	}
	if s == "" {
		return 0, fmt.Errorf("invalid duration")
	}
	s = strings.ReplaceAll(s, ",", " ")
	total := int64(0)
	i := 0
	for i < len(s) {
		for i < len(s) && s[i] <= ' ' {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		for i < len(s) && (s[i] == '.' || (s[i] >= '0' && s[i] <= '9')) {
			i++
		}
		if i == start {
			return 0, fmt.Errorf("invalid duration")
		}
		number, err := strconv.ParseFloat(s[start:i], 64)
		if err != nil {
			return 0, fmt.Errorf("invalid duration")
		}
		for i < len(s) && s[i] <= ' ' {
			i++
		}
		if i >= len(s) {
			return 0, fmt.Errorf("invalid duration")
		}
		unit, consumed, err := matchDurationUnit(s[i:])
		if err != nil {
			return 0, err
		}
		i += consumed
		nanos := int64(math.Round(number * float64(unit)))
		if total > math.MaxInt64-nanos {
			return 0, fmt.Errorf("duration overflow")
		}
		total += nanos
	}
	if negative {
		total = -total
	}
	if total <= 0 {
		return 0, fmt.Errorf("duration must be positive")
	}
	return total, nil
}

// matchDurationUnit requires a non-letter boundary after the matched unit name
// (treating 'µ' as a letter) so short aliases like "m" do not match "months".
func matchDurationUnit(s string) (int64, int, error) {
	lower := strings.ToLower(s)
	for _, unit := range durationUnits {
		for _, name := range unit.names {
			if !strings.HasPrefix(lower, name) {
				continue
			}
			if len(lower) == len(name) {
				return unit.nanos, len(name), nil
			}
			r, _ := utf8.DecodeRuneInString(lower[len(name):])
			if !unicode.IsLetter(r) && r != 'µ' {
				return unit.nanos, len(name), nil
			}
		}
	}
	return 0, 0, fmt.Errorf("invalid duration")
}

func formatDuration(nanos int64) string {
	if nanos <= 0 {
		return ""
	}
	rem := nanos
	parts := make([]string, 0, 4)
	for _, unit := range formatUnits {
		if rem < unit.nanos {
			continue
		}
		count := rem / unit.nanos
		rem %= unit.nanos
		label := unit.plural
		if count == 1 {
			label = unit.singular
		}
		parts = append(parts, fmt.Sprintf("%d %s", count, label))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%dns", nanos)
	}
	return strings.Join(parts, " ")
}

func addFrequency(at time.Time, frequencyNS int64) (time.Time, bool) {
	if frequencyNS <= 0 {
		return time.Time{}, false
	}
	next := at.Add(time.Duration(frequencyNS))
	if next.IsZero() {
		return time.Time{}, false
	}
	return next, true
}

func isDue(lastAdded time.Time, frequencyNS int64, now time.Time) bool {
	next, ok := addFrequency(lastAdded, frequencyNS)
	return ok && !next.After(now)
}

func timeUntilDue(due, now time.Time) string {
	delta := due.Sub(now)
	if delta > 0 {
		return "Due in " + formatDuration(delta.Nanoseconds())
	}
	if delta < 0 {
		overdue := formatDuration((-delta).Nanoseconds())
		if overdue == "" {
			return "Overdue"
		}
		return "Overdue by " + overdue
	}
	return "Due now"
}
