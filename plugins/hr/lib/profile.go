package lib

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// EmployeeProfileGaps returns labels of required employee profile fields that are still empty.
//
// Passport stays optional. Disability type is required only when the person is disabled.
// Date of joining, probation end date, work hours, base salary, net monthly salary before tax, hourly wage, and manager
// are set by an admin, so they do not block the employee from finishing the profile form.
func EmployeeProfileGaps(e Employee) []string {
	textMissing := func(p *string) bool { return p == nil || strings.TrimSpace(*p) == "" }
	phoneMissing := func(p *pgdb.PhoneNumber) bool { return p == nil || strings.TrimSpace(string(*p)) == "" }
	var gaps []string
	if strings.TrimSpace(e.User.Name) == "" {
		gaps = append(gaps, "name")
	}
	if strings.TrimSpace(string(e.User.Phone)) == "" {
		gaps = append(gaps, "mobile")
	}
	if textMissing(e.User.Email) {
		gaps = append(gaps, "email")
	}
	if textMissing(e.FathersName) {
		gaps = append(gaps, "father's name")
	}
	if e.DateOfBirth == nil {
		gaps = append(gaps, "date of birth")
	}
	if textMissing(e.Gender) {
		gaps = append(gaps, "gender")
	}
	if textMissing(e.MaritalStatus) {
		gaps = append(gaps, "marital status")
	}
	if textMissing(e.Nationality) {
		gaps = append(gaps, "nationality")
	}
	if e.IsDisabled == nil {
		gaps = append(gaps, "disability status")
	}
	if e.IsDisabled != nil && *e.IsDisabled && textMissing(e.DisabilityType) {
		gaps = append(gaps, "disability type")
	}
	if e.PhotographVNodeID == nil {
		gaps = append(gaps, "photograph")
	}
	if textMissing(e.BloodGroup) {
		gaps = append(gaps, "blood group")
	}
	if textMissing(e.IdentificationMark) {
		gaps = append(gaps, "identification mark")
	}
	if textMissing(e.PresentAddress) {
		gaps = append(gaps, "present address")
	}
	if textMissing(e.PresentPinCode) {
		gaps = append(gaps, "present PIN code")
	}
	if textMissing(e.PermanentAddress) {
		gaps = append(gaps, "permanent address")
	}
	if textMissing(e.PermanentPinCode) {
		gaps = append(gaps, "permanent PIN code")
	}
	if textMissing(e.EmergencyContactName) {
		gaps = append(gaps, "emergency contact name")
	}
	if textMissing(e.EmergencyContactRelation) {
		gaps = append(gaps, "emergency contact relation")
	}
	if phoneMissing(e.EmergencyContactMobile) {
		gaps = append(gaps, "emergency contact mobile")
	}
	if textMissing(e.AadharNumber) {
		gaps = append(gaps, "Aadhaar Number")
	}
	if textMissing(e.PANNumber) {
		gaps = append(gaps, "PAN Number")
	}
	if e.AadharVNodeID == nil {
		gaps = append(gaps, "Aadhar")
	}
	if e.PANVNodeID == nil {
		gaps = append(gaps, "PAN")
	}
	if textMissing(e.Qualifications) {
		gaps = append(gaps, "qualifications")
	}
	return gaps
}

func hasApplicant(ctx context.Context, pool *pgxpool.Pool, userID int64) bool {
	var id int64
	err := pool.QueryRow(ctx, `SELECT id FROM hr.hr_applicants WHERE user_id = $1 LIMIT 1`, userID).Scan(&id)
	return err == nil && !errors.Is(err, pgx.ErrNoRows)
}

func hasExEmployee(ctx context.Context, pool *pgxpool.Pool, userID int64) bool {
	var id int64
	err := pool.QueryRow(ctx, `SELECT id FROM hr.hr_ex_employees WHERE user_id = $1 LIMIT 1`, userID).Scan(&id)
	return err == nil && !errors.Is(err, pgx.ErrNoRows)
}

