package lib

import (
	"time"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Domain models for HR rows. Nullable columns map to pointers.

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

type Employee struct {
	ID                       int64
	CreatedAt                *time.Time
	UpdatedAt                *time.Time
	UserID                   int64
	EmployeeCode             string
	ManagerID                *int64
	ScheduleID               *int64
	Name                     *string
	Mobile                   *pgdb.PhoneNumber
	Email                    *string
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

func (e Employee) DisplayName() string {
	if e.Name != nil && *e.Name != "" {
		return *e.Name
	}
	return ""
}

type ExEmployee struct {
	ID           int64
	CreatedAt    *time.Time
	UserID       int64
	Name         string
	Mobile       pgdb.PhoneNumber
	Email        string
	TerminatedAt time.Time
}

type Holiday struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Title       string
	Description string
	Date        time.Time
}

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

type LeaveApplication struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	AppliedByID int64
	Date        time.Time
	Reason      string
	LeaveType   string // casual | sick | privilege
}

type ApprovedLeave struct {
	ID                 int64
	CreatedAt          *time.Time
	LeaveApplicationID int64
	ApprovedByID       int64
	ApprovedAt         time.Time
}

type RejectedLeave struct {
	ID                 int64
	CreatedAt          *time.Time
	LeaveApplicationID int64
	RejectedByID       int64
	RejectedAt         time.Time
	Reason             *string
}

type LeaveJournalEntry struct {
	ID        int64
	CreatedAt *time.Time
	UserID    int64
	Datetime  time.Time
	LeaveType string
	Amount    int64
}

type OvertimeApplication struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	UserID    int64
	StartTime time.Time
	EndTime   time.Time
	Reason    *string
}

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

// leave types.
const (
	LeaveCasual    = "casual"
	LeaveSick      = "sick"
	LeavePrivilege = "privilege"
)

// schedule kinds.
const (
	ScheduleMonthly = "monthly"
	ScheduleYearly  = "yearly"
	DayLast         = "last"
)

// journal deltas.
const (
	JournalOnApprove = -1
	JournalOnRelease = 1
)

// Gender values.
const (
	GenderMale           = "male"
	GenderFemale         = "female"
	GenderOther          = "other"
	GenderPreferNotToSay = "prefer_not_to_say"
)

// BloodGroupValues are the hr_blood_group enum labels.
var BloodGroupValues = []string{"A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"}

// MaritalStatuses match the Rust form choices.
var MaritalStatuses = []string{"single", "married", "divorced", "widowed", "other"}

// AccountTypes match the Rust form choices.
var AccountTypes = []string{"savings", "current", "salary"}

// DisabilityTypes (RPwD Act 2016) are seeded as choices.
var DisabilityTypes = []string{
	"locomotor", "visual", "hearing", "speech_language", "intellectual",
	"mental_illness", "cerebral_palsy", "multiple_disabilities", "blindness",
	"low_vision", "leprosy_cured", "acid_attack_survivor", "dwarfism",
	"muscular_dystrophy", "autism_spectrum_disorder", "specific_learning_disability",
	"thalassemia", "hemophilia", "sickle_cell_disease", "multiple_sclerosis",
	"parkinsonism", "other",
}

// MIN/MAX attendance range meters.
const (
	MinAttendanceRangeMeters      = 1.0
	MaxAttendanceRangeMeters      = 100000.0
	MinEmploymentBeforeAttendance = 24 * time.Hour
)
