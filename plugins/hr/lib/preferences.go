package lib

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func savePreferences(ctx context.Context, pool *pgxpool.Pool, p Preferences) error {
	// attendance zone validation
	if (p.AttendanceLatitude == nil) != (p.AttendanceLongitude == nil) {
		return &ValidationError{Msg: "set both latitude and longitude"}
	}
	if p.AttendanceRangeMeters != nil {
		r := *p.AttendanceRangeMeters
		if r < MinAttendanceRangeMeters || r > MaxAttendanceRangeMeters {
			return &ValidationError{Msg: fmt.Sprintf("range must be %v-%v meters", MinAttendanceRangeMeters, MaxAttendanceRangeMeters)}
		}
	}
	var shiftDurationNanos *int64
	if p.ShiftDuration != nil {
		if *p.ShiftDuration <= 0 {
			return &ValidationError{Msg: "shift duration must be greater than zero"}
		}
		v := int64(*p.ShiftDuration)
		shiftDurationNanos = &v
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO hr.hr_preferences (id, created_at) VALUES (1, now()) ON CONFLICT (id) DO NOTHING`); err != nil {
		return err
	}
	tz := DefaultLeaveTimezone
	if p.DefaultTimezone != nil && strings.TrimSpace(*p.DefaultTimezone) != "" {
		tz = strings.TrimSpace(*p.DefaultTimezone)
		if !TimezoneIsValid(tz) {
			return &ValidationError{Msg: "default timezone must be a valid IANA timezone (e.g. Asia/Kolkata)"}
		}
	}
	_, err = tx.Exec(ctx, `UPDATE hr.hr_preferences SET
		employee_id_format = $1,
		attendance_range_meters = $2,
		attendance_position = CASE WHEN $3::double precision IS NULL OR $4::double precision IS NULL THEN NULL
			ELSE public.ST_SetSRID(public.ST_MakePoint($4, $3), 4326)::public.geography END,
		shift_duration = $5,
		default_timezone = $6,
		default_schedule_id = $7,
		updated_at = now()
		WHERE id = 1`,
		nullableTrimmed(p.EmployeeIDFormat), p.AttendanceRangeMeters, p.AttendanceLatitude, p.AttendanceLongitude, shiftDurationNanos, tz, p.DefaultScheduleID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nullableTrimmed(p *string) *string {
	if p == nil {
		return nil
	}
	s := strings.TrimSpace(*p)
	if s == "" {
		return nil
	}
	return &s
}

// parseAttendanceZone reads lat/lon/range fields from a form; all-empty clears, partial rejected.
func parseAttendanceZone(latS, lonS, rangeS string) (*float64, *float64, *float64, error) {
	latS, lonS, rangeS = strings.TrimSpace(latS), strings.TrimSpace(lonS), strings.TrimSpace(rangeS)
	if latS == "" && lonS == "" && rangeS == "" {
		return nil, nil, nil, nil
	}
	lat, err1 := strconv.ParseFloat(latS, 64)
	lon, err2 := strconv.ParseFloat(lonS, 64)
	rng, err3 := strconv.ParseFloat(rangeS, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, nil, nil, &ValidationError{Msg: "attendance zone needs numeric latitude, longitude, and range"}
	}
	if latS == "" || lonS == "" || rangeS == "" {
		return nil, nil, nil, &ValidationError{Msg: "set latitude, longitude, and range together"}
	}
	if rng < MinAttendanceRangeMeters || rng > MaxAttendanceRangeMeters {
		return nil, nil, nil, &ValidationError{Msg: "range out of bounds"}
	}
	return &lat, &lon, &rng, nil
}

// parseShiftDuration parses a positive Go duration string; empty clears the preference.
func parseShiftDuration(raw string) (*time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return nil, &ValidationError{Msg: "shift duration must be a valid duration (e.g. 8h, 8h30m)"}
	}
	if d <= 0 {
		return nil, &ValidationError{Msg: "shift duration must be greater than zero"}
	}
	return &d, nil
}

func formatShiftDuration(d *time.Duration) string {
	if d == nil || *d <= 0 {
		return ""
	}
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
