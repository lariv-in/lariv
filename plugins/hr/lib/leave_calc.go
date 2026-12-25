package lib

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultLeaveTimezone is the fallback IANA timezone for newly seeded hr_leave_calc_preferences rows.
const DefaultLeaveTimezone = "Asia/Kolkata"

// ScheduleKind selects monthly or yearly leave evaluation cadence.
type ScheduleKind int

const (
	// ScheduleKindMonthly evaluates once per calendar month.
	ScheduleKindMonthly ScheduleKind = iota
	// ScheduleKindYearly evaluates once per calendar year.
	ScheduleKindYearly
)

// DaySpec represents either a specific day of month (1..31) or "last".
type DaySpec struct {
	IsLast bool
	Day    uint8
}

// LeaveSchedule configures when casual or sick leave is evaluated.
type LeaveSchedule struct {
	Kind  ScheduleKind
	Month uint8
	Day   DaySpec
}

// LeaveTypeCalc holds the active calculation parameters for one leave type.
type LeaveTypeCalc struct {
	LeaveType           string
	ConsecutiveRequired int64
	LeaveAllocated      int64
	Schedule            *LeaveSchedule
	Timezone            string
}

// IsActive reports whether both ConsecutiveRequired and LeaveAllocated are positive.
func (c LeaveTypeCalc) IsActive() bool {
	return c.ConsecutiveRequired > 0 && c.LeaveAllocated > 0
}

// CivilDate is a timezone-independent calendar date (YYYY-MM-DD).
type CivilDate struct {
	Year  int
	Month time.Month
	Day   int
}

// NewCivilDate constructs a validated CivilDate, returning false for impossible calendar dates.
func NewCivilDate(year int, month time.Month, day int) (CivilDate, bool) {
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return CivilDate{}, false
	}
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || t.Month() != month || t.Day() != day {
		return CivilDate{}, false
	}
	return CivilDate{Year: year, Month: month, Day: day}, true
}

func civilDateFromTime(t time.Time) CivilDate {
	return CivilDate{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// TimeUTC returns midnight UTC on d.
func (d CivilDate) TimeUTC() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// AddDays returns the calendar date n days after d (or before if n is negative).
func (d CivilDate) AddDays(n int) CivilDate {
	return civilDateFromTime(d.TimeUTC().AddDate(0, 0, n))
}

// Weekday returns the day of the week for d.
func (d CivilDate) Weekday() time.Weekday {
	return d.TimeUTC().Weekday()
}

// Before reports whether d precedes other chronologically.
func (d CivilDate) Before(other CivilDate) bool {
	if d.Year != other.Year {
		return d.Year < other.Year
	}
	if d.Month != other.Month {
		return d.Month < other.Month
	}
	return d.Day < other.Day
}

// After reports whether d follows other chronologically.
func (d CivilDate) After(other CivilDate) bool {
	return other.Before(d)
}

// String formats d as YYYY-MM-DD.
func (d CivilDate) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// LeaveCalcPreferencesInput holds raw form values for all three leave types.
type LeaveCalcPreferencesInput struct {
	Timezone                     string
	CasualLeaveAllocated         string
	CasualScheduleKind           string
	CasualMonth                  string
	CasualDay                    string
	SickLeaveAllocated           string
	SickScheduleKind             string
	SickMonth                    string
	SickDay                      string
	PrivilegeConsecutiveRequired string
	PrivilegeLeaveAllocated      string
}

func leaveTypeLabel(leaveType string) string {
	switch leaveType {
	case LeaveCasual:
		return "Casual"
	case LeaveSick:
		return "Sick"
	case LeavePrivilege:
		return "Privilege"
	default:
		return leaveType
	}
}

func parseLeaveAllocated(raw, label string) (int64, error) {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: leave allocated must be a whole number", label)
	}
	if v < 0 {
		return 0, fmt.Errorf("%s: leave allocated must be at least 0", label)
	}
	return v, nil
}

// TimezoneIsValid reports whether tz is a non-empty valid IANA timezone name.
func TimezoneIsValid(tz string) bool {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}

func loadLocation(tz string) (*time.Location, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return nil, errors.New("empty timezone")
	}
	return time.LoadLocation(tz)
}

