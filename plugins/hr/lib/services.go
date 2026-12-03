package lib

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

const employeeColumns = `id, created_at, updated_at, user_id, employee_code, manager_id, name, mobile, email, verified,
	fathers_name, date_of_birth, gender, marital_status, nationality, is_disabled, disability_type,
	photograph_vnode_id, blood_group::text, identification_mark, present_address, present_pin_code,
	permanent_address, permanent_pin_code, emergency_contact_name, emergency_contact_relation, emergency_contact_mobile,
	pf_number, aadhar_number, pan_number, aadhar_vnode_id, pan_vnode_id, passport_vnode_id, resume_vnode_id,
	account_holder_name, account_number, account_ifsc_code, account_type, qualifications,
	date_of_joining, probation_end_date, work_start::text, work_end::text, base_salary::text, hourly_wage::text`

func scanEmployee(row pgx.Row) (Employee, error) {
	var e Employee
	var workStart, workEnd *string
	err := row.Scan(
		&e.ID, &e.CreatedAt, &e.UpdatedAt, &e.UserID, &e.EmployeeCode, &e.ManagerID, &e.Name, &e.Mobile, &e.Email, &e.Verified,
		&e.FathersName, &e.DateOfBirth, &e.Gender, &e.MaritalStatus, &e.Nationality, &e.IsDisabled, &e.DisabilityType,
		&e.PhotographVNodeID, &e.BloodGroup, &e.IdentificationMark, &e.PresentAddress, &e.PresentPinCode,
		&e.PermanentAddress, &e.PermanentPinCode, &e.EmergencyContactName, &e.EmergencyContactRelation, &e.EmergencyContactMobile,
		&e.PFNumber, &e.AadharNumber, &e.PANNumber, &e.AadharVNodeID, &e.PANVNodeID, &e.PassportVNodeID, &e.ResumeVNodeID,
		&e.AccountHolderName, &e.AccountNumber, &e.AccountIFSCCode, &e.AccountType, &e.Qualifications,
		&e.DateOfJoining, &e.ProbationEndDate, &workStart, &workEnd, &e.BaseSalary, &e.HourlyWage,
	)
	if err == nil {
		e.WorkStart = parseTimeOfDay(workStart)
		e.WorkEnd = parseTimeOfDay(workEnd)
	}
	return e, err
}

func parseTimeOfDay(s *string) *time.Time {
	if s == nil {
		return nil
	}
	raw := strings.TrimSpace(*s)
	if raw == "" {
		return nil
	}
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		raw = raw[:dot]
	}
	for _, layout := range []string{"15:04:05", "15:04"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return &t
		}
	}
	return nil
}

func getEmployee(ctx context.Context, pool *pgxpool.Pool, id int64) (Employee, bool, error) {
	row := pool.QueryRow(ctx, `SELECT `+employeeColumns+` FROM hr.hr_employees WHERE id = $1`, id)
	e, err := scanEmployee(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Employee{}, false, nil
	}
	if err != nil {
		return Employee{}, false, err
	}
	return e, true, nil
}

func getExEmployee(ctx context.Context, pool *pgxpool.Pool, id int64) (ExEmployee, bool, error) {
	var x ExEmployee
	err := pool.QueryRow(ctx, `SELECT id, created_at, user_id, name, mobile, email, terminated_at FROM hr.hr_ex_employees WHERE id = $1`, id).
		Scan(&x.ID, &x.CreatedAt, &x.UserID, &x.Name, &x.Mobile, &x.Email, &x.TerminatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ExEmployee{}, false, nil
	}
	if err != nil {
		return ExEmployee{}, false, err
	}
	return x, true, nil
}

func getApplicant(ctx context.Context, pool *pgxpool.Pool, id int64) (Applicant, bool, error) {
	var a Applicant
	err := pool.QueryRow(ctx, `SELECT id, created_at, updated_at, user_id, name, mobile, email, date_of_birth, gender,
		resume_vnode_id, job_form_id, remarks, address, answers::text FROM hr.hr_applicants WHERE id = $1`, id).
		Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.UserID, &a.Name, &a.Mobile, &a.Email, &a.DateOfBirth, &a.Gender,
			&a.ResumeVNodeID, &a.JobFormID, &a.Remarks, &a.Address, &a.AnswersJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return Applicant{}, false, nil
	}
	if err != nil {
		return Applicant{}, false, err
	}
	return a, true, nil
}

func employeeForUser(ctx context.Context, pool *pgxpool.Pool, userID int64) (Employee, bool, error) {
	row := pool.QueryRow(ctx, `SELECT `+employeeColumns+` FROM hr.hr_employees WHERE user_id = $1 ORDER BY id LIMIT 1`, userID)
	e, err := scanEmployee(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Employee{}, false, nil
	}
	if err != nil {
		return Employee{}, false, err
	}
	return e, true, nil
}

// EmployeeProfileComplete reports whether required profile fields are filled.
func EmployeeProfileComplete(e Employee) bool {
	return len(EmployeeProfileGaps(e)) == 0
}

