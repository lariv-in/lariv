package lib

import (
	"context"
	"time"
)

// OvertimeEntry represents a row in hr_overtime.hr_overtime_entries.
type OvertimeEntry struct {
	ID                int64
	CreatedAt         *time.Time
	UpdatedAt         *time.Time
	UserID            int64
	WorkDate          time.Time
	DayType           string
	WorkedDuration    time.Duration
	ExpectedDuration  time.Duration
	OvertimeDuration  time.Duration
	UndertimeDuration time.Duration
	Multiplier        float64
	WeightedOvertime  time.Duration
	ProposedCO        float64
	ApprovedCO        float64
	Status            string
	DecidedByID       *int64
	DecidedAt         *time.Time
	DecisionNote      string
	JournalEntryID    *int64
}

// OvertimeEntryWrite holds fields for creating or updating an hr_overtime.hr_overtime_entries row.
type OvertimeEntryWrite struct {
	UserID            int64
	WorkDate          time.Time
	DayType           string
	WorkedDuration    time.Duration
	ExpectedDuration  time.Duration
	OvertimeDuration  time.Duration
	UndertimeDuration time.Duration
	Multiplier        float64
	ProposedCO        float64
	DecisionNote      string
}

// OvertimeEntryFilter narrows search_overtime_entries queries.
type OvertimeEntryFilter struct {
	UserID int64
	Status string
	From   *time.Time
	To     *time.Time
	Limit  int
}

// OvertimePreferencesUpdate applies partial updates to hr_overtime.hr_overtime_preferences.
type OvertimePreferencesUpdate struct {
	SetMinimumOvertime      bool
	MinimumOvertime         *time.Duration
	SetOvertimeDebounce     bool
	OvertimeDebounce        *time.Duration
	SetCOHoursPerDay        bool
	COHoursPerDay           *time.Duration
	SetAllowHalfCO          bool
	AllowHalfCO             bool
	SetHourlyRateExpression bool
	HourlyRateExpression    string
}

// Overtime entry service types.
type (
	GetOvertimeEntryFunc        = func(ctx context.Context, id int64) (OvertimeEntry, bool, error)
	SearchOvertimeEntriesFunc   = func(ctx context.Context, filter OvertimeEntryFilter) ([]OvertimeEntry, error)
	CreateOvertimeEntryFunc     = func(ctx context.Context, input OvertimeEntryWrite) (OvertimeEntry, error)
	UpdateOvertimeEntryFunc     = func(ctx context.Context, id int64, input OvertimeEntryWrite) (OvertimeEntry, error)
	DeleteOvertimeEntryFunc     = func(ctx context.Context, id int64) error
	ScanOvertimeEntriesFunc     = func(ctx context.Context) (int, error)
	ApproveOvertimeEntryFunc    = func(ctx context.Context, id, approverID int64, coOverride *float64, note string) error
	RejectOvertimeEntryFunc     = func(ctx context.Context, id, rejectorID int64, note string) error
	RevokeOvertimeEntryFunc     = func(ctx context.Context, id int64) error
	OvertimePayoutSummariesFunc = func(ctx context.Context, filterUserID int64) ([]EmployeePayoutSummary, float64, float64, error)
)

// Overtime preferences service types.
type (
	GetOvertimePreferencesFunc    = func(ctx context.Context) (OvertimePreferences, error)
	UpdateOvertimePreferencesFunc = func(ctx context.Context, patch OvertimePreferencesUpdate) (OvertimePreferences, error)
)
