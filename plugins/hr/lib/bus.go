// Package lib implements the lariv.hr core HR Suite plugin: employee,
// ex-employee, and applicant records, the People hub, dashboard profile gate,
// preferences, leave calculation, attendance punching, PostgreSQL models and
// migrations, guarded HTTP routes, HTML fragments, and bus services consumed by
// sibling HR plugins.
package lib

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// HR bus contract. Addon plugins read/write these keys on core.App and never
// import this package for behavior; only types and constants are shared.
//
// Consumed (published by others):
//
//	db.pg                              *pgxpool.Pool (lariv.pgdb)
//	routes, html_frags                 httplib route + fragment registries
//	migrations                         *migration.Registry (lariv.migration)
//	dashboard.apps                     dashboard app-tile map (lariv.dashboard)
//	users.guards.auth                  func(*core.App, http.Handler) http.Handler
//	users.current_user                 func(context.Context) (int64, string, bool, bool)
//	users.allowlists                   users.SetAllowlist/Allowed backing store
//	users.services.set_password        func(context.Context, int64, string) (users.User, error)
//	filesystem.services.*              create_file_at and replace_content VNode services
//	otp.services.send_email            SendEmailFunc (optional, best-effort)
//	web_components                     webcomponent registry
//
// Published by hr:
//
//	hr.sidebar_items            *map[string]any of SidebarItem (keyed by Key)
//	hr.employee_detail_links    *map[string]any of EmployeeDetailLink (keyed by Key)
//	hr.employee_detail_actions  *map[string]any of EmployeeDetailAction (keyed by Key)
//	hr.employee_bulk_actions    *map[string]any of EmployeeBulkAction (keyed by Key)
//	hr.preferences_addons       *map[string]any of PreferencesAddon (keyed by ID)
//	hr.services.*               see service aliases below and installServices
//	models.hr.*                 *pgdb.Model for 7 HR tables
//	migrations (key "hr")       migrations v1..v7
//	dashboard.apps.p_hr         dashboard.AppTile (AppTileKey = "p_hr")
//	routes (owner "hr")         44 handlers (19 specs + /partials, /nav + 2 dashboard overrides)
//	html_frags.lariv.hr.*       document, nav, and body fragments (plus patches lariv.users.user_detail)

// Bus namespace and allowlist keys used with users.SetAllowlist/Allowed.
// Superuser roles always pass every allowlist.
const (
	// Namespace is the top-level bus key for HR extension maps and services.
	Namespace = "hr"

	// AllowHrHome gates GET /dashboard/hr.
	AllowHrHome = "hr.home"
	// AllowHrPeopleView gates the People hub, employee detail, and ex-employee detail routes.
	AllowHrPeopleView = "hr.people_view"
	// AllowEmployeeMutate gates employee create, edit, delete, and terminate routes.
	AllowEmployeeMutate = "hr.employee_mutate"
	// AllowExEmployeeMutate gates ex-employee create routes.
	AllowExEmployeeMutate = "hr.ex_employee_mutate"
	// AllowHrPrefsAdmin gates GET/POST /dashboard/hr/preferences.
	AllowHrPrefsAdmin = "hr.prefs_admin"
)

// ---- bus service aliases (unnamed func types consumers assert) ----

// CurrentUserFunc returns the effective user id, role, superuser flag, and ok.
type CurrentUserFunc = func(context.Context) (int64, string, bool, bool)

// CurrentRoleFunc returns role, superuser, ok.
type CurrentRoleFunc = func(context.Context) (string, bool, bool)

// SendEmailFunc mirrors otp.services.send_email.
type SendEmailFunc = func(ctx context.Context, to string, body string) error

// DBFunc returns the pgx pool.
type DBFunc = func() (*pgxpool.Pool, error)

// ---- hr.services.* signatures ----

// EmployeeWrite holds optional employee columns for create and partial update.
// UserID is required on create and must reference an existing users.users row.
// On update, nil pointer fields keep their current database values unless listed in ClearFields.
type EmployeeWrite struct {
	UserID                   int64
	EmployeeCode             *string
	ManagerID                *int64
	ScheduleID               *int64
	Verified                 *bool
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
	PresentAddress           *string
	PresentPinCode           *string
	PermanentAddressID       *int64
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
	ClearFields               []string
}

// ExEmployeeWrite holds fields for creating or updating an hr.hr_ex_employees row.
type ExEmployeeWrite struct {
	UserID       int64
	Name         string
	Mobile       pgdb.PhoneNumber
	Email        string
	TerminatedAt *time.Time
}

// ApplicantWrite holds fields for creating or updating an hr.hr_applicants row.
type ApplicantWrite struct {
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
	AnswersJSON   *string
}

// JobFormWrite holds fields for creating or updating an hr.hr_job_forms row.
type JobFormWrite struct {
	JobTitle           string
	SalaryRange        *string
	ExperienceRequired *string
	Description        string
	QuestionsJSON      *string
}

// GetEmployeeFunc loads an employee joined with users.users by employee id.
type GetEmployeeFunc = func(ctx context.Context, id int64) (Employee, bool, error)

// SearchEmployeesFunc searches employees by name, email, phone, or employee code.
type SearchEmployeesFunc = func(ctx context.Context, query string, limit int) ([]Employee, error)

// CreateEmployeeFunc creates an hr_employees row for an existing users.users row.
type CreateEmployeeFunc = func(ctx context.Context, input EmployeeWrite) (Employee, error)

// UpdateEmployeeFunc updates an existing hr_employees row (nil fields preserved unless in ClearFields).
type UpdateEmployeeFunc = func(ctx context.Context, id int64, input EmployeeWrite) (Employee, error)

