package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

const employeeColumns = `e.id, e.created_at, e.updated_at, e.user_id, e.employee_code, e.manager_id, e.schedule_id, e.verified,
	e.fathers_name, e.date_of_birth, e.gender, e.marital_status, e.nationality, e.is_disabled, e.disability_type,
	e.photograph_vnode_id, e.blood_group::text, e.identification_mark,
	e.present_address_id, e.permanent_address_id,
	e.emergency_contact_name, e.emergency_contact_relation, e.emergency_contact_mobile,
	e.pf_number, e.aadhar_number, e.pan_number, e.aadhar_vnode_id, e.pan_vnode_id, e.passport_vnode_id, e.resume_vnode_id,
	e.bank_account_id, e.account_type, e.qualifications,
	e.date_of_joining, e.probation_end_date, e.base_salary::text, e.net_monthly_salary_before_tax::text, e.hourly_wage::text,
	COALESCE(u.id, 0), COALESCE(u.name, ''), COALESCE(u.phone, ''), u.email, COALESCE(u.role, ''), COALESCE(u.timezone, 'Asia/Kolkata'),
	COALESCE(ba.id, 0), COALESCE(ba.name, ''), COALESCE(ba.account_number, ''), COALESCE(ba.ifsc_code, ''), COALESCE(bk.bank_name, ''), COALESCE(bk.branch_name, ''),
	COALESCE(pa.id, 0), COALESCE(pa.label, ''), COALESCE(pa.line_1, ''), COALESCE(pa.line_2, ''), COALESCE(pa.landmark, ''), COALESCE(pa.city, ''), COALESCE(pa.pincode, ''), COALESCE(ppc.district, ''), COALESCE(ppc.state_name, ''),
	COALESCE(pea.id, 0), COALESCE(pea.label, ''), COALESCE(pea.line_1, ''), COALESCE(pea.line_2, ''), COALESCE(pea.landmark, ''), COALESCE(pea.city, ''), COALESCE(pea.pincode, ''), COALESCE(pepc.district, ''), COALESCE(pepc.state_name, '')`

const employeeFrom = ` FROM hr.hr_employees e
	LEFT JOIN users.users u ON u.id = e.user_id
	LEFT JOIN bank_accounts.bank_accounts ba ON ba.id = e.bank_account_id
	LEFT JOIN bank_accounts.banks bk ON bk.ifsc = ba.ifsc_code
	LEFT JOIN addresses.addresses pa ON pa.id = e.present_address_id
	LEFT JOIN addresses.pin_codes ppc ON ppc.pincode = pa.pincode
	LEFT JOIN addresses.addresses pea ON pea.id = e.permanent_address_id
	LEFT JOIN addresses.pin_codes pepc ON pepc.pincode = pea.pincode`

func optNonEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	v := s
	return &v
}