// ParseScheduleKind parses "monthly" or "yearly" into a ScheduleKind.
func ParseScheduleKind(raw string) (ScheduleKind, error) {
	switch strings.TrimSpace(raw) {
	case ScheduleMonthly:
		return ScheduleKindMonthly, nil
	case ScheduleYearly:
		return ScheduleKindYearly, nil
	default:
		return 0, fmt.Errorf("unknown schedule %q", strings.TrimSpace(raw))
	}
}

// ParseDaySpec parses "last" (case-insensitive) or a day number in 1..31.
func ParseDaySpec(raw string) (DaySpec, error) {
	s := strings.TrimSpace(raw)
	if strings.EqualFold(s, DayLast) {
		return DaySpec{IsLast: true}, nil
	}
	day, err := strconv.ParseUint(s, 10, 8)
	if err != nil || day < 1 || day > 31 {
		return DaySpec{}, fmt.Errorf("day must be 1–31 or %s", DayLast)
	}
	return DaySpec{Day: uint8(day)}, nil
}

// ParseMonth parses a month number in 1..12.
func ParseMonth(raw string) (uint8, error) {
	month, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 8)
	if err != nil || month < 1 || month > 12 {
		return 0, errors.New("month must be 1–12")
	}
	return uint8(month), nil
}

// ValidateSchedule rejects dates that never occur, such as 31 February. 29 February is allowed.
func ValidateSchedule(schedule LeaveSchedule) error {
	if schedule.Day.IsLast {
		return nil
	}
	switch schedule.Kind {
	case ScheduleKindMonthly:
		if schedule.Day.Day < 1 || schedule.Day.Day > 31 {
			return fmt.Errorf("day must be 1–31 or %s", DayLast)
		}
		return nil
	case ScheduleKindYearly:
		if schedule.Month < 1 || schedule.Month > 12 {
			return errors.New("month must be 1–12")
		}
		if _, ok := NewCivilDate(2024, time.Month(schedule.Month), int(schedule.Day.Day)); !ok {
			return fmt.Errorf("day %d is not a day of month %d", schedule.Day.Day, schedule.Month)
		}
		return nil
	default:
		return errors.New("unknown schedule kind")
	}
}

// DuePeriod returns the period key when today's local date is on or after this period's scheduled day.
//
// A monthly day of 31 is not due in shorter months. Yearly Last is 31 December.
// An earlier period that was never run is not backfilled; its unused attendance
// stays available for the next run.
func DuePeriod(schedule LeaveSchedule, today CivilDate) (string, bool) {
	switch schedule.Kind {
	case ScheduleKindMonthly:
		scheduled, ok := scheduledDay(today.Year, today.Month, schedule.Day)
		if !ok {
			return "", false
		}
		if !today.Before(scheduled) {
			return fmt.Sprintf("monthly:%04d-%02d", today.Year, int(today.Month)), true
		}
		return "", false
	case ScheduleKindYearly:
		var scheduled CivilDate
		var ok bool
		if schedule.Day.IsLast {
			scheduled, ok = NewCivilDate(today.Year, time.December, 31)
		} else {
			scheduled, ok = NewCivilDate(today.Year, time.Month(schedule.Month), int(schedule.Day.Day))
		}
		if !ok {
			return "", false
		}
		if !today.Before(scheduled) {
			return fmt.Sprintf("yearly:%04d", today.Year), true
		}
		return "", false
	default:
		return "", false
	}
}

func scheduledDay(year int, month time.Month, day DaySpec) (CivilDate, bool) {
	if day.IsLast {
		return lastDayOfMonth(year, month)
	}
	return NewCivilDate(year, month, int(day.Day))
}

