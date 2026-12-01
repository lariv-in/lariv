package lib

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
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
//	users.guards.optional_auth         func(*core.App, http.Handler) http.Handler
//	users.current_user                 func(context.Context) (int64, string, bool, bool)
//	users.current_role                 func(context.Context) (string, bool, bool)
//	users.allowlists                   users.SetAllowlist/Allowed backing store
//	users.services.find_by_identifier  users.FindByIdentifierFunc
//	users.services.set_password        users.SetPasswordFunc
//	filesystem.services.*              filesystem VNode services
//	otp.services.send_email            otp.SendEmailFunc
//	web_components                     webcomponent registry
//
// Published by hr:
//
//	hr.sidebar_items          map[string]any of SidebarItem (keyed by Key)
//	hr.employee_detail_links  map[string]any of EmployeeDetailLink
//	hr.preferences_addons     map[string]any of PreferencesAddon
//	hr.services.*             see Services* aliases and InstallServices
//	models.hr.*               *pgdb.Model per HR table
//	migrations.hr            migration registered under "hr"
//	dashboard.apps.lariv.hr   dashboard.AppTile key "p_hr"
//	routes.hr.* / html_frags.lariv.hr.*

// Pool key constant.
const (
	Namespace = "hr"

	// allowlist names used with users.SetAllowlist/Allowed.
	AllowHrHome           = "hr.home"
	AllowHrPeopleView     = "hr.people_view"
	AllowEmployeeMutate   = "hr.employee_mutate"
	AllowExEmployeeMutate = "hr.ex_employee_mutate"
	AllowHrPrefsAdmin     = "hr.prefs_admin"
)

// Roles for addon allowlists reuse users role names; superuser always passes.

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

type GetEmployeeFunc = func(ctx context.Context, id int64) (Employee, bool, error)
type GetExEmployeeFunc = func(ctx context.Context, id int64) (ExEmployee, bool, error)
type GetApplicantFunc = func(ctx context.Context, id int64) (Applicant, bool, error)
type EmployeeForUserFunc = func(ctx context.Context, userID int64) (Employee, bool, error)
type DeleteEmployeeFunc = func(ctx context.Context, id int64) error
type TerminateEmployeeFunc = func(ctx context.Context, id int64) error
type GetPreferencesFunc = func(ctx context.Context) (Preferences, error)
type SavePreferencesFunc = func(ctx context.Context, p Preferences) error
type LoadEmployeeIDFormatFunc = func(ctx context.Context) (string, error)
type RenderEmployeeCodeFunc = func(format string, emp Employee, user UserSnapshot) (string, error)
type PunchInFunc = func(ctx context.Context, userID int64, at *LocationPoint) (Attendance, error)
type PunchOutFunc = func(ctx context.Context, userID int64, at *LocationPoint) (Attendance, error)
type LeaveJournalBalancesFunc = func(ctx context.Context, userID int64) (map[string]int64, error)
type EvaluateDueLeavesFunc = func(ctx context.Context) error
type ManagedApplicantIDsFunc = func(ctx context.Context, managerID int64) ([]int64, error)
type UserIsLeaveManagerFunc = func(ctx context.Context, userID int64) (bool, error)
type EmployeeProfileCompleteFunc = func(Employee) bool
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
