package lib

import (
	"context"
	"time"

	hr "github.com/lariv-in/lariv/plugins/hr/lib"
)

// AttendanceWrite holds fields for creating or updating an hr.hr_attendances row.
type AttendanceWrite struct {
	UserID          int64
	StartedAt       time.Time
	EndedAt         *time.Time
	StartedPosition *hr.LocationPoint
	EndedPosition   *hr.LocationPoint
}

// AttendanceFilter narrows search_attendances queries.
type AttendanceFilter struct {
	UserID   int64
	From     *time.Time
	To       *time.Time
	OpenOnly bool
	Limit    int
}

// GetAttendanceFunc loads an attendance record by id.
type GetAttendanceFunc = func(ctx context.Context, id int64) (hr.Attendance, bool, error)

// SearchAttendancesFunc lists attendance records matching filter.
type SearchAttendancesFunc = func(ctx context.Context, filter AttendanceFilter) ([]hr.Attendance, error)

// CreateAttendanceFunc inserts a manual hr.hr_attendances row.
type CreateAttendanceFunc = func(ctx context.Context, input AttendanceWrite) (hr.Attendance, error)

// UpdateAttendanceFunc replaces a manual hr.hr_attendances row.
type UpdateAttendanceFunc = func(ctx context.Context, id int64, input AttendanceWrite) (hr.Attendance, error)

// DeleteAttendanceFunc deletes an hr.hr_attendances row.
type DeleteAttendanceFunc = func(ctx context.Context, id int64) error
