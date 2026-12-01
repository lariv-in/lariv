package lib

import (
	"context"
	"math"

	"github.com/jackc/pgx/v5/pgxpool"
)

// haversineMeters computes great-circle distance in meters.
func haversineMeters(a, b LocationPoint) float64 {
	const earthR = 6371000.0
	lat1 := a.Latitude * math.Pi / 180
	lat2 := b.Latitude * math.Pi / 180
	dLat := (b.Latitude - a.Latitude) * math.Pi / 180
	dLon := (b.Longitude - a.Longitude) * math.Pi / 180
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthR * math.Asin(math.Min(1, math.Sqrt(h)))
}

// zoneCheck returns an error when a zone is configured and the point is outside it.
func zoneCheck(ctx context.Context, pool *pgxpool.Pool, at *LocationPoint) error {
	prefs, err := loadPreferences(ctx, pool)
	if err != nil {
		return err
	}
	zone, rng := prefs.AttendanceZone()
	if zone == nil {
		return nil
	}
	if at == nil {
		return &ValidationError{Msg: "location is required to punch in or out"}
	}
	max := MaxAttendanceRangeMeters
	if rng != nil {
		max = *rng
	}
	if haversineMeters(*zone, *at) > max {
		return &ValidationError{Msg: "outside attendance zone"}
	}
	return nil
}

func requireEmployee(ctx context.Context, pool *pgxpool.Pool, userID int64) error {
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return &ValidationError{Msg: "not an employee"}
	}
	return nil
}

func punchIn(ctx context.Context, pool *pgxpool.Pool, userID int64, at *LocationPoint) (Attendance, error) {
	if err := requireEmployee(ctx, pool, userID); err != nil {
		return Attendance{}, err
	}
	// 24-hour employment wait
	var oldEnough bool
	if err := pool.QueryRow(ctx, `SELECT COALESCE(created_at <= now() - interval '24 hours', false) FROM hr.hr_employees WHERE user_id = $1 ORDER BY id LIMIT 1`, userID).Scan(&oldEnough); err != nil {
		return Attendance{}, err
	}
	if !oldEnough {
		return Attendance{}, &ValidationError{Msg: "employed less than 24 hours"}
	}
	// no open attendance
	var open int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM hr.hr_attendances WHERE user_id = $1 AND ended_at IS NULL`, userID).Scan(&open); err != nil {
		return Attendance{}, err
	}
	if open > 0 {
		return Attendance{}, &ValidationError{Msg: "already punched in"}
	}
	if err := zoneCheck(ctx, pool, at); err != nil {
		return Attendance{}, err
	}
	var a Attendance
	posSQL := `NULL`
	args := []any{userID}
	if at != nil {
		posSQL = `public.ST_SetSRID(public.ST_MakePoint($2, $3), 4326)::public.geography`
		args = append(args, at.Longitude, at.Latitude)
	}
	err := pool.QueryRow(ctx, `INSERT INTO hr.hr_attendances (created_at, updated_at, user_id, started_at, started_position)
		VALUES (now(), now(), $1, now(), `+posSQL+`) RETURNING id, created_at, updated_at, user_id, started_at, ended_at`, args...).
		Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.UserID, &a.StartedAt, &a.EndedAt)
	if err != nil {
		return Attendance{}, err
	}
	if at != nil {
		a.StartedPosition = at
	}
	return a, nil
}

func punchOut(ctx context.Context, pool *pgxpool.Pool, userID int64, at *LocationPoint) (Attendance, error) {
	if err := requireEmployee(ctx, pool, userID); err != nil {
		return Attendance{}, err
	}
	if err := zoneCheck(ctx, pool, at); err != nil {
		return Attendance{}, err
	}
	var a Attendance
	posSQL := `ended_position`
	args := []any{userID}
	if at != nil {
		posSQL = `public.ST_SetSRID(public.ST_MakePoint($2, $3), 4326)::public.geography`
		args = append(args, at.Longitude, at.Latitude)
	}
	err := pool.QueryRow(ctx, `UPDATE hr.hr_attendances SET ended_at = now(), ended_position = `+posSQL+`, updated_at = now()
		WHERE id = (SELECT id FROM hr.hr_attendances WHERE user_id = $1 AND ended_at IS NULL ORDER BY started_at DESC LIMIT 1)
		RETURNING id, created_at, updated_at, user_id, started_at, ended_at`, args...).
		Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.UserID, &a.StartedAt, &a.EndedAt)
	if err != nil {
		return Attendance{}, err
	}
	return a, nil
}