// GetExEmployeeFunc loads an ex-employee snapshot by id.
type GetExEmployeeFunc = func(ctx context.Context, id int64) (ExEmployee, bool, error)

// SearchExEmployeesFunc searches ex-employees by name, email, or mobile.
type SearchExEmployeesFunc = func(ctx context.Context, query string, limit int) ([]ExEmployee, error)

// CreateExEmployeeFunc inserts an hr_ex_employees row.
type CreateExEmployeeFunc = func(ctx context.Context, input ExEmployeeWrite) (ExEmployee, error)

// UpdateExEmployeeFunc updates an hr_ex_employees row.
type UpdateExEmployeeFunc = func(ctx context.Context, id int64, input ExEmployeeWrite) (ExEmployee, error)

// DeleteExEmployeeFunc deletes an hr_ex_employees row.
type DeleteExEmployeeFunc = func(ctx context.Context, id int64) error

// GetApplicantFunc loads an applicant record by id.
type GetApplicantFunc = func(ctx context.Context, id int64) (Applicant, bool, error)

// SearchApplicantsFunc searches applicants by name, email, or mobile.
type SearchApplicantsFunc = func(ctx context.Context, query string, limit int) ([]Applicant, error)

// CreateApplicantFunc inserts an hr_applicants row.
type CreateApplicantFunc = func(ctx context.Context, input ApplicantWrite) (Applicant, error)

// UpdateApplicantFunc updates an hr_applicants row.
type UpdateApplicantFunc = func(ctx context.Context, id int64, input ApplicantWrite) (Applicant, error)

// DeleteApplicantFunc deletes an hr_applicants row.
type DeleteApplicantFunc = func(ctx context.Context, id int64) error

// GetJobFormFunc loads a job form by id.
type GetJobFormFunc = func(ctx context.Context, id int64) (JobForm, bool, error)

// SearchJobFormsFunc searches job forms by title or description.
type SearchJobFormsFunc = func(ctx context.Context, query string, limit int) ([]JobForm, error)

// CreateJobFormFunc inserts an hr_job_forms row.
type CreateJobFormFunc = func(ctx context.Context, input JobFormWrite) (JobForm, error)

// UpdateJobFormFunc updates an hr_job_forms row.
type UpdateJobFormFunc = func(ctx context.Context, id int64, input JobFormWrite) (JobForm, error)

// DeleteJobFormFunc deletes an hr_job_forms row.
type DeleteJobFormFunc = func(ctx context.Context, id int64) error

// EmployeeForUserFunc loads the first employee record linked to userID.
type EmployeeForUserFunc = func(ctx context.Context, userID int64) (Employee, bool, error)

// DeleteEmployeeFunc deletes the hr_employees row with id.
type DeleteEmployeeFunc = func(ctx context.Context, id int64) error

// TerminateEmployeeFunc copies an employee into hr_ex_employees and deletes the employee row in one transaction.
type TerminateEmployeeFunc = func(ctx context.Context, id int64) error

// GetPreferencesFunc loads the singleton hr_preferences row (creating it if absent).
type GetPreferencesFunc = func(ctx context.Context) (Preferences, error)

// SavePreferencesFunc validates and persists the singleton hr_preferences row.
type SavePreferencesFunc = func(ctx context.Context, p Preferences) error

// GetLeaveCalcPreferencesFunc loads [casual, sick, privilege] hr_leave_calc_preferences rows.
type GetLeaveCalcPreferencesFunc = func(ctx context.Context) ([3]LeaveCalcPreference, error)

// SaveLeaveCalcPreferencesFunc validates and persists [casual, sick, privilege] hr_leave_calc_preferences rows.
type SaveLeaveCalcPreferencesFunc = func(ctx context.Context, input LeaveCalcPreferencesInput) error

// LoadEmployeeIDFormatFunc returns the configured employee ID template, or DefaultEmployeeIDFormat when unset.
type LoadEmployeeIDFormatFunc = func(ctx context.Context) (string, error)

// RenderEmployeeCodeFunc renders an employee code from a Go text/template string.
type RenderEmployeeCodeFunc = func(format string, emp Employee, user UserSnapshot) (string, error)

// PunchInFunc opens a new attendance entry for userID after employment-age, open-entry, and geofence checks.
type PunchInFunc = func(ctx context.Context, userID int64, at *LocationPoint) (Attendance, error)

// PunchOutFunc closes the latest open attendance entry for userID after geofence checks.
type PunchOutFunc = func(ctx context.Context, userID int64, at *LocationPoint) (Attendance, error)

// ManagedApplicantIDsFunc returns user IDs whose employee.manager_id equals managerID.
type ManagedApplicantIDsFunc = func(ctx context.Context, managerID int64) ([]int64, error)

// UserIsLeaveManagerFunc reports whether any employee lists userID as manager_id.
type UserIsLeaveManagerFunc = func(ctx context.Context, userID int64) (bool, error)

// EmployeeProfileCompleteFunc reports whether all required self-service employee profile fields are populated.
type EmployeeProfileCompleteFunc = func(Employee) bool

// PgxTx aliases pgx.Tx for sibling plugins sharing the bus contract.
type PgxTx = pgx.Tx

// LocationPoint is a WGS84 coordinate.
type LocationPoint struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// UserSnapshot is the non-secret subset of users.users used for employee-code
// rendering and provisioning. Password material is never included.
type UserSnapshot struct {
	ID       int64
	Name     string
	Email    *string
	Phone    string
	Role     string
	Timezone string
}

func poolOf(app *core.App) (*pgxpool.Pool, error) {
	p, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || p == nil {
		return nil, errPoolMissing
	}
	return p, nil
}

// Pool returns the pgx pool from the bus.
func Pool(app *core.App) (*pgxpool.Pool, error) { return poolOf(app) }