func lastDayOfMonth(year int, month time.Month) (CivilDate, bool) {
	var firstNext CivilDate
	var ok bool
	if month == time.December {
		firstNext, ok = NewCivilDate(year+1, time.January, 1)
	} else {
		firstNext, ok = NewCivilDate(year, month+1, 1)
	}
	if !ok {
		return CivilDate{}, false
	}
	return firstNext.AddDays(-1), true
}

// RangeStart returns the first local date to walk. Days on or before the latest used date are excluded.
func RangeStart(used, closed map[CivilDate]struct{}, today CivilDate) (CivilDate, bool) {
	if len(used) > 0 {
		var maxUsed CivilDate
		first := true
		for d := range used {
			if first || d.After(maxUsed) {
				maxUsed = d
				first = false
			}
		}
		start := maxUsed.AddDays(1)
		if start.Before(today) {
			return start, true
		}
		return CivilDate{}, false
	}
	var minClosed CivilDate
	found := false
	for d := range closed {
		if d.Before(today) && (!found || d.Before(minClosed)) {
			minClosed = d
			found = true
		}
	}
	return minClosed, found
}

// CollectStreaks returns qualifying streaks of perfect weekdays in [start, today).
//
// Saturday, Sunday, and holidays are skipped. A weekday without a closed punch,
// or with an approved leave, breaks the streak. Streaks shorter than threshold
// are left unused.
func CollectStreaks(
	start, today CivilDate,
	closed, holidays, approved map[CivilDate]struct{},
	threshold int64,
) [][]CivilDate {
	if threshold <= 0 || !start.Before(today) {
		return nil
	}
	var streaks [][]CivilDate
	var current []CivilDate
	for date := start; date.Before(today); date = date.AddDays(1) {
		wd := date.Weekday()
		_, isHoliday := holidays[date]
		if wd == time.Saturday || wd == time.Sunday || isHoliday {
			continue
		}
		_, hasClosed := closed[date]
		_, hasApproved := approved[date]
		if hasClosed && !hasApproved {
			current = append(current, date)
		} else if len(current) > 0 {
			if int64(len(current)) >= threshold {
				streaks = append(streaks, current)
			}
			current = nil
		}
	}
	if len(current) > 0 && int64(len(current)) >= threshold {
		streaks = append(streaks, current)
	}
	return streaks
}

// PrivilegeGrantChunks splits one streak into complete privilege-leave grants.
//
// Each chunk is exactly consecutiveRequired perfect days and earns one allocation.
// Days after the last complete chunk stay unused.
func PrivilegeGrantChunks(streak []CivilDate, consecutiveRequired int64) [][]CivilDate {
	if consecutiveRequired <= 0 {
		return nil
	}
	width := int(consecutiveRequired)
	complete := (len(streak) / width) * width
	if complete == 0 {
		return nil
	}
	chunks := make([][]CivilDate, 0, complete/width)
	for i := 0; i < complete; i += width {
		chunk := make([]CivilDate, width)
		copy(chunk, streak[i:i+width])
		chunks = append(chunks, chunk)
	}
	return chunks
}

// DurationUntilNextHour returns the duration until the next top-of-hour in UTC.
func DurationUntilNextHour(now time.Time) time.Duration {
	nowUTC := now.UTC()
	next := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), nowUTC.Hour(), 0, 0, 0, time.UTC).Add(time.Hour)
	d := next.Sub(nowUTC)
	if d <= 0 {
		return time.Hour
	}
	return d
}

// ScheduleFromRow parses and validates a LeaveSchedule from stored database columns.
func ScheduleFromRow(kindRaw string, month *int, daySpec string) (LeaveSchedule, error) {
	kind, err := ParseScheduleKind(kindRaw)
	if err != nil {
		return LeaveSchedule{}, err
	}
	day, err := ParseDaySpec(daySpec)
	if err != nil {
		return LeaveSchedule{}, err
	}
	m := uint8(1)
	if month != nil {
		if *month < 1 || *month > 12 {
			return LeaveSchedule{}, errors.New("month must be 1–12")
		}
		m = uint8(*month)
	}
	schedule := LeaveSchedule{Kind: kind, Month: m, Day: day}
	if err := ValidateSchedule(schedule); err != nil {
		return LeaveSchedule{}, err
	}
	return schedule, nil
}

