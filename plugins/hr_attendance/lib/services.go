package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
)

const attendanceCols = `id, created_at, updated_at, user_id, started_at, ended_at,
	public.ST_Y(started_position::public.geometry), public.ST_X(started_position::public.geometry),
	public.ST_Y(ended_position::public.geometry), public.ST_X(ended_position::public.geometry)`

func scanAttendance(row pgx.Row) (hr.Attendance, error) {
	var a hr.Attendance
	var sLat, sLon, eLat, eLon *float64
	err := row.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.UserID, &a.StartedAt, &a.EndedAt, &sLat, &sLon, &eLat, &eLon)
	if err != nil {
		return hr.Attendance{}, err
	}
	if sLat != nil && sLon != nil {
		a.StartedPosition = &hr.LocationPoint{Latitude: *sLat, Longitude: *sLon}
	}
	if eLat != nil && eLon != nil {
		a.EndedPosition = &hr.LocationPoint{Latitude: *eLat, Longitude: *eLon}
	}
	return a, nil
}

func validateAttendanceWrite(input AttendanceWrite) error {
	if input.UserID <= 0 {
		return &hr.ValidationError{Msg: "user_id must be a positive integer"}
	}
	if input.StartedAt.IsZero() {
		return &hr.ValidationError{Msg: "started_at is required"}
	}
	if input.EndedAt != nil && !input.EndedAt.IsZero() && input.EndedAt.Before(input.StartedAt) {
		return &hr.ValidationError{Msg: "ended_at cannot be before started_at"}
	}
	return nil
}

