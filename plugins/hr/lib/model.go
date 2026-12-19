package lib

import (
	"time"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Domain models for HR rows. Nullable columns map to pointers.

// Applicant represents a row in hr.hr_applicants.
type Applicant struct {
	ID            int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	UserID        int64
	Name          string
	Mobile        pgdb.PhoneNumber
	Email         string
	DateOfBirth   *time.Time
	Gender        *string
	ResumeVNodeID *int64
	JobFormID     *int64
	Remarks       *string
	Address       *string
	AnswersJSON   string
}

// JobForm represents a row in hr.hr_job_forms describing an open position and custom questions.
type JobForm struct {
	ID                 int64
	CreatedAt          *time.Time
	UpdatedAt          *time.Time
	JobTitle           string
	SalaryRange        *string
	ExperienceRequired *string
	Description        string
	QuestionsJSON      string
}

// Employee represents a row in hr.hr_employees joined with its owning users.users row.
type Employee struct {
	ID                       int64
	CreatedAt                *time.Time
	UpdatedAt                *time.Time
	UserID                   int64
	User                     usersLib.User
	EmployeeCode             string
	ManagerID                *int64
	ScheduleID               *int64
	Verified                 bool
	FathersName              *string
	DateOfBirth              *time.Time
	Gender                   *string
	MaritalStatus            *string
	Nationality              *string
	IsDisabled               *bool
	DisabilityType           *string
	PhotographVNodeID        *int64
	BloodGroup               *string
	IdentificationMark       *string
	PresentAddress           *string
	PresentPinCode           *string
	PermanentAddress         *string
	PermanentPinCode         *string
	EmergencyContactName     *string
	EmergencyContactRelation *string
	EmergencyContactMobile   *pgdb.PhoneNumber
	PFNumber                 *string
	AadharNumber             *string
	PANNumber                *string
	AadharVNodeID            *int64
	PANVNodeID               *int64
	PassportVNodeID          *int64
	ResumeVNodeID            *int64
	AccountHolderName        *string
	AccountNumber            *string
	AccountIFSCCode          *string
	AccountType              *string
	Qualifications           *string
	DateOfJoining            *time.Time
	ProbationEndDate         *time.Time
	BaseSalary               *string
	HourlyWage               *string
}

// DisplayName returns the linked user's display name.
func (e Employee) DisplayName() string {
	return e.User.Name
}

// ExEmployee represents a row in hr.hr_ex_employees holding a snapshot captured on termination.
type ExEmployee struct {
	ID           int64
	CreatedAt    *time.Time
	UserID       int64
	Name         string
	Mobile       pgdb.PhoneNumber
	Email        string
	TerminatedAt time.Time
}

// Holiday represents a company holiday row in hr.hr_holidays.
type Holiday struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Title       string
	Description string
	Date        time.Time
}

// Attendance represents a punch-in/punch-out session row in hr.hr_attendances.
type Attendance struct {
	ID              int64
	CreatedAt       *time.Time
	UpdatedAt       *time.Time
	UserID          int64
	StartedAt       time.Time
	EndedAt         *time.Time
	StartedPosition *LocationPoint
	EndedPosition   *LocationPoint
}

// LeaveApplication represents a leave request row in hr.hr_leave_applications.
type LeaveApplication struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	AppliedByID int64
	Date        time.Time
	Reason      string
	LeaveType   string // casual | sick | privilege
}

// ApprovedLeave represents an approval decision row in hr.hr_approved_leaves.
type ApprovedLeave struct {
	ID                 int64
	CreatedAt          *time.Time
	LeaveApplicationID int64
	ApprovedByID       int64
	ApprovedAt         time.Time
}

// RejectedLeave represents a rejection decision row in hr.hr_rejected_leaves.
type RejectedLeave struct {
	ID                 int64
	CreatedAt          *time.Time
	LeaveApplicationID int64
	RejectedByID       int64
	RejectedAt         time.Time
	Reason             *string
}

// LeaveJournalEntry represents a leave balance delta row in hr.hr_leave_journal.
type LeaveJournalEntry struct {
	ID        int64
	CreatedAt *time.Time
	UserID    int64
	Datetime  time.Time
	LeaveType string
	Amount    int64
}

// OvertimeApplication represents an overtime request row in hr.hr_overtime_applications.
type OvertimeApplication struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	UserID    int64
	StartTime time.Time
	EndTime   time.Time
	Reason    *string
}

// ApprovedOvertime represents an approved overtime row in hr.hr_approved_overtimes.
type ApprovedOvertime struct {
	ID                    int64
	CreatedAt             *time.Time
	UserID                int64
	StartTime             time.Time
	EndTime               time.Time
	ApprovedByID          int64
	ApprovedAt            time.Time
	OvertimeApplicationID *int64
}

// RejectedOvertime represents a rejection decision row in hr.hr_rejected_overtimes.
type RejectedOvertime struct {
	ID                    int64
	CreatedAt             *time.Time
	OvertimeApplicationID int64
	RejectedByID          int64
	RejectedAt            time.Time
}

