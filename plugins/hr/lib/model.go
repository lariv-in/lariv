package lib

import (
	"time"

	addresseslib "github.com/lariv-in/lariv/plugins/addresses/lib"
	bankaccountslib "github.com/lariv-in/lariv/plugins/bank_accounts/lib"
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
	PresentAddressID         *int64
	PresentAddr              addresseslib.Address
	PresentAddress           *string
	PresentPinCode           *string
	PermanentAddressID       *int64
	PermanentAddr            addresseslib.Address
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
	BankAccountID            *int64
	BankAccount              bankaccountslib.BankAccount
	AccountHolderName        *string
	AccountNumber            *string
	AccountIFSCCode          *string
	AccountType              *string
	Qualifications           *string
	DateOfJoining             *time.Time
	ProbationEndDate          *time.Time
	BaseSalary                *string
	NetMonthlySalaryBeforeTax *string
	HourlyWage                *string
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

// Leave type identifiers stored in hr_leave_calc_preferences and sibling HR plugins.
const (
	// LeaveCasual identifies casual leave.
	LeaveCasual = "casual"
	// LeaveSick identifies sick leave.
	LeaveSick = "sick"
	// LeavePrivilege identifies privilege (earned) leave.
	LeavePrivilege = "privilege"
	// LeaveCO identifies compensatory-off leave.
	LeaveCO = "co"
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