func getAttendance(ctx context.Context, pool *pgxpool.Pool, id int64) (hr.Attendance, bool, error) {
	a, err := scanAttendance(pool.QueryRow(ctx, `SELECT `+attendanceCols+` FROM hr.hr_attendances WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return hr.Attendance{}, false, nil
	}
	if err != nil {
		return hr.Attendance{}, false, err
	}
	return a, true, nil
}

func searchAttendances(ctx context.Context, pool *pgxpool.Pool, filter AttendanceFilter) ([]hr.Attendance, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	var conds []string
	var args []any
	if filter.UserID > 0 {
		args = append(args, filter.UserID)
		conds = append(conds, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if filter.From != nil && !filter.From.IsZero() {
		args = append(args, filter.From.UTC())
		conds = append(conds, fmt.Sprintf("started_at >= $%d", len(args)))
	}
	if filter.To != nil && !filter.To.IsZero() {
		args = append(args, filter.To.UTC())
		conds = append(conds, fmt.Sprintf("started_at <= $%d", len(args)))
	}
	if filter.OpenOnly {
		conds = append(conds, "ended_at IS NULL")
	}
	q := `SELECT ` + attendanceCols + ` FROM hr.hr_attendances`
	if len(conds) > 0 {
		q += ` WHERE ` + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	q += fmt.Sprintf(` ORDER BY started_at DESC, id DESC LIMIT $%d`, len(args))
	rows, err := pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []hr.Attendance
	for rows.Next() {
		a, err := scanAttendance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func createAttendance(ctx context.Context, pool *pgxpool.Pool, input AttendanceWrite) (hr.Attendance, error) {
	if err := validateAttendanceWrite(input); err != nil {
		return hr.Attendance{}, err
	}
	var sLat, sLon, eLat, eLon *float64
	if input.StartedPosition != nil {
		lat, lon := input.StartedPosition.Latitude, input.StartedPosition.Longitude
		sLat, sLon = &lat, &lon
	}
	if input.EndedPosition != nil {
		lat, lon := input.EndedPosition.Latitude, input.EndedPosition.Longitude
		eLat, eLon = &lat, &lon
	}
	var endedAt any
	if input.EndedAt != nil && !input.EndedAt.IsZero() {
		endedAt = input.EndedAt.UTC()
	}
	row := pool.QueryRow(ctx, `
		INSERT INTO hr.hr_attendances (created_at, updated_at, user_id, started_at, ended_at, started_position, ended_position)
		VALUES (now(), now(), $1, $2, $3,
			CASE WHEN $4::double precision IS NULL OR $5::double precision IS NULL THEN NULL ELSE public.ST_SetSRID(public.ST_MakePoint($5, $4), 4326)::public.geography END,
			CASE WHEN $6::double precision IS NULL OR $7::double precision IS NULL THEN NULL ELSE public.ST_SetSRID(public.ST_MakePoint($7, $6), 4326)::public.geography END)
		RETURNING `+attendanceCols,
		input.UserID, input.StartedAt.UTC(), endedAt, sLat, sLon, eLat, eLon,
	)
	return scanAttendance(row)
}

func updateAttendance(ctx context.Context, pool *pgxpool.Pool, id int64, input AttendanceWrite) (hr.Attendance, error) {
	if id <= 0 {
		return hr.Attendance{}, &hr.ValidationError{Msg: "id must be a positive integer"}
	}
	if err := validateAttendanceWrite(input); err != nil {
		return hr.Attendance{}, err
	}
	var sLat, sLon, eLat, eLon *float64
	if input.StartedPosition != nil {
		lat, lon := input.StartedPosition.Latitude, input.StartedPosition.Longitude
		sLat, sLon = &lat, &lon
	}
	if input.EndedPosition != nil {
		lat, lon := input.EndedPosition.Latitude, input.EndedPosition.Longitude
		eLat, eLon = &lat, &lon
	}
	var endedAt any
	if input.EndedAt != nil && !input.EndedAt.IsZero() {
		endedAt = input.EndedAt.UTC()
	}
	row := pool.QueryRow(ctx, `
		UPDATE hr.hr_attendances SET
			user_id = $2, started_at = $3, ended_at = $4,
			started_position = CASE WHEN $5::double precision IS NULL OR $6::double precision IS NULL THEN NULL ELSE public.ST_SetSRID(public.ST_MakePoint($6, $5), 4326)::public.geography END,
			ended_position = CASE WHEN $7::double precision IS NULL OR $8::double precision IS NULL THEN NULL ELSE public.ST_SetSRID(public.ST_MakePoint($8, $7), 4326)::public.geography END,
			updated_at = now()
		WHERE id = $1
		RETURNING `+attendanceCols,
		id, input.UserID, input.StartedAt.UTC(), endedAt, sLat, sLon, eLat, eLon,
	)
	a, err := scanAttendance(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return hr.Attendance{}, &hr.NotFoundError{What: fmt.Sprintf("attendance #%d", id)}
	}
	return a, err
}

func deleteAttendance(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM hr.hr_attendances WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &hr.NotFoundError{What: fmt.Sprintf("attendance #%d", id)}
	}
	return nil
}

func installServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, routeOwner, "services", name) }
	set("get_attendance", GetAttendanceFunc(func(ctx context.Context, id int64) (hr.Attendance, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return hr.Attendance{}, false, err
		}
		return getAttendance(ctx, pool, id)
	}))
	set("search_attendances", SearchAttendancesFunc(func(ctx context.Context, filter AttendanceFilter) ([]hr.Attendance, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchAttendances(ctx, pool, filter)
	}))
	set("create_attendance", CreateAttendanceFunc(func(ctx context.Context, input AttendanceWrite) (hr.Attendance, error) {
		pool, err := poolOf(app)
		if err != nil {
			return hr.Attendance{}, err
		}
		return createAttendance(ctx, pool, input)
	}))
	set("update_attendance", UpdateAttendanceFunc(func(ctx context.Context, id int64, input AttendanceWrite) (hr.Attendance, error) {
		pool, err := poolOf(app)
		if err != nil {
			return hr.Attendance{}, err
		}
		return updateAttendance(ctx, pool, id, input)
	}))
	set("delete_attendance", DeleteAttendanceFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteAttendance(ctx, pool, id)
	}))
}