// Preferences is the hr_preferences singleton (id=1).
type Preferences struct {
	ID                    int64
	CreatedAt             *time.Time
	UpdatedAt             *time.Time
	EmployeeIDFormat      *string
	IDCardFormat          *string // inert; ID-card feature dropped
	IDCardSigningKey      *string // inert; signing dropped
	AttendanceRangeMeters *float64
	AttendanceLatitude    *float64
	AttendanceLongitude   *float64
	ShiftDuration         *time.Duration
	DefaultTimezone       *string
	DefaultScheduleID     *int64
	// leave-calculation preferences are stored in hr_leave_calc_preferences, not here.
}

// AttendanceZone returns the configured geofence center (nil if either coordinate is unset) and range in meters.
func (p Preferences) AttendanceZone() (*LocationPoint, *float64) {
	if p.AttendanceLatitude == nil || p.AttendanceLongitude == nil {
		return nil, p.AttendanceRangeMeters
	}
	return &LocationPoint{Latitude: *p.AttendanceLatitude, Longitude: *p.AttendanceLongitude}, p.AttendanceRangeMeters
}

// LeaveCalcPreference is one hr_leave_calc_preferences row.
type LeaveCalcPreference struct {
	ID                  int64
	CreatedAt           *time.Time
	UpdatedAt           *time.Time
	LeaveType           string
	ConsecutiveRequired int64
	LeaveAllocated      int64
	ScheduleKind        string // monthly | yearly
	Month               *int
	DaySpec             string // last | 1..31
	Timezone            string
}

// LeaveAttendanceUse is one hr_leave_attendance_uses row.
type LeaveAttendanceUse struct {
	ID             int64
	CreatedAt      *time.Time
	UpdatedAt      *time.Time
	UserID         int64
	LeaveType      string
	AttendanceDate time.Time
}

// LeaveEvaluationRun is one hr_leave_evaluation_runs row.
type LeaveEvaluationRun struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	LeaveType string
	PeriodKey string
}

// Leave type identifiers stored in hr_leave_applications, hr_leave_journal, and hr_leave_calc_preferences.
const (
	// LeaveCasual identifies casual leave.
	LeaveCasual = "casual"
	// LeaveSick identifies sick leave.
	LeaveSick = "sick"
	// LeavePrivilege identifies privilege (earned) leave.
	LeavePrivilege = "privilege"
)

// Leave evaluation schedule kinds and special day specification.
const (
	// ScheduleMonthly evaluates leave on DaySpec within each month.
	ScheduleMonthly = "monthly"
	// ScheduleYearly evaluates leave once per year on Month and DaySpec.
	ScheduleYearly = "yearly"
	// DayLast selects the last day of the month (or 31 December for yearly schedules).
	DayLast = "last"
)

// Leave journal amount deltas applied when approving or revoking a leave.
const (
	// JournalOnApprove debits one leave day on approval.
	JournalOnApprove = -1
	// JournalOnRelease credits one leave day when an approval is revoked.
	JournalOnRelease = 1
)

// Gender choice values used by employee and applicant forms.
const (
	// GenderMale selects male.
	GenderMale = "male"
	// GenderFemale selects female.
	GenderFemale = "female"
	// GenderOther selects other.
	GenderOther = "other"
	// GenderPreferNotToSay omits gender disclosure.
	GenderPreferNotToSay = "prefer_not_to_say"
)

// BloodGroupValues lists the hr.hr_blood_group enum labels.
var BloodGroupValues = []string{"A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"}

// MaritalStatuses lists the supported marital status form choices.
var MaritalStatuses = []string{"single", "married", "divorced", "widowed", "other"}

// AccountTypes lists the supported bank account type form choices.
var AccountTypes = []string{"savings", "current", "salary"}

// DisabilityTypes lists the RPwD Act 2016 disability category choices.
var DisabilityTypes = []string{
	"locomotor", "visual", "hearing", "speech_language", "intellectual",
	"mental_illness", "cerebral_palsy", "multiple_disabilities", "blindness",
	"low_vision", "leprosy_cured", "acid_attack_survivor", "dwarfism",
	"muscular_dystrophy", "autism_spectrum_disorder", "specific_learning_disability",
	"thalassemia", "hemophilia", "sickle_cell_disease", "multiple_sclerosis",
	"parkinsonism", "other",
}

// Attendance geofence bounds and minimum employment tenure before punching in.
const (
	// MinAttendanceRangeMeters is the smallest accepted geofence radius (1 m).
	MinAttendanceRangeMeters = 1.0
	// MaxAttendanceRangeMeters is the largest accepted geofence radius (100 km).
	MaxAttendanceRangeMeters = 100000.0
	// MinEmploymentBeforeAttendance is the waiting period after employee creation before punch-in is allowed.
	MinEmploymentBeforeAttendance = 24 * time.Hour
)