// ParseLeaveCalcPreferencesInput validates raw form inputs and returns [casual, sick, privilege] configs.
func ParseLeaveCalcPreferencesInput(form LeaveCalcPreferencesInput) ([3]LeaveTypeCalc, error) {
	var out [3]LeaveTypeCalc
	tz := strings.TrimSpace(form.Timezone)
	if !TimezoneIsValid(tz) {
		return out, errors.New("timezone must be an IANA name, such as Asia/Kolkata")
	}
	casual, err := parseTypeFields(
		LeaveCasual,
		form.CasualLeaveAllocated,
		form.CasualScheduleKind,
		form.CasualMonth,
		form.CasualDay,
		tz,
	)
	if err != nil {
		return out, err
	}
	sick, err := parseTypeFields(
		LeaveSick,
		form.SickLeaveAllocated,
		form.SickScheduleKind,
		form.SickMonth,
		form.SickDay,
		tz,
	)
	if err != nil {
		return out, err
	}
	priv, err := parsePrivilegeFields(form.PrivilegeConsecutiveRequired, form.PrivilegeLeaveAllocated, tz)
	if err != nil {
		return out, err
	}
	return [3]LeaveTypeCalc{casual, sick, priv}, nil
}

func parsePrivilegeFields(consecutiveRaw, allocatedRaw, tz string) (LeaveTypeCalc, error) {
	label := leaveTypeLabel(LeavePrivilege)
	allocated, err := parseLeaveAllocated(allocatedRaw, label)
	if err != nil {
		return LeaveTypeCalc{}, err
	}
	consecutive, err := strconv.ParseInt(strings.TrimSpace(consecutiveRaw), 10, 64)
	if err != nil {
		return LeaveTypeCalc{}, fmt.Errorf("%s: consecutive days must be a whole number", label)
	}
	if consecutive < 0 {
		return LeaveTypeCalc{}, fmt.Errorf("%s: consecutive days must be at least 0", label)
	}
	return LeaveTypeCalc{
		LeaveType:           LeavePrivilege,
		ConsecutiveRequired: consecutive,
		LeaveAllocated:      allocated,
		Schedule:            nil,
		Timezone:            tz,
	}, nil
}

func parseTypeFields(leaveType, allocatedRaw, scheduleKindRaw, monthRaw, dayRaw, tz string) (LeaveTypeCalc, error) {
	label := leaveTypeLabel(leaveType)
	allocated, err := parseLeaveAllocated(allocatedRaw, label)
	if err != nil {
		return LeaveTypeCalc{}, err
	}
	var consecutive int64
	if allocated > 0 {
		consecutive = 1
	}
	kind, err := ParseScheduleKind(scheduleKindRaw)
	if err != nil {
		return LeaveTypeCalc{}, fmt.Errorf("%s: %w", label, err)
	}
	var monthPtr *int
	if kind == ScheduleKindYearly {
		m, err := ParseMonth(monthRaw)
		if err != nil {
			return LeaveTypeCalc{}, fmt.Errorf("%s: %w", label, err)
		}
		mi := int(m)
		monthPtr = &mi
	}
	schedule, err := ScheduleFromRow(scheduleKindRaw, monthPtr, dayRaw)
	if err != nil {
		return LeaveTypeCalc{}, fmt.Errorf("%s: %w", label, err)
	}
	return LeaveTypeCalc{
		LeaveType:           leaveType,
		ConsecutiveRequired: consecutive,
		LeaveAllocated:      allocated,
		Schedule:            &schedule,
		Timezone:            tz,
	}, nil
}