func createApplicantForUser(ctx context.Context, pool *pgxpool.Pool, app *core.App, userID int64, person personInput, vals url.Values, files map[string]*multipart.FileHeader) (int64, error) {
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		return 0, err
	}
	var resumeVNodeID *int64
	if hdr := files["resume_file"]; hdr != nil && hdr.Filename != "" && hdr.Size > 0 {
		if app == nil {
			return 0, errors.New("app is required for file upload")
		}
		f, err := hdr.Open()
		if err != nil {
			return 0, err
		}
		data, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil {
			return 0, err
		}
		createFn, ok := app.GetItem[fsLib.CreateFileAtFunc]("filesystem", "services", "create_file_at")
		if !ok || createFn == nil {
			return 0, errors.New("filesystem.services.create_file_at not found")
		}
		base := filepath.Base(strings.TrimSpace(hdr.Filename))
		if base == "" || base == "." || base == "/" {
			base = "resume"
		}
		var owner *int64
		if userID > 0 {
			owner = &userID
		}
		info, err := createFn(ctx, []string{"hr", "applicants", strconv.FormatInt(userID, 10)}, "resume_"+base, data, owner, nil)
		if err != nil {
			return 0, err
		}
		rid := info.ID
		resumeVNodeID = &rid
	}
	var jobFormID *int64
	if jf := strings.TrimSpace(first(vals, "job_form_id")); jf != "" {
		if n, err := parseInt64(jf); err == nil && n > 0 {
			jobFormID = &n
		}
	}
	var id int64
	err := pool.QueryRow(ctx, `INSERT INTO hr.hr_applicants
		(created_at, updated_at, user_id, name, mobile, email, date_of_birth, gender, resume_vnode_id, job_form_id, remarks, address, answers)
		VALUES (now(), now(), $1, $2, $3, $4, NULLIF($5,'')::timestamptz, NULLIF($6,''), $7, $8, NULLIF($9,''), NULLIF($10,''), '[]'::jsonb)
		RETURNING id`,
		userID, strings.TrimSpace(person.Name), strings.TrimSpace(person.Mobile), strings.TrimSpace(person.Email),
		strings.TrimSpace(first(vals, "date_of_birth")), strings.TrimSpace(first(vals, "gender")),
		resumeVNodeID, jobFormID, strings.TrimSpace(first(vals, "remarks")), strings.TrimSpace(first(vals, "address")),
	).Scan(&id)
	return id, err
}

func createExEmployeeForUser(ctx context.Context, pool *pgxpool.Pool, userID int64, person personInput) (int64, error) {
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		return 0, err
	}
	var id int64
	err := pool.QueryRow(ctx, `INSERT INTO hr.hr_ex_employees (created_at, user_id, name, mobile, email, terminated_at)
		VALUES (now(), $1, $2, $3, $4, now()) RETURNING id`,
		userID, strings.TrimSpace(person.Name), strings.TrimSpace(person.Mobile), strings.TrimSpace(person.Email)).Scan(&id)
	return id, err
}

// validatePerson requires name, mobile, email.
func validatePerson(name, mobile, email string) error {
	if strings.TrimSpace(name) == "" {
		return &ValidationError{Msg: "name is required"}
	}
	if strings.TrimSpace(mobile) == "" {
		return &ValidationError{Msg: "mobile is required"}
	}
	if _, err := parseHRPhone(mobile); err != nil {
		return &ValidationError{Msg: "enter a valid mobile number"}
	}
	if strings.TrimSpace(email) == "" {
		return &ValidationError{Msg: "email is required"}
	}
	return nil
}

func terminateEmployee(ctx context.Context, pool *pgxpool.Pool, employeeID int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var userID int64
	var name, mobile, email string
	err = tx.QueryRow(ctx, `SELECT e.user_id, COALESCE(u.name,''), COALESCE(u.phone,''), COALESCE(u.email,'')
		FROM hr.hr_employees e LEFT JOIN users.users u ON u.id = e.user_id WHERE e.id = $1`, employeeID).
		Scan(&userID, &name, &mobile, &email)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.hr_ex_employees (created_at, user_id, name, mobile, email, terminated_at)
		VALUES (now(), $1, $2, $3, $4, now())`, userID, name, mobile, email); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM hr.hr_employees WHERE id = $1`, employeeID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
