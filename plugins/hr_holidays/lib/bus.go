package lib

import (
	"context"
	"time"
)

// Holiday represents a row in hr_holidays.hr_holidays.
type Holiday struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Title       string
	Description string
	Date        time.Time
	Kind        string // public_holiday | optional_holiday | working_override
}

// HolidayWrite holds fields for creating or updating an hr_holidays.hr_holidays row.
type HolidayWrite struct {
	Title       string
	Description string
	Date        time.Time
	Kind        string
}

// HolidayFilter narrows search_holidays queries.
type HolidayFilter struct {
	Query string
	Kind  string
	From  *time.Time
	To    *time.Time
	Limit int
}

// OffBlockRecord represents a row in hr_holidays.hr_off_blocks.
type OffBlockRecord struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	UserID    *int64
	Title     string
	Kind      string // unscheduled_day_off | paid_off
	StartTime time.Time
	EndTime   time.Time
}

// OffBlockWrite holds fields for creating or updating an hr_holidays.hr_off_blocks row.
type OffBlockWrite struct {
	UserID    *int64
	Title     string
	Kind      string
	StartTime time.Time
	EndTime   time.Time
}

// OffBlockFilter narrows search_off_blocks queries.
type OffBlockFilter struct {
	Query  string
	UserID *int64
	Kind   string
	From   *time.Time
	To     *time.Time
	Limit  int
}

// WorkScheduleWrite holds fields for creating or updating an hr_holidays.hr_work_schedules row.
type WorkScheduleWrite struct {
	Name                string
	IsDefault           bool
	Timezone            string
	WeeklyOffDays       []int16
	WorkStart           *time.Time
	WorkEnd             *time.Time
	ExpectedHours       *time.Duration
	AutoTimeout         *time.Duration
	WeekendOTMultiplier float64
	HolidayOTMultiplier float64
}

// WorkScheduleFilter narrows search_work_schedules queries.
type WorkScheduleFilter struct {
	Query string
	Limit int
}

// Work schedule service types.
type (
	GetWorkScheduleFunc     = func(ctx context.Context, id int64) (WorkSchedule, bool, error)
	SearchWorkSchedulesFunc = func(ctx context.Context, filter WorkScheduleFilter) ([]WorkSchedule, error)
	CreateWorkScheduleFunc  = func(ctx context.Context, input WorkScheduleWrite) (WorkSchedule, error)
	UpdateWorkScheduleFunc  = func(ctx context.Context, id int64, input WorkScheduleWrite) (WorkSchedule, error)
	DeleteWorkScheduleFunc  = func(ctx context.Context, id int64) error
)

// Holiday service types.
type (
	GetHolidayFunc     = func(ctx context.Context, id int64) (Holiday, bool, error)
	SearchHolidaysFunc = func(ctx context.Context, filter HolidayFilter) ([]Holiday, error)
	CreateHolidayFunc  = func(ctx context.Context, input HolidayWrite) (Holiday, error)
	UpdateHolidayFunc  = func(ctx context.Context, id int64, input HolidayWrite) (Holiday, error)
	DeleteHolidayFunc  = func(ctx context.Context, id int64) error
)

// Off block service types.
type (
	GetOffBlockFunc     = func(ctx context.Context, id int64) (OffBlockRecord, bool, error)
	SearchOffBlocksFunc = func(ctx context.Context, filter OffBlockFilter) ([]OffBlockRecord, error)
	CreateOffBlockFunc  = func(ctx context.Context, input OffBlockWrite) (OffBlockRecord, error)
	UpdateOffBlockFunc  = func(ctx context.Context, id int64, input OffBlockWrite) (OffBlockRecord, error)
	DeleteOffBlockFunc  = func(ctx context.Context, id int64) error
)