// LoadLeaveCalcPreferences loads [casual, sick, privilege] rows, inserting defaults for missing types.
func LoadLeaveCalcPreferences(ctx context.Context, pool *pgxpool.Pool) ([3]LeaveCalcPreference, error) {
	var out [3]LeaveCalcPreference
	rows, err := pool.Query(ctx, `SELECT id, created_at, updated_at, leave_type, consecutive_required, leave_allocated, schedule_kind, month, day_spec, timezone FROM hr.hr_leave_calc_preferences`)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	byType := make(map[string]LeaveCalcPreference, 3)
	for rows.Next() {
		var p LeaveCalcPreference
		if err := rows.Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.LeaveType, &p.ConsecutiveRequired, &p.LeaveAllocated, &p.ScheduleKind, &p.Month, &p.DaySpec, &p.Timezone); err != nil {
			return out, err
		}
		byType[p.LeaveType] = p
	}
	if err := rows.Err(); err != nil {
		return out, err
	}

	types := [3]string{LeaveCasual, LeaveSick, LeavePrivilege}
	for i, lt := range types {
		if p, ok := byType[lt]; ok {
			out[i] = p
			continue
		}
		var p LeaveCalcPreference
		err := pool.QueryRow(ctx, `INSERT INTO hr.hr_leave_calc_preferences
			(created_at, updated_at, leave_type, consecutive_required, leave_allocated, schedule_kind, month, day_spec, timezone)
			VALUES (now(), now(), $1, 0, 0, $2, 1, '1', $3)
			ON CONFLICT (leave_type) DO UPDATE SET updated_at = hr.hr_leave_calc_preferences.updated_at
			RETURNING id, created_at, updated_at, leave_type, consecutive_required, leave_allocated, schedule_kind, month, day_spec, timezone`,
			lt, ScheduleMonthly, DefaultLeaveTimezone,
		).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.LeaveType, &p.ConsecutiveRequired, &p.LeaveAllocated, &p.ScheduleKind, &p.Month, &p.DaySpec, &p.Timezone)
		if err != nil {
			return out, err
		}
		out[i] = p
	}
	return out, nil
}

// SaveLeaveCalcPreferences validates and persists all three leave-calculation preference rows.
func SaveLeaveCalcPreferences(ctx context.Context, pool *pgxpool.Pool, input LeaveCalcPreferencesInput) error {
	parsed, err := ParseLeaveCalcPreferencesInput(input)
	if err != nil {
		return &ValidationError{Msg: err.Error()}
	}
	if _, err := LoadLeaveCalcPreferences(ctx, pool); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, calc := range parsed {
		if calc.Schedule != nil {
			sk := ScheduleMonthly
			var month any
			if calc.Schedule.Kind == ScheduleKindYearly {
				sk = ScheduleYearly
				month = int(calc.Schedule.Month)
			}
			ds := strconv.Itoa(int(calc.Schedule.Day.Day))
			if calc.Schedule.Day.IsLast {
				ds = DayLast
			}
			_, err = tx.Exec(ctx, `UPDATE hr.hr_leave_calc_preferences
				SET consecutive_required = $1, leave_allocated = $2, schedule_kind = $3, month = $4, day_spec = $5, timezone = $6, updated_at = now()
				WHERE leave_type = $7`,
				calc.ConsecutiveRequired, calc.LeaveAllocated, sk, month, ds, calc.Timezone, calc.LeaveType)
		} else {
			_, err = tx.Exec(ctx, `UPDATE hr.hr_leave_calc_preferences
				SET consecutive_required = $1, leave_allocated = $2, timezone = $3, updated_at = now()
				WHERE leave_type = $4`,
				calc.ConsecutiveRequired, calc.LeaveAllocated, calc.Timezone, calc.LeaveType)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func thresholdFor(row LeaveCalcPreference) int64 {
	if row.LeaveType == LeavePrivilege {
		return row.ConsecutiveRequired
	}
	if row.LeaveAllocated > 0 {
		return 1
	}
	return 0
}
