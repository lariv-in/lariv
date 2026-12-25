package lib

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// DayType classifies a resolved civil date in a user's work calendar.
type DayType string

const (
	// DayWorking marks a regular scheduled working day (including working overrides).
	DayWorking DayType = "working"
	// DayWeekend marks a fixed weekly off day defined by WorkSchedule.WeeklyOffDays.
	DayWeekend DayType = "weekend"
	// DayHoliday marks a non-working public holiday.
	DayHoliday DayType = "holiday"
	// DayOff marks an unscheduled day off imposed by an overlapping off block.
	DayOff DayType = "off_day"
)

const (
	// HolidayPublic marks a non-working public holiday eligible for HolidayOTMultiplier.
	HolidayPublic = "public_holiday"
	// HolidayOptional records an optional holiday without altering DayType or IsWorkingDay.
	HolidayOptional = "optional_holiday"
	// HolidayWorkingOverride turns a weekly off day back into a working day at 1.0x OT multiplier.
	HolidayWorkingOverride = "working_override"

	// OffBlockUnscheduled marks an overlapping interval as a non-working DayOff.
	OffBlockUnscheduled = "unscheduled_day_off"
	// OffBlockPaidOff records an excused interval clipped to the civil day without making it non-working.
	OffBlockPaidOff = "paid_off"
)

// TimeInterval represents a half-open [Start, End) time interval.
type TimeInterval struct {
	Start time.Time
	End   time.Time
}

// Duration returns End.Sub(Start), or 0 when End is not after Start.
func (iv TimeInterval) Duration() time.Duration {
	if !iv.End.After(iv.Start) {
		return 0
	}
	return iv.End.Sub(iv.Start)
}

// WorkSchedule configures fixed weekly off days and default shift timings.
type WorkSchedule struct {
	ID                  int64
	Name                string
	IsDefault           bool
	Timezone            string
	WeeklyOffDays       []int16 // 0=Sunday .. 6=Saturday
	WorkStart           *time.Time
	WorkEnd             *time.Time
	ExpectedHours       *time.Duration
	AutoTimeout         *time.Duration
	WeekendOTMultiplier float64
	HolidayOTMultiplier float64
}

// Location parses Timezone as an IANA *time.Location, falling back to time.UTC if blank or invalid.
func (s WorkSchedule) Location() *time.Location {
	if strings.TrimSpace(s.Timezone) != "" {
		if loc, err := time.LoadLocation(strings.TrimSpace(s.Timezone)); err == nil {
			return loc
		}
	}
	return time.UTC
}

// IsWeeklyOff reports whether weekday wd is listed in WeeklyOffDays.
func (s WorkSchedule) IsWeeklyOff(wd time.Weekday) bool {
	target := int16(wd)
	for _, d := range s.WeeklyOffDays {
		if d == target {
			return true
		}
	}
	return false
}

// HolidayEvent represents one calendar holiday or working override on a date.
type HolidayEvent struct {
	Date string // YYYY-MM-DD
	Kind string // public_holiday | optional_holiday | working_override
}

// OffBlock represents a global or user-specific off-hours/day-off interval.
type OffBlock struct {
	Kind  string // unscheduled_day_off | paid_off
	Start time.Time
	End   time.Time
}

// ResolvedDay describes the effective schedule for a user on a civil date.
type ResolvedDay struct {
	Date             time.Time // midnight in Location
	DateKey          string    // YYYY-MM-DD
	DayType          DayType
	IsWorkingDay     bool
	ExpectedShift    *TimeInterval
	ExpectedHours    time.Duration
	ExcusedIntervals []TimeInterval
	OTMultiplier     float64
	AutoTimeout      time.Duration
	Timezone         *time.Location
}

// ResolveDayFunc is published at "hr_holidays.services.resolve_day".
type ResolveDayFunc func(ctx context.Context, userID int64, date time.Time) (ResolvedDay, error)

// ResolveRangeFunc is published at "hr_holidays.services.resolve_range".
type ResolveRangeFunc func(ctx context.Context, userID int64, from, to time.Time) ([]ResolvedDay, error)