// loadPreferences returns the singleton hr_preferences row, creating it if absent.
func loadPreferences(ctx context.Context, pool *pgxpool.Pool) (Preferences, error) {
	var p Preferences
	var shiftDurationNanos *int64
	err := pool.QueryRow(ctx, `SELECT id, created_at, updated_at, employee_id_format, id_card_format, id_card_signing_key,
		attendance_range_meters,
		ST_Y(attendance_position::geometry), ST_X(attendance_position::geometry),
		shift_duration
		FROM hr.hr_preferences WHERE id = 1`).
		Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.EmployeeIDFormat, &p.IDCardFormat, &p.IDCardSigningKey,
			&p.AttendanceRangeMeters, &p.AttendanceLatitude, &p.AttendanceLongitude, &shiftDurationNanos)
	if errors.Is(err, pgx.ErrNoRows) {
		_, insErr := pool.Exec(ctx, `INSERT INTO hr.hr_preferences (id, created_at, updated_at) VALUES (1, now(), now()) ON CONFLICT (id) DO NOTHING`)
		if insErr != nil {
			return Preferences{}, insErr
		}
		return Preferences{ID: 1}, nil
	}
	if err != nil {
		return Preferences{}, err
	}
	if shiftDurationNanos != nil {
		d := time.Duration(*shiftDurationNanos)
		p.ShiftDuration = &d
	}
	return p, nil
}

// installServices publishes hr.services.* over the bus.
func installServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, Namespace, "services", name) }

	set("get_employee", GetEmployeeFunc(func(ctx context.Context, id int64) (Employee, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Employee{}, false, err
		}
		return getEmployee(ctx, pool, id)
	}))
	set("get_ex_employee", GetExEmployeeFunc(func(ctx context.Context, id int64) (ExEmployee, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return ExEmployee{}, false, err
		}
		return getExEmployee(ctx, pool, id)
	}))
	set("get_applicant", GetApplicantFunc(func(ctx context.Context, id int64) (Applicant, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Applicant{}, false, err
		}
		return getApplicant(ctx, pool, id)
	}))
	set("employee_for_user", EmployeeForUserFunc(func(ctx context.Context, userID int64) (Employee, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Employee{}, false, err
		}
		return employeeForUser(ctx, pool, userID)
	}))
	set("delete_employee", DeleteEmployeeFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		_, err = pool.Exec(ctx, `DELETE FROM hr.hr_employees WHERE id = $1`, id)
		return err
	}))
	set("terminate_employee", TerminateEmployeeFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return terminateEmployee(ctx, pool, id)
	}))
	set("get_preferences", GetPreferencesFunc(func(ctx context.Context) (Preferences, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Preferences{}, err
		}
		return loadPreferences(ctx, pool)
	}))
	set("save_preferences", SavePreferencesFunc(func(ctx context.Context, p Preferences) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return savePreferences(ctx, pool, p)
	}))
	set("load_employee_id_format", LoadEmployeeIDFormatFunc(func(ctx context.Context) (string, error) {
		pool, err := poolOf(app)
		if err != nil {
			return "", err
		}
		prefs, err := loadPreferences(ctx, pool)
		if err != nil {
			return "", err
		}
		if prefs.EmployeeIDFormat != nil && strings.TrimSpace(*prefs.EmployeeIDFormat) != "" {
			return *prefs.EmployeeIDFormat, nil
		}
		return DefaultEmployeeIDFormat, nil
	}))
	set("employee_profile_complete", EmployeeProfileCompleteFunc(EmployeeProfileComplete))
	set("leave_journal_balances", LeaveJournalBalancesFunc(func(ctx context.Context, userID int64) (map[string]int64, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return leaveJournalBalances(ctx, pool, userID)
	}))
	set("evaluate_due_leaves", EvaluateDueLeavesFunc(func(ctx context.Context) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return EvaluateDueLeaves(ctx, pool)
	}))
	set("managed_applicant_ids", ManagedApplicantIDsFunc(func(ctx context.Context, managerID int64) ([]int64, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return managedApplicantIDs(ctx, pool, managerID)
	}))
	set("user_is_leave_manager", UserIsLeaveManagerFunc(func(ctx context.Context, userID int64) (bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return false, err
		}
		return userIsLeaveManager(ctx, pool, userID)
	}))
	set("render_employee_code", RenderEmployeeCodeFunc(RenderEmployeeCode))
	set("approve_leave", func(ctx context.Context, applicationID, approverID int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return approveLeave(ctx, pool, applicationID, approverID)
	})
	set("revoke_approval", func(ctx context.Context, applicationID int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return revokeApproval(ctx, pool, applicationID)
	})
	set("reject_leave", func(ctx context.Context, applicationID, rejectedBy int64, reason *string) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return rejectLeave(ctx, pool, applicationID, rejectedBy, reason)
	})
	set("revoke_rejection", func(ctx context.Context, applicationID int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return revokeRejection(ctx, pool, applicationID)
	})
	set("punch_in", PunchInFunc(func(ctx context.Context, userID int64, at *LocationPoint) (Attendance, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Attendance{}, err
		}
		return punchIn(ctx, pool, userID, at)
	}))
	set("punch_out", PunchOutFunc(func(ctx context.Context, userID int64, at *LocationPoint) (Attendance, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Attendance{}, err
		}
		return punchOut(ctx, pool, userID, at)
	}))
}
