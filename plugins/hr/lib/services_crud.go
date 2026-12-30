package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func clampSearchLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	if limit > 50 {
		return 50
	}
	return limit
}

func validateJSONArray(raw, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "[]", nil
	}
	var arr []any
	if err := json.Unmarshal([]byte(trimmed), &arr); err != nil {
		return "", &ValidationError{Msg: field + " must be a valid JSON array"}
	}
	return trimmed, nil
}

// --- Employees ---

func searchEmployees(ctx context.Context, pool *pgxpool.Pool, query string, limit int) ([]Employee, error) {
	limit = clampSearchLimit(limit)
	q := strings.TrimSpace(query)
	var rows pgx.Rows
	var err error
	if q == "" {
		rows, err = pool.Query(ctx,
			`SELECT `+employeeColumns+employeeFrom+` ORDER BY e.id DESC LIMIT $1`,
			limit)
	} else {
		pat := pgdb.LikePattern(q)
		rows, err = pool.Query(ctx,
			`SELECT `+employeeColumns+employeeFrom+`
			 WHERE LOWER(COALESCE(u.name,'')) LIKE $1 OR LOWER(COALESCE(u.email,'')) LIKE $1
			    OR LOWER(COALESCE(u.phone,'')) LIKE $1 OR LOWER(COALESCE(e.employee_code,'')) LIKE $1
			 ORDER BY e.id DESC LIMIT $2`,
			pat, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Employee
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

var employeeClearableColumns = map[string]bool{
	"manager_id": true, "schedule_id": true, "fathers_name": true, "date_of_birth": true,
	"gender": true, "marital_status": true, "nationality": true, "is_disabled": true,
	"disability_type": true, "photograph_vnode_id": true, "blood_group": true,
	"identification_mark": true, "present_address_id": true, "permanent_address_id": true,
	"emergency_contact_name": true,
	"emergency_contact_relation": true, "emergency_contact_mobile": true, "pf_number": true,
	"aadhar_number": true, "pan_number": true, "aadhar_vnode_id": true, "pan_vnode_id": true,
	"passport_vnode_id": true, "resume_vnode_id": true, "bank_account_id": true,
	"account_type": true,
	"qualifications": true, "date_of_joining": true, "probation_end_date": true,
	"base_salary": true, "net_monthly_salary_before_tax": true, "hourly_wage": true,
}

func validateEmployeeFields(input EmployeeWrite) error {
	if input.BloodGroup != nil && strings.TrimSpace(*input.BloodGroup) != "" {
		bg := strings.TrimSpace(*input.BloodGroup)
		if !slices.Contains(BloodGroupValues, bg) {
			return &ValidationError{Msg: fmt.Sprintf("invalid blood_group %q", bg)}
		}
	}
	if input.EmergencyContactMobile != nil && string(*input.EmergencyContactMobile) != "" {
		if _, err := parseHRPhone(string(*input.EmergencyContactMobile)); err != nil {
			return &ValidationError{Msg: "enter a valid emergency contact mobile number"}
		}
	}
	for _, col := range input.ClearFields {
		if !employeeClearableColumns[col] {
			return &ValidationError{Msg: fmt.Sprintf("field %q cannot be cleared", col)}
		}
	}
	return nil
}

func applyEmployeePatch(ctx context.Context, tx pgx.Tx, id int64, input EmployeeWrite) error {
	if err := validateEmployeeFields(input); err != nil {
		return err
	}
	if input.EmployeeCode != nil {
		code := strings.TrimSpace(*input.EmployeeCode)
		if code != "" {
			var dup int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE employee_code = $1 AND id <> $2`, code, id).Scan(&dup); err != nil {
				return err
			}
			if dup > 0 {
				return &ValidationError{Msg: "employee code already in use"}
			}
		}
	}
	var sets []string
	var args []any
	add := func(col string, expr string, val any) {
		args = append(args, val)
		placeholder := fmt.Sprintf("$%d", len(args))
		if expr != "" {
			sets = append(sets, fmt.Sprintf("%s = %s", col, strings.ReplaceAll(expr, "?", placeholder)))
		} else {
			sets = append(sets, fmt.Sprintf("%s = %s", col, placeholder))
		}
	}
	for _, col := range input.ClearFields {
		sets = append(sets, col+" = NULL")
	}
	if input.EmployeeCode != nil {
		add("employee_code", "", strings.TrimSpace(*input.EmployeeCode))
	}
	if input.ManagerID != nil {
		add("manager_id", "", *input.ManagerID)
	}
	if input.ScheduleID != nil {
		add("schedule_id", "", *input.ScheduleID)
	}
	if input.Verified != nil {
		add("verified", "", *input.Verified)
	}
	if input.FathersName != nil {
		add("fathers_name", "", nullable(*input.FathersName))
	}
	if input.DateOfBirth != nil {
		add("date_of_birth", "?::date", input.DateOfBirth.Format("2006-01-02"))
	}
	if input.Gender != nil {
		add("gender", "", nullable(*input.Gender))
	}
	if input.MaritalStatus != nil {
		add("marital_status", "", nullable(*input.MaritalStatus))
	}
	if input.Nationality != nil {
		add("nationality", "", nullable(*input.Nationality))
	}
	if input.IsDisabled != nil {
		add("is_disabled", "", *input.IsDisabled)
	}
	if input.DisabilityType != nil {
		add("disability_type", "", nullable(*input.DisabilityType))
	}
	if input.PhotographVNodeID != nil {
		add("photograph_vnode_id", "", *input.PhotographVNodeID)
	}
	if input.BloodGroup != nil {
		add("blood_group", "NULLIF(?, '')::hr.hr_blood_group", strings.TrimSpace(*input.BloodGroup))
	}
	if input.IdentificationMark != nil {
		add("identification_mark", "", nullable(*input.IdentificationMark))
	}
	if input.PresentAddressID != nil {
		add("present_address_id", "", *input.PresentAddressID)
	}
	if input.PermanentAddressID != nil {
		add("permanent_address_id", "", *input.PermanentAddressID)
	}
	if input.EmergencyContactName != nil {
		add("emergency_contact_name", "", nullable(*input.EmergencyContactName))
	}
	if input.EmergencyContactRelation != nil {
		add("emergency_contact_relation", "", nullable(*input.EmergencyContactRelation))
	}
	if input.EmergencyContactMobile != nil {
		add("emergency_contact_mobile", "", nullable(string(*input.EmergencyContactMobile)))
	}
	if input.PFNumber != nil {
		add("pf_number", "", nullable(*input.PFNumber))
	}
	if input.AadharNumber != nil {
		add("aadhar_number", "", nullable(*input.AadharNumber))
	}
	if input.PANNumber != nil {
		add("pan_number", "", nullable(*input.PANNumber))
	}
	if input.AadharVNodeID != nil {
		add("aadhar_vnode_id", "", *input.AadharVNodeID)
	}
	if input.PANVNodeID != nil {
		add("pan_vnode_id", "", *input.PANVNodeID)
	}
	if input.PassportVNodeID != nil {
		add("passport_vnode_id", "", *input.PassportVNodeID)
	}
	if input.ResumeVNodeID != nil {
		add("resume_vnode_id", "", *input.ResumeVNodeID)
	}
	if input.BankAccountID != nil {
		add("bank_account_id", "", *input.BankAccountID)
	}
	if input.AccountType != nil {
		add("account_type", "", nullable(*input.AccountType))
	}
	if input.Qualifications != nil {
		add("qualifications", "", nullable(*input.Qualifications))
	}
	if input.DateOfJoining != nil {
		add("date_of_joining", "?::date", input.DateOfJoining.Format("2006-01-02"))
	}
	if input.ProbationEndDate != nil {
		add("probation_end_date", "?::date", input.ProbationEndDate.Format("2006-01-02"))
	}
	if input.BaseSalary != nil {
		add("base_salary", "NULLIF(?, '')::numeric", strings.TrimSpace(*input.BaseSalary))
	}
	if input.NetMonthlySalaryBeforeTax != nil {
		add("net_monthly_salary_before_tax", "NULLIF(?, '')::numeric", strings.TrimSpace(*input.NetMonthlySalaryBeforeTax))
	}
	if input.HourlyWage != nil {
		add("hourly_wage", "NULLIF(?, '')::numeric", strings.TrimSpace(*input.HourlyWage))
	}
	sets = append(sets, "updated_at = now()")
	args = append(args, id)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE hr.hr_employees SET %s WHERE id = $%d`, strings.Join(sets, ", "), len(args)), args...); err != nil {
		return err
	}
	if input.AccountHolderName != nil || input.AccountNumber != nil || input.AccountIFSCCode != nil {
		var curName, curNum, curIFSC string
		_ = tx.QueryRow(ctx, `
			SELECT COALESCE(ba.name, ''), COALESCE(ba.account_number, ''), COALESCE(ba.ifsc_code, '')
			FROM hr.hr_employees e
			LEFT JOIN bank_accounts.bank_accounts ba ON ba.id = e.bank_account_id
			WHERE e.id = $1`, id).Scan(&curName, &curNum, &curIFSC)
		if input.AccountHolderName != nil {
			curName = *input.AccountHolderName
		}
		if input.AccountNumber != nil {
			curNum = *input.AccountNumber
		}
		if input.AccountIFSCCode != nil {
			curIFSC = *input.AccountIFSCCode
		}
		if err := syncEmployeeBankAccount(ctx, tx, id, curName, curNum, curIFSC); err != nil {
			return err
		}
	}
	if input.PresentAddress != nil || input.PresentPinCode != nil {
		var curLine1, curLine2, curLandmark, curCity, curPin, userName string
		_ = tx.QueryRow(ctx, `
			SELECT COALESCE(a.line_1, ''), COALESCE(a.line_2, ''), COALESCE(a.landmark, ''), COALESCE(a.city, ''), COALESCE(a.pincode, ''), COALESCE(u.name, '')
			FROM hr.hr_employees e
			LEFT JOIN users.users u ON u.id = e.user_id
			LEFT JOIN addresses.addresses a ON a.id = e.present_address_id
			WHERE e.id = $1`, id).Scan(&curLine1, &curLine2, &curLandmark, &curCity, &curPin, &userName)
		if input.PresentAddress != nil {
			curLine1 = *input.PresentAddress
		}
		if input.PresentPinCode != nil {
			curPin = *input.PresentPinCode
		}
		if err := syncEmployeeAddress(ctx, tx, id, "present_address_id", defaultEmployeeAddressLabel(userName, id, "Present"), curLine1, curLine2, curLandmark, curCity, curPin, "present"); err != nil {
			return err
		}
	}
	if input.PermanentAddress != nil || input.PermanentPinCode != nil {
		var curLine1, curLine2, curLandmark, curCity, curPin, userName string
		_ = tx.QueryRow(ctx, `
			SELECT COALESCE(a.line_1, ''), COALESCE(a.line_2, ''), COALESCE(a.landmark, ''), COALESCE(a.city, ''), COALESCE(a.pincode, ''), COALESCE(u.name, '')
			FROM hr.hr_employees e
			LEFT JOIN users.users u ON u.id = e.user_id
			LEFT JOIN addresses.addresses a ON a.id = e.permanent_address_id
			WHERE e.id = $1`, id).Scan(&curLine1, &curLine2, &curLandmark, &curCity, &curPin, &userName)
		if input.PermanentAddress != nil {
			curLine1 = *input.PermanentAddress
		}
		if input.PermanentPinCode != nil {
			curPin = *input.PermanentPinCode
		}
		if err := syncEmployeeAddress(ctx, tx, id, "permanent_address_id", defaultEmployeeAddressLabel(userName, id, "Permanent"), curLine1, curLine2, curLandmark, curCity, curPin, "permanent"); err != nil {
			return err
		}
	}
	return nil
}

func createEmployee(ctx context.Context, pool *pgxpool.Pool, input EmployeeWrite) (Employee, error) {
	if input.UserID <= 0 {
		return Employee{}, &ValidationError{Msg: "user_id must be a positive integer referencing an existing user"}
	}
	if err := validateEmployeeFields(input); err != nil {
		return Employee{}, err
	}
	user, found, err := findUserByID(ctx, pool, input.UserID)
	if err != nil {
		return Employee{}, err
	}
	if !found {
		return Employee{}, &NotFoundError{What: fmt.Sprintf("user #%d", input.UserID)}
	}
	var existing int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE user_id = $1`, input.UserID).Scan(&existing); err != nil {
		return Employee{}, err
	}
	if existing > 0 {
		return Employee{}, &ValidationError{Msg: "user already has an employee record"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Employee{}, err
	}
	defer tx.Rollback(ctx)

	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO hr.hr_employees (created_at, updated_at, user_id, verified) VALUES (now(), now(), $1, false) RETURNING id`, input.UserID).Scan(&id); err != nil {
		return Employee{}, err
	}
	if err := applyEmployeePatch(ctx, tx, id, input); err != nil {
		return Employee{}, err
	}
	if input.EmployeeCode == nil || strings.TrimSpace(*input.EmployeeCode) == "" {
		emp := Employee{
			ID:     id,
			UserID: input.UserID,
			User: usersLib.User{
				ID: user.ID, Name: user.Name, Phone: pgdb.PhoneNumber(user.Phone),
				Email: user.Email, Role: user.Role, Timezone: user.Timezone,
			},
			DateOfJoining: input.DateOfJoining,
		}
		code, err := RenderEmployeeCode(loadEmployeeIDFormat(ctx, pool), emp, user)
		if err != nil {
			return Employee{}, err
		}
		var dup int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE employee_code = $1 AND id <> $2`, code, id).Scan(&dup); err != nil {
			return Employee{}, err
		}
		if dup > 0 {
			return Employee{}, &ValidationError{Msg: "employee code already in use"}
		}
		if _, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET employee_code = $1 WHERE id = $2`, code, id); err != nil {
			return Employee{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Employee{}, err
	}
	saved, ok, err := getEmployee(ctx, pool, id)
	if err != nil {
		return Employee{}, err
	}
	if !ok {
		return Employee{}, &NotFoundError{What: fmt.Sprintf("employee #%d", id)}
	}
	return saved, nil
}

func updateEmployee(ctx context.Context, pool *pgxpool.Pool, id int64, input EmployeeWrite) (Employee, error) {
	if id <= 0 {
		return Employee{}, &ValidationError{Msg: "id must be a positive integer"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Employee{}, err
	}
	defer tx.Rollback(ctx)
	var exists int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE id = $1`, id).Scan(&exists); err != nil {
		return Employee{}, err
	}
	if exists == 0 {
		return Employee{}, &NotFoundError{What: fmt.Sprintf("employee #%d", id)}
	}
	if err := applyEmployeePatch(ctx, tx, id, input); err != nil {
		return Employee{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Employee{}, err
	}
	saved, ok, err := getEmployee(ctx, pool, id)
	if err != nil {
		return Employee{}, err
	}
	if !ok {
		return Employee{}, &NotFoundError{What: fmt.Sprintf("employee #%d", id)}
	}
	return saved, nil
}

// --- Ex-Employees ---

func searchExEmployees(ctx context.Context, pool *pgxpool.Pool, query string, limit int) ([]ExEmployee, error) {
	limit = clampSearchLimit(limit)
	q := strings.TrimSpace(query)
	var rows pgx.Rows
	var err error
	if q == "" {
		rows, err = pool.Query(ctx, `SELECT id, created_at, user_id, name, mobile, email, terminated_at FROM hr.hr_ex_employees ORDER BY id DESC LIMIT $1`, limit)
	} else {
		pat := pgdb.LikePattern(q)
		rows, err = pool.Query(ctx, `SELECT id, created_at, user_id, name, mobile, email, terminated_at FROM hr.hr_ex_employees
			WHERE LOWER(name) LIKE $1 OR LOWER(email) LIKE $1 OR LOWER(mobile) LIKE $1 ORDER BY id DESC LIMIT $2`, pat, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExEmployee
	for rows.Next() {
		var x ExEmployee
		if err := rows.Scan(&x.ID, &x.CreatedAt, &x.UserID, &x.Name, &x.Mobile, &x.Email, &x.TerminatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func createExEmployee(ctx context.Context, pool *pgxpool.Pool, input ExEmployeeWrite) (ExEmployee, error) {
	if input.UserID <= 0 {
		return ExEmployee{}, &ValidationError{Msg: "user_id must be a positive integer"}
	}
	if err := validatePerson(input.Name, string(input.Mobile), input.Email); err != nil {
		return ExEmployee{}, err
	}
	parsedMobile, err := parseHRPhone(string(input.Mobile))
	if err != nil {
		return ExEmployee{}, &ValidationError{Msg: "enter a valid mobile number"}
	}
	terminatedAt := time.Now().UTC()
	if input.TerminatedAt != nil && !input.TerminatedAt.IsZero() {
		terminatedAt = input.TerminatedAt.UTC()
	}
	var x ExEmployee
	err = pool.QueryRow(ctx,
		`INSERT INTO hr.hr_ex_employees (created_at, user_id, name, mobile, email, terminated_at)
		 VALUES (now(), $1, $2, $3, $4, $5)
		 RETURNING id, created_at, user_id, name, mobile, email, terminated_at`,
		input.UserID, strings.TrimSpace(input.Name), parsedMobile, strings.TrimSpace(input.Email), terminatedAt,
	).Scan(&x.ID, &x.CreatedAt, &x.UserID, &x.Name, &x.Mobile, &x.Email, &x.TerminatedAt)
	return x, err
}

func updateExEmployee(ctx context.Context, pool *pgxpool.Pool, id int64, input ExEmployeeWrite) (ExEmployee, error) {
	if id <= 0 {
		return ExEmployee{}, &ValidationError{Msg: "id must be a positive integer"}
	}
	if err := validatePerson(input.Name, string(input.Mobile), input.Email); err != nil {
		return ExEmployee{}, err
	}
	parsedMobile, err := parseHRPhone(string(input.Mobile))
	if err != nil {
		return ExEmployee{}, &ValidationError{Msg: "enter a valid mobile number"}
	}
	cur, found, err := getExEmployee(ctx, pool, id)
	if err != nil {
		return ExEmployee{}, err
	}
	if !found {
		return ExEmployee{}, &NotFoundError{What: fmt.Sprintf("ex_employee #%d", id)}
	}
	uid := cur.UserID
	if input.UserID > 0 {
		uid = input.UserID
	}
	terminatedAt := cur.TerminatedAt
	if input.TerminatedAt != nil && !input.TerminatedAt.IsZero() {
		terminatedAt = input.TerminatedAt.UTC()
	}
	var x ExEmployee
	err = pool.QueryRow(ctx,
		`UPDATE hr.hr_ex_employees SET user_id = $2, name = $3, mobile = $4, email = $5, terminated_at = $6
		 WHERE id = $1
		 RETURNING id, created_at, user_id, name, mobile, email, terminated_at`,
		id, uid, strings.TrimSpace(input.Name), parsedMobile, strings.TrimSpace(input.Email), terminatedAt,
	).Scan(&x.ID, &x.CreatedAt, &x.UserID, &x.Name, &x.Mobile, &x.Email, &x.TerminatedAt)
	return x, err
}

func deleteExEmployee(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM hr.hr_ex_employees WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &NotFoundError{What: fmt.Sprintf("ex_employee #%d", id)}
	}
	return nil
}

// --- Applicants ---

func searchApplicants(ctx context.Context, pool *pgxpool.Pool, query string, limit int) ([]Applicant, error) {
	limit = clampSearchLimit(limit)
	q := strings.TrimSpace(query)
	var rows pgx.Rows
	var err error
	const cols = `id, created_at, updated_at, user_id, name, mobile, email, date_of_birth, gender, resume_vnode_id, job_form_id, remarks, address, answers::text`
	if q == "" {
		rows, err = pool.Query(ctx, `SELECT `+cols+` FROM hr.hr_applicants ORDER BY id DESC LIMIT $1`, limit)
	} else {
		pat := pgdb.LikePattern(q)
		rows, err = pool.Query(ctx, `SELECT `+cols+` FROM hr.hr_applicants WHERE LOWER(name) LIKE $1 OR LOWER(email) LIKE $1 OR LOWER(mobile) LIKE $1 ORDER BY id DESC LIMIT $2`, pat, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Applicant
	for rows.Next() {
		var a Applicant
		if err := rows.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.UserID, &a.Name, &a.Mobile, &a.Email, &a.DateOfBirth, &a.Gender,
			&a.ResumeVNodeID, &a.JobFormID, &a.Remarks, &a.Address, &a.AnswersJSON); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func createApplicant(ctx context.Context, pool *pgxpool.Pool, input ApplicantWrite) (Applicant, error) {
	if input.UserID <= 0 {
		return Applicant{}, &ValidationError{Msg: "user_id must be a positive integer"}
	}
	if err := validatePerson(input.Name, string(input.Mobile), input.Email); err != nil {
		return Applicant{}, err
	}
	parsedMobile, err := parseHRPhone(string(input.Mobile))
	if err != nil {
		return Applicant{}, &ValidationError{Msg: "enter a valid mobile number"}
	}
	answers := "[]"
	if input.AnswersJSON != nil {
		answers, err = validateJSONArray(*input.AnswersJSON, "answers_json")
		if err != nil {
			return Applicant{}, err
		}
	}
	var a Applicant
	err = pool.QueryRow(ctx,
		`INSERT INTO hr.hr_applicants (created_at, updated_at, user_id, name, mobile, email, date_of_birth, gender, resume_vnode_id, job_form_id, remarks, address, answers)
		 VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::jsonb)
		 RETURNING id, created_at, updated_at, user_id, name, mobile, email, date_of_birth, gender, resume_vnode_id, job_form_id, remarks, address, answers::text`,
		input.UserID, strings.TrimSpace(input.Name), parsedMobile, strings.TrimSpace(input.Email),
		input.DateOfBirth, nullableTrimmed(input.Gender), input.ResumeVNodeID, input.JobFormID,
		nullableTrimmed(input.Remarks), nullableTrimmed(input.Address), answers,
	).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.UserID, &a.Name, &a.Mobile, &a.Email, &a.DateOfBirth, &a.Gender,
		&a.ResumeVNodeID, &a.JobFormID, &a.Remarks, &a.Address, &a.AnswersJSON)
	return a, err
}

func updateApplicant(ctx context.Context, pool *pgxpool.Pool, id int64, input ApplicantWrite) (Applicant, error) {
	if id <= 0 {
		return Applicant{}, &ValidationError{Msg: "id must be a positive integer"}
	}
	if err := validatePerson(input.Name, string(input.Mobile), input.Email); err != nil {
		return Applicant{}, err
	}
	parsedMobile, err := parseHRPhone(string(input.Mobile))
	if err != nil {
		return Applicant{}, &ValidationError{Msg: "enter a valid mobile number"}
	}
	cur, found, err := getApplicant(ctx, pool, id)
	if err != nil {
		return Applicant{}, err
	}
	if !found {
		return Applicant{}, &NotFoundError{What: fmt.Sprintf("applicant #%d", id)}
	}
	uid := cur.UserID
	if input.UserID > 0 {
		uid = input.UserID
	}
	answers := cur.AnswersJSON
	if input.AnswersJSON != nil {
		answers, err = validateJSONArray(*input.AnswersJSON, "answers_json")
		if err != nil {
			return Applicant{}, err
		}
	}
	var a Applicant
	err = pool.QueryRow(ctx,
		`UPDATE hr.hr_applicants SET
			user_id = $2, name = $3, mobile = $4, email = $5, date_of_birth = $6, gender = $7,
			resume_vnode_id = $8, job_form_id = $9, remarks = $10, address = $11, answers = $12::jsonb, updated_at = now()
		 WHERE id = $1
		 RETURNING id, created_at, updated_at, user_id, name, mobile, email, date_of_birth, gender, resume_vnode_id, job_form_id, remarks, address, answers::text`,
		id, uid, strings.TrimSpace(input.Name), parsedMobile, strings.TrimSpace(input.Email),
		input.DateOfBirth, nullableTrimmed(input.Gender), input.ResumeVNodeID, input.JobFormID,
		nullableTrimmed(input.Remarks), nullableTrimmed(input.Address), answers,
	).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.UserID, &a.Name, &a.Mobile, &a.Email, &a.DateOfBirth, &a.Gender,
		&a.ResumeVNodeID, &a.JobFormID, &a.Remarks, &a.Address, &a.AnswersJSON)
	return a, err
}

func deleteApplicant(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM hr.hr_applicants WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &NotFoundError{What: fmt.Sprintf("applicant #%d", id)}
	}
	return nil
}

// --- Job Forms ---

func getJobForm(ctx context.Context, pool *pgxpool.Pool, id int64) (JobForm, bool, error) {
	var j JobForm
	err := pool.QueryRow(ctx,
		`SELECT id, created_at, updated_at, job_title, salary_range, experience_required, description, questions::text FROM hr.hr_job_forms WHERE id = $1`, id).
		Scan(&j.ID, &j.CreatedAt, &j.UpdatedAt, &j.JobTitle, &j.SalaryRange, &j.ExperienceRequired, &j.Description, &j.QuestionsJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return JobForm{}, false, nil
	}
	if err != nil {
		return JobForm{}, false, err
	}
	return j, true, nil
}

func searchJobForms(ctx context.Context, pool *pgxpool.Pool, query string, limit int) ([]JobForm, error) {
	limit = clampSearchLimit(limit)
	q := strings.TrimSpace(query)
	var rows pgx.Rows
	var err error
	const cols = `id, created_at, updated_at, job_title, salary_range, experience_required, description, questions::text`
	if q == "" {
		rows, err = pool.Query(ctx, `SELECT `+cols+` FROM hr.hr_job_forms ORDER BY id DESC LIMIT $1`, limit)
	} else {
		pat := pgdb.LikePattern(q)
		rows, err = pool.Query(ctx, `SELECT `+cols+` FROM hr.hr_job_forms WHERE LOWER(job_title) LIKE $1 OR LOWER(description) LIKE $1 ORDER BY id DESC LIMIT $2`, pat, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JobForm
	for rows.Next() {
		var j JobForm
		if err := rows.Scan(&j.ID, &j.CreatedAt, &j.UpdatedAt, &j.JobTitle, &j.SalaryRange, &j.ExperienceRequired, &j.Description, &j.QuestionsJSON); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func createJobForm(ctx context.Context, pool *pgxpool.Pool, input JobFormWrite) (JobForm, error) {
	title := strings.TrimSpace(input.JobTitle)
	if title == "" {
		return JobForm{}, &ValidationError{Msg: "job_title is required"}
	}
	desc := strings.TrimSpace(input.Description)
	if desc == "" {
		return JobForm{}, &ValidationError{Msg: "description is required"}
	}
	questions := "[]"
	var err error
	if input.QuestionsJSON != nil {
		questions, err = validateJSONArray(*input.QuestionsJSON, "questions_json")
		if err != nil {
			return JobForm{}, err
		}
	}
	var j JobForm
	err = pool.QueryRow(ctx,
		`INSERT INTO hr.hr_job_forms (created_at, updated_at, job_title, salary_range, experience_required, description, questions)
		 VALUES (now(), now(), $1, $2, $3, $4, $5::jsonb)
		 RETURNING id, created_at, updated_at, job_title, salary_range, experience_required, description, questions::text`,
		title, nullableTrimmed(input.SalaryRange), nullableTrimmed(input.ExperienceRequired), desc, questions,
	).Scan(&j.ID, &j.CreatedAt, &j.UpdatedAt, &j.JobTitle, &j.SalaryRange, &j.ExperienceRequired, &j.Description, &j.QuestionsJSON)
	return j, err
}

func updateJobForm(ctx context.Context, pool *pgxpool.Pool, id int64, input JobFormWrite) (JobForm, error) {
	if id <= 0 {
		return JobForm{}, &ValidationError{Msg: "id must be a positive integer"}
	}
	title := strings.TrimSpace(input.JobTitle)
	if title == "" {
		return JobForm{}, &ValidationError{Msg: "job_title is required"}
	}
	desc := strings.TrimSpace(input.Description)
	if desc == "" {
		return JobForm{}, &ValidationError{Msg: "description is required"}
	}
	cur, found, err := getJobForm(ctx, pool, id)
	if err != nil {
		return JobForm{}, err
	}
	if !found {
		return JobForm{}, &NotFoundError{What: fmt.Sprintf("job_form #%d", id)}
	}
	questions := cur.QuestionsJSON
	if input.QuestionsJSON != nil {
		questions, err = validateJSONArray(*input.QuestionsJSON, "questions_json")
		if err != nil {
			return JobForm{}, err
		}
	}
	var j JobForm
	err = pool.QueryRow(ctx,
		`UPDATE hr.hr_job_forms SET job_title = $2, salary_range = $3, experience_required = $4, description = $5, questions = $6::jsonb, updated_at = now()
		 WHERE id = $1
		 RETURNING id, created_at, updated_at, job_title, salary_range, experience_required, description, questions::text`,
		id, title, nullableTrimmed(input.SalaryRange), nullableTrimmed(input.ExperienceRequired), desc, questions,
	).Scan(&j.ID, &j.CreatedAt, &j.UpdatedAt, &j.JobTitle, &j.SalaryRange, &j.ExperienceRequired, &j.Description, &j.QuestionsJSON)
	return j, err
}

func deleteJobForm(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM hr.hr_job_forms WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &NotFoundError{What: fmt.Sprintf("job_form #%d", id)}
	}
	return nil
}