// EffectiveScheduleFunc is published at "hr_holidays.services.effective_schedule".
type EffectiveScheduleFunc func(ctx context.Context, userID int64) (WorkSchedule, error)

func installServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, routeOwner, "services", name) }
	set("resolve_day", ResolveDayFunc(func(ctx context.Context, userID int64, date time.Time) (ResolvedDay, error) {
		pool, err := poolOf(app)
		if err != nil {
			return ResolvedDay{}, err
		}
		return ResolveDay(ctx, pool, userID, date)
	}))
	set("resolve_range", ResolveRangeFunc(func(ctx context.Context, userID int64, from, to time.Time) ([]ResolvedDay, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return ResolveRange(ctx, pool, userID, from, to)
	}))
	set("effective_schedule", EffectiveScheduleFunc(func(ctx context.Context, userID int64) (WorkSchedule, error) {
		pool, err := poolOf(app)
		if err != nil {
			return WorkSchedule{}, err
		}
		sched, err := loadUserSchedule(ctx, pool, userID)
		return sched, err
	}))
	installCRUDServices(app)
}

// shiftWindowForCivilDate anchors clock-only workStart/workEnd times onto day in loc,
// rolling workEnd forward 24 hours for overnight shifts where workEnd <= workStart.
func shiftWindowForCivilDate(day time.Time, workStart, workEnd *time.Time, loc *time.Location) *TimeInterval {
	if workStart == nil || workEnd == nil {
		return nil
	}
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := day.Date()
	s := time.Date(y, m, d, workStart.Hour(), workStart.Minute(), workStart.Second(), 0, loc)
	e := time.Date(y, m, d, workEnd.Hour(), workEnd.Minute(), workEnd.Second(), 0, loc)
	if !e.After(s) {
		e = e.Add(24 * time.Hour)
	}
	return &TimeInterval{Start: s, End: e}
}