func scanEmployee(row pgx.Row) (Employee, error) {
	var e Employee
	err := row.Scan(
		&e.ID, &e.CreatedAt, &e.UpdatedAt, &e.UserID, &e.EmployeeCode, &e.ManagerID, &e.ScheduleID, &e.Verified,
		&e.FathersName, &e.DateOfBirth, &e.Gender, &e.MaritalStatus, &e.Nationality, &e.IsDisabled, &e.DisabilityType,
		&e.PhotographVNodeID, &e.BloodGroup, &e.IdentificationMark,
		&e.PresentAddressID, &e.PermanentAddressID,
		&e.EmergencyContactName, &e.EmergencyContactRelation, &e.EmergencyContactMobile,
		&e.PFNumber, &e.AadharNumber, &e.PANNumber, &e.AadharVNodeID, &e.PANVNodeID, &e.PassportVNodeID, &e.ResumeVNodeID,
		&e.BankAccountID, &e.AccountType, &e.Qualifications,
		&e.DateOfJoining, &e.ProbationEndDate, &e.BaseSalary, &e.NetMonthlySalaryBeforeTax, &e.HourlyWage,
		&e.User.ID, &e.User.Name, &e.User.Phone, &e.User.Email, &e.User.Role, &e.User.Timezone,
		&e.BankAccount.ID, &e.BankAccount.Name, &e.BankAccount.AccountNumber, &e.BankAccount.IfscCode, &e.BankAccount.BankName, &e.BankAccount.BranchName,
		&e.PresentAddr.ID, &e.PresentAddr.Label, &e.PresentAddr.Line1, &e.PresentAddr.Line2, &e.PresentAddr.Landmark, &e.PresentAddr.City, &e.PresentAddr.PinCode, &e.PresentAddr.District, &e.PresentAddr.StateName,
		&e.PermanentAddr.ID, &e.PermanentAddr.Label, &e.PermanentAddr.Line1, &e.PermanentAddr.Line2, &e.PermanentAddr.Landmark, &e.PermanentAddr.City, &e.PermanentAddr.PinCode, &e.PermanentAddr.District, &e.PermanentAddr.StateName,
	)
	if err == nil {
		if e.BankAccountID != nil {
			e.AccountHolderName = optNonEmpty(e.BankAccount.Name)
			e.AccountNumber = optNonEmpty(e.BankAccount.AccountNumber)
			e.AccountIFSCCode = optNonEmpty(e.BankAccount.IfscCode)
		}
		if e.PresentAddressID != nil {
			e.PresentAddress = optNonEmpty(e.PresentAddr.Line1)
			e.PresentPinCode = optNonEmpty(e.PresentAddr.PinCode)
		}
		if e.PermanentAddressID != nil {
			e.PermanentAddress = optNonEmpty(e.PermanentAddr.Line1)
			e.PermanentPinCode = optNonEmpty(e.PermanentAddr.PinCode)
		}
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
	row := pool.QueryRow(ctx, `SELECT `+employeeColumns+employeeFrom+` WHERE e.id = $1`, id)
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
	row := pool.QueryRow(ctx, `SELECT `+employeeColumns+employeeFrom+` WHERE e.user_id = $1 ORDER BY e.id LIMIT 1`, userID)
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
		shift_duration, default_timezone, default_schedule_id
		FROM hr.hr_preferences WHERE id = 1`).
		Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.EmployeeIDFormat, &p.IDCardFormat, &p.IDCardSigningKey,
			&p.AttendanceRangeMeters, &p.AttendanceLatitude, &p.AttendanceLongitude, &shiftDurationNanos, &p.DefaultTimezone, &p.DefaultScheduleID)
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
	set("search_employees", SearchEmployeesFunc(func(ctx context.Context, query string, limit int) ([]Employee, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchEmployees(ctx, pool, query, limit)
	}))
	set("create_employee", CreateEmployeeFunc(func(ctx context.Context, input EmployeeWrite) (Employee, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Employee{}, err
		}
		return createEmployee(ctx, pool, input)
	}))
	set("update_employee", UpdateEmployeeFunc(func(ctx context.Context, id int64, input EmployeeWrite) (Employee, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Employee{}, err
		}
		return updateEmployee(ctx, pool, id, input)
	}))
	set("get_ex_employee", GetExEmployeeFunc(func(ctx context.Context, id int64) (ExEmployee, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return ExEmployee{}, false, err
		}
		return getExEmployee(ctx, pool, id)
	}))
	set("search_ex_employees", SearchExEmployeesFunc(func(ctx context.Context, query string, limit int) ([]ExEmployee, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchExEmployees(ctx, pool, query, limit)
	}))
	set("create_ex_employee", CreateExEmployeeFunc(func(ctx context.Context, input ExEmployeeWrite) (ExEmployee, error) {
		pool, err := poolOf(app)
		if err != nil {
			return ExEmployee{}, err
		}
		return createExEmployee(ctx, pool, input)
	}))
	set("update_ex_employee", UpdateExEmployeeFunc(func(ctx context.Context, id int64, input ExEmployeeWrite) (ExEmployee, error) {
		pool, err := poolOf(app)
		if err != nil {
			return ExEmployee{}, err
		}
		return updateExEmployee(ctx, pool, id, input)
	}))
	set("delete_ex_employee", DeleteExEmployeeFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteExEmployee(ctx, pool, id)
	}))
	set("get_applicant", GetApplicantFunc(func(ctx context.Context, id int64) (Applicant, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Applicant{}, false, err
		}
		return getApplicant(ctx, pool, id)
	}))
	set("search_applicants", SearchApplicantsFunc(func(ctx context.Context, query string, limit int) ([]Applicant, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchApplicants(ctx, pool, query, limit)
	}))
	set("create_applicant", CreateApplicantFunc(func(ctx context.Context, input ApplicantWrite) (Applicant, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Applicant{}, err
		}
		return createApplicant(ctx, pool, input)
	}))
	set("update_applicant", UpdateApplicantFunc(func(ctx context.Context, id int64, input ApplicantWrite) (Applicant, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Applicant{}, err
		}
		return updateApplicant(ctx, pool, id, input)
	}))
	set("delete_applicant", DeleteApplicantFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteApplicant(ctx, pool, id)
	}))
	set("get_job_form", GetJobFormFunc(func(ctx context.Context, id int64) (JobForm, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return JobForm{}, false, err
		}
		return getJobForm(ctx, pool, id)
	}))
	set("search_job_forms", SearchJobFormsFunc(func(ctx context.Context, query string, limit int) ([]JobForm, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchJobForms(ctx, pool, query, limit)
	}))
	set("create_job_form", CreateJobFormFunc(func(ctx context.Context, input JobFormWrite) (JobForm, error) {
		pool, err := poolOf(app)
		if err != nil {
			return JobForm{}, err
		}
		return createJobForm(ctx, pool, input)
	}))
	set("update_job_form", UpdateJobFormFunc(func(ctx context.Context, id int64, input JobFormWrite) (JobForm, error) {
		pool, err := poolOf(app)
		if err != nil {
			return JobForm{}, err
		}
		return updateJobForm(ctx, pool, id, input)
	}))
	set("delete_job_form", DeleteJobFormFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteJobForm(ctx, pool, id)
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
		tag, err := pool.Exec(ctx, `DELETE FROM hr.hr_employees WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return &NotFoundError{What: fmt.Sprintf("employee #%d", id)}
		}
		return nil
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
	set("get_leave_calc_preferences", GetLeaveCalcPreferencesFunc(func(ctx context.Context) ([3]LeaveCalcPreference, error) {
		pool, err := poolOf(app)
		if err != nil {
			return [3]LeaveCalcPreference{}, err
		}
		return LoadLeaveCalcPreferences(ctx, pool)
	}))
	set("save_leave_calc_preferences", SaveLeaveCalcPreferencesFunc(func(ctx context.Context, input LeaveCalcPreferencesInput) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return SaveLeaveCalcPreferences(ctx, pool, input)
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
