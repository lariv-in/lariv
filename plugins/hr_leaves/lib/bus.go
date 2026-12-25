package lib

import (
	"context"
	"time"
)

// LeaveApplication represents a row in hr_leaves.hr_leave_applications.
type LeaveApplication struct {
	ID             int64
	CreatedAt      *time.Time
	UpdatedAt      *time.Time
	AppliedByID    int64
	LeaveType      string
	StartDate      time.Time
	EndDate        time.Time
	DayPart        string
	WorkingDays    float64
	Reason         string
	Status         string
	DecidedByID    *int64
	DecidedAt      *time.Time
	DecisionReason *string
}

// LeaveApplicationWrite holds fields for creating or updating a pending leave application.
type LeaveApplicationWrite struct {
	AppliedByID int64
	LeaveType   string
	StartDate   time.Time
	EndDate     time.Time
	DayPart     string
	Reason      string
}

// LeaveApplicationFilter narrows search_leave_applications queries.
type LeaveApplicationFilter struct {
	AppliedByID int64
	LeaveType   string
	Status      string
	From        *time.Time
	To          *time.Time
	Query       string
	Limit       int
}

// LeaveJournalEntry represents a row in hr_leaves.hr_leave_journal.
type LeaveJournalEntry struct {
	ID            int64
	CreatedAt     *time.Time
	UserID        int64
	LeaveType     string
	ApplicationID *int64
	Datetime      time.Time
	Amount        float64
	Note          string
}

// LeaveJournalFilter narrows search_leave_journal queries.
type LeaveJournalFilter struct {
	UserID    int64
	LeaveType string
	Query     string
	Limit     int
}

// LeaveJournalUpdate holds editable fields of an hr_leaves.hr_leave_journal row.
type LeaveJournalUpdate struct {
	LeaveType string
	Amount    float64
	Note      string
	Datetime  *time.Time
}

// EligibleLeaveTypeInfo summarizes an eligible leave type and its current balance.
type EligibleLeaveTypeInfo struct {
	Code                 string
	Name                 string
	IsPaid               bool
	AllowNegativeBalance bool
	Balance              float64
}

// LeaveApplication service types.
type (
	GetLeaveApplicationFunc     = func(ctx context.Context, id int64) (LeaveApplication, bool, error)
	SearchLeaveApplicationsFunc = func(ctx context.Context, filter LeaveApplicationFilter) ([]LeaveApplication, error)
	CreateLeaveApplicationFunc  = func(ctx context.Context, input LeaveApplicationWrite) (LeaveApplication, error)
	UpdateLeaveApplicationFunc  = func(ctx context.Context, id int64, input LeaveApplicationWrite) (LeaveApplication, error)
	DeleteLeaveApplicationFunc  = func(ctx context.Context, id int64) error
	ApproveLeaveFunc            = func(ctx context.Context, id, approverID int64) error
	RejectLeaveFunc             = func(ctx context.Context, id, rejectedByID int64, reason *string) error
	RevokeLeaveDecisionFunc     = func(ctx context.Context, id int64) error
	EligibleLeaveTypesFunc      = func(ctx context.Context, userID int64, startDate, endDate, dayPart string) ([]EligibleLeaveTypeInfo, float64, error)
)

// LeaveJournal service types.
type (
	GetLeaveJournalEntryFunc    = func(ctx context.Context, id int64) (LeaveJournalEntry, bool, error)
	SearchLeaveJournalFunc      = func(ctx context.Context, filter LeaveJournalFilter) ([]LeaveJournalEntry, error)
	UpdateLeaveJournalEntryFunc = func(ctx context.Context, id int64, input LeaveJournalUpdate) (LeaveJournalEntry, error)
	RecalculateLeaveJournalFunc = func(ctx context.Context, targetUserID *int64) error
)

// EmployeeLeaveAllocation service types.
type (
	GetEmployeeLeaveAllocationFunc     = func(ctx context.Context, userID int64, leaveType string) (EmployeeLeaveAllocation, bool, error)
	SearchEmployeeLeaveAllocationsFunc = func(ctx context.Context, userID int64, leaveType string, limit int) ([]EmployeeLeaveAllocation, error)
	SaveEmployeeLeaveAllocationFunc    = func(ctx context.Context, a EmployeeLeaveAllocation) error
	DeleteEmployeeLeaveAllocationFunc  = func(ctx context.Context, userID int64, leaveType string) error
)