// ResolveDayFromData computes a ResolvedDay purely from in-memory schedule, holidays,
// and off-blocks using precedence: weekly off < calendar holidays/overrides < off blocks.
// Optional holidays do not alter DayType, and paid_off blocks clip to [dayStart, dayEnd)
// as ExcusedIntervals without changing IsWorkingDay.
func ResolveDayFromData(
	date time.Time,
	sched WorkSchedule,
	holidays []HolidayEvent,
	offBlocks []OffBlock,
) ResolvedDay {
	loc := sched.Location()
	dLocal := date.In(loc)
	dayStart := time.Date(dLocal.Year(), dLocal.Month(), dLocal.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	dateKey := dayStart.Format("2006-01-02")

	ws := sched.WorkStart
	we := sched.WorkEnd
	var expectedHours time.Duration
	if sched.ExpectedHours != nil && *sched.ExpectedHours > 0 {
		expectedHours = *sched.ExpectedHours
	}
	var autoTimeout time.Duration
	if sched.AutoTimeout != nil && *sched.AutoTimeout > 0 {
		autoTimeout = *sched.AutoTimeout
	}

	out := ResolvedDay{
		Date:         dayStart,
		DateKey:      dateKey,
		DayType:      DayWorking,
		IsWorkingDay: true,
		OTMultiplier: 1.0,
		AutoTimeout:  autoTimeout,
		Timezone:     loc,
	}

	// 1. Fixed weekly off days
	if sched.IsWeeklyOff(dayStart.Weekday()) {
		out.DayType = DayWeekend
		out.IsWorkingDay = false
		if sched.WeekendOTMultiplier > 0 {
			out.OTMultiplier = sched.WeekendOTMultiplier
		}
	}

	// 2. Calendar holidays / working overrides
	for _, h := range holidays {
		if h.Date != dateKey {
			continue
		}
		switch h.Kind {
		case HolidayWorkingOverride:
			out.DayType = DayWorking
			out.IsWorkingDay = true
			out.OTMultiplier = 1.0
		case HolidayPublic:
			out.DayType = DayHoliday
			out.IsWorkingDay = false
			if sched.HolidayOTMultiplier > 0 {
				out.OTMultiplier = sched.HolidayOTMultiplier
			} else {
				out.OTMultiplier = 1.0
			}
		}
	}

	// 3. Off blocks overlapping [dayStart, dayEnd)
	for _, b := range offBlocks {
		if !b.End.After(dayStart) || !b.Start.Before(dayEnd) {
			continue
		}
		if b.Kind == OffBlockUnscheduled {
			out.DayType = DayOff
			out.IsWorkingDay = false
			if sched.HolidayOTMultiplier > 0 {
				out.OTMultiplier = sched.HolidayOTMultiplier
			} else {
				out.OTMultiplier = 1.0
			}
		} else if b.Kind == OffBlockPaidOff {
			s := b.Start
			if s.Before(dayStart) {
				s = dayStart
			}
			e := b.End
			if e.After(dayEnd) {
				e = dayEnd
			}
			if e.After(s) {
				out.ExcusedIntervals = append(out.ExcusedIntervals, TimeInterval{Start: s, End: e})
			}
		}
	}

	if out.IsWorkingDay {
		out.ExpectedShift = shiftWindowForCivilDate(dayStart, ws, we, loc)
		if expectedHours == 0 && out.ExpectedShift != nil {
			expectedHours = out.ExpectedShift.Duration()
		}
		out.ExpectedHours = expectedHours
	}

	return out
}

func loadUserSchedule(ctx context.Context, pool *pgxpool.Pool, userID int64) (WorkSchedule, error) {
	var empSchedID *int64
	if userID > 0 {
		err := pool.QueryRow(ctx,
			`SELECT schedule_id FROM hr.hr_employees WHERE user_id = $1 ORDER BY id LIMIT 1`,
			userID).Scan(&empSchedID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return WorkSchedule{}, err
		}
	}

	if empSchedID != nil && *empSchedID > 0 {
		s, ok, err := getWorkSchedule(ctx, pool, *empSchedID)
		if err != nil {
			return WorkSchedule{}, err
		}
		if ok {
			return s, nil
		}
	}
	s, ok, err := getDefaultWorkSchedule(ctx, pool)
	if err != nil {
		return WorkSchedule{}, err
	}
	if ok {
		return s, nil
	}
	return WorkSchedule{
		Name:                "Fallback",
		Timezone:            "Asia/Kolkata",
		WeeklyOffDays:       []int16{0},
		WeekendOTMultiplier: 1.0,
		HolidayOTMultiplier: 1.0,
	}, nil
}

func scanWorkSchedule(row pgx.Row) (WorkSchedule, error) {
	var s WorkSchedule
	var wsStr, weStr *string
	var expNanos, autoNanos *int64
	err := row.Scan(
		&s.ID, &s.Name, &s.IsDefault, &s.Timezone, &s.WeeklyOffDays,
		&wsStr, &weStr, &expNanos, &autoNanos,
		&s.WeekendOTMultiplier, &s.HolidayOTMultiplier,
	)
	if err != nil {
		return WorkSchedule{}, err
	}
	s.WorkStart = parseClockStr(wsStr)
	s.WorkEnd = parseClockStr(weStr)
	if expNanos != nil {
		d := time.Duration(*expNanos)
		s.ExpectedHours = &d
	}
	if autoNanos != nil {
		d := time.Duration(*autoNanos)
		s.AutoTimeout = &d
	}
	return s, nil
}

const workScheduleCols = `id, name, is_default, timezone, weekly_off_days, work_start::text, work_end::text, expected_hours, auto_timeout, weekend_ot_multiplier, holiday_ot_multiplier`

func getWorkSchedule(ctx context.Context, pool *pgxpool.Pool, id int64) (WorkSchedule, bool, error) {
	s, err := scanWorkSchedule(pool.QueryRow(ctx, `SELECT `+workScheduleCols+` FROM hr_holidays.hr_work_schedules WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return WorkSchedule{}, false, nil
	}
	if err != nil {
		return WorkSchedule{}, false, err
	}
	return s, true, nil
}

func getDefaultWorkSchedule(ctx context.Context, pool *pgxpool.Pool) (WorkSchedule, bool, error) {
	s, err := scanWorkSchedule(pool.QueryRow(ctx, `SELECT `+workScheduleCols+` FROM hr_holidays.hr_work_schedules ORDER BY is_default DESC, id ASC LIMIT 1`))
	if errors.Is(err, pgx.ErrNoRows) {
		return WorkSchedule{}, false, nil
	}
	if err != nil {
		return WorkSchedule{}, false, err
	}
	return s, true, nil
}

// ResolveDay resolves the schedule for userID on the civil date of `date`.
func ResolveDay(ctx context.Context, pool *pgxpool.Pool, userID int64, date time.Time) (ResolvedDay, error) {
	days, err := ResolveRange(ctx, pool, userID, date, date)
	if err != nil {
		return ResolvedDay{}, err
	}
	if len(days) == 0 {
		return ResolvedDay{}, fmt.Errorf("empty resolved range")
	}
	return days[0], nil
}

// ResolveRange resolves all civil dates in [from, to] (inclusive) for userID.
func ResolveRange(ctx context.Context, pool *pgxpool.Pool, userID int64, from, to time.Time) ([]ResolvedDay, error) {
	sched, err := loadUserSchedule(ctx, pool, userID)
	if err != nil {
		return nil, err
	}
	loc := sched.Location()
	fLocal := from.In(loc)
	tLocal := to.In(loc)
	startDay := time.Date(fLocal.Year(), fLocal.Month(), fLocal.Day(), 0, 0, 0, 0, loc)
	endDay := time.Date(tLocal.Year(), tLocal.Month(), tLocal.Day(), 0, 0, 0, 0, loc)
	if endDay.Before(startDay) {
		return nil, nil
	}

	hRows, err := pool.Query(ctx,
		`SELECT to_char(date, 'YYYY-MM-DD'), kind FROM hr_holidays.hr_holidays WHERE date >= $1::date AND date <= $2::date`,
		startDay.Format("2006-01-02"), endDay.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	var holidays []HolidayEvent
	for hRows.Next() {
		var ev HolidayEvent
		if err := hRows.Scan(&ev.Date, &ev.Kind); err != nil {
			hRows.Close()
			return nil, err
		}
		holidays = append(holidays, ev)
	}
	hRows.Close()
	if err := hRows.Err(); err != nil {
		return nil, err
	}

	rangeEnd := endDay.AddDate(0, 0, 1)
	bRows, err := pool.Query(ctx,
		`SELECT kind, start_time, end_time FROM hr_holidays.hr_off_blocks
		 WHERE (user_id IS NULL OR user_id = $1) AND end_time > $2 AND start_time < $3
		 ORDER BY start_time`,
		userID, startDay, rangeEnd)
	if err != nil {
		return nil, err
	}
	var blocks []OffBlock
	for bRows.Next() {
		var b OffBlock
		if err := bRows.Scan(&b.Kind, &b.Start, &b.End); err != nil {
			bRows.Close()
			return nil, err
		}
		blocks = append(blocks, b)
	}
	bRows.Close()
	if err := bRows.Err(); err != nil {
		return nil, err
	}

	var out []ResolvedDay
	for cur := startDay; !cur.After(endDay); cur = cur.AddDate(0, 0, 1) {
		out = append(out, ResolveDayFromData(cur, sched, holidays, blocks))
	}
	return out, nil
}

func parseClockStr(s *string) *time.Time {
	if s == nil {
		return nil
	}
	raw := strings.TrimSpace(*s)
	if raw == "" {
		return nil
	}
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		raw = raw[:dot]
	}
	for _, layout := range []string{"15:04:05", "15:04"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return &t
		}
	}
	return nil
}

func formatClockPtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("15:04")
}

func formatDurationPtr(d *time.Duration) string {
	if d == nil || *d <= 0 {
		return ""
	}
	s := d.String()
	s = strings.TrimSuffix(s, "0s")
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

func formatWeekdays(days []int16) string {
	names := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	cp := append([]int16(nil), days...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	var out []string
	for _, d := range cp {
		if d >= 0 && int(d) < len(names) {
			out = append(out, names[d])
		}
	}
	if len(out) == 0 {
		return "None"
	}
	return strings.Join(out, ", ")
}
