package lib

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const randomPasswordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"

func generateRandomPassword(app *core.App, ctx context.Context, n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i := range buf {
		out[i] = randomPasswordAlphabet[int(buf[i])%len(randomPasswordAlphabet)]
	}
	return string(out), nil
}

// findUserByID returns a non-secret snapshot via users schema.
func findUserByID(ctx context.Context, pool *pgxpool.Pool, id int64) (UserSnapshot, bool, error) {
	var u UserSnapshot
	err := pool.QueryRow(ctx, `SELECT id, name, email, COALESCE(phone,''), COALESCE(role,''), COALESCE(timezone,'Asia/Kolkata') FROM users.users WHERE id = $1`, id).
		Scan(&u.ID, &u.Name, &u.Email, &u.Phone, &u.Role, &u.Timezone)
	if err != nil {
		return UserSnapshot{}, false, nil
	}
	return u, true, nil
}

func createHrUser(ctx context.Context, pool *pgxpool.Pool, app *core.App, name, mobile, email, role, plainPassword string) (int64, error) {
	parsedMobile, err := parseHRPhone(mobile)
	if err != nil {
		return 0, &ValidationError{Msg: "enter a valid mobile number"}
	}
	var id int64
	err = pool.QueryRow(ctx, `INSERT INTO users.users (created_at, updated_at, name, email, phone, role, timezone)
		VALUES (now(), now(), $1, $2, $3, $4, 'Asia/Kolkata') RETURNING id`,
		strings.TrimSpace(name), nullable(email), parsedMobile, role).Scan(&id)
	if err != nil {
		return 0, err
	}
	if app != nil && plainPassword != "" {
		if setPw, ok := app.GetItem[func(context.Context, int64, string) (usersLib.User, error)]("users", "services", "set_password"); ok && setPw != nil {
			_, _ = setPw(ctx, id, plainPassword)
		}
	}
	return id, nil
}

// createEmployeeForUser inserts an employee row for an existing user.
func createEmployeeForUser(ctx context.Context, pool *pgxpool.Pool, app *core.App, userID int64, person personInput, profile employeeProfileInput, files map[string]*multipart.FileHeader, isAdmin bool) (int64, error) {
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		return 0, err
	}
	// one employee per user
	var existing int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE user_id = $1`, userID).Scan(&existing); err != nil {
		return 0, err
	}
	if existing > 0 {
		return 0, &ValidationError{Msg: "user already has an employee record"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO hr.hr_employees (created_at, updated_at, user_id, verified)
		VALUES (now(), now(), $1, false) RETURNING id`,
		userID).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := applyEmployeeUploads(ctx, app, id, userID, files, &profile, nil); err != nil {
		return 0, err
	}
	if err := applyProfile(ctx, tx, id, profile); err != nil {
		return 0, err
	}
	// default employee code
	user, _, _ := findUserByID(ctx, pool, userID)
	emp := Employee{
		ID:     id,
		UserID: userID,
		User: usersLib.User{
			ID:       user.ID,
			Name:     user.Name,
			Phone:    pgdb.PhoneNumber(user.Phone),
			Email:    user.Email,
			Role:     user.Role,
			Timezone: user.Timezone,
		},
	}
	format := loadEmployeeIDFormat(ctx, pool)
	code, err := RenderEmployeeCode(format, emp, user)
	if err != nil {
		return 0, err
	}
	// uniqueness
	var dup int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE employee_code = $1 AND id <> $2`, code, id).Scan(&dup); err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, &ValidationError{Msg: "employee code already in use"}
	}
	if _, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET employee_code = $1 WHERE id = $2`, code, id); err != nil {
		return 0, err
	}
	if isAdmin {
		if err := applyAdminEmployment(ctx, tx, id, profile); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return id, nil
}

func loadEmployeeIDFormat(ctx context.Context, pool *pgxpool.Pool) string {
	prefs, err := loadPreferences(ctx, pool)
	if err == nil && prefs.EmployeeIDFormat != nil && strings.TrimSpace(*prefs.EmployeeIDFormat) != "" {
		return *prefs.EmployeeIDFormat
	}
	return DefaultEmployeeIDFormat
}

func parseHRPhone(raw string) (pgdb.PhoneNumber, error) {
	country := pgdb.DefaultPhoneCountry()
	if country == "" {
		country = "IN"
	}
	return pgdb.ParsePhoneNumber(raw, country)
}

func nullablePhone(raw string) *pgdb.PhoneNumber {
	parsed, err := parseHRPhone(raw)
	if err != nil || parsed == "" {
		return nil
	}
	return &parsed
}

func applyProfile(ctx context.Context, tx pgx.Tx, id int64, p employeeProfileInput) error {
	emergencyMobile := strings.TrimSpace(p.EmergencyContactMobile)
	if emergencyMobile != "" {
		parsed, err := parseHRPhone(emergencyMobile)
		if err != nil {
			return &ValidationError{Msg: "enter a valid emergency contact mobile number"}
		}
		emergencyMobile = string(parsed)
	}
	_, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET
		fathers_name = $2, date_of_birth = NULLIF($3,'')::date, gender = NULLIF($4,''), marital_status = NULLIF($5,''),
		nationality = NULLIF($6,''), is_disabled = $7, disability_type = NULLIF($8,''), blood_group = NULLIF($9,'')::hr.hr_blood_group,
		identification_mark = NULLIF($10,''), present_address = NULLIF($11,''), present_pin_code = NULLIF($12,''),
		permanent_address = NULLIF($13,''), permanent_pin_code = NULLIF($14,''), emergency_contact_name = NULLIF($15,''),
		emergency_contact_relation = NULLIF($16,''), emergency_contact_mobile = NULLIF($17,''), pf_number = NULLIF($18,''),
		aadhar_number = NULLIF($19,''), pan_number = NULLIF($20,''), account_holder_name = NULLIF($21,''),
		account_number = NULLIF($22,''), account_ifsc_code = NULLIF($23,''), account_type = NULLIF($24,''),
		qualifications = NULLIF($25,''),
		photograph_vnode_id = COALESCE($26, photograph_vnode_id),
		aadhar_vnode_id = COALESCE($27, aadhar_vnode_id),
		pan_vnode_id = COALESCE($28, pan_vnode_id),
		passport_vnode_id = COALESCE($29, passport_vnode_id),
		resume_vnode_id = COALESCE($30, resume_vnode_id),
		updated_at = now()
		WHERE id = $1`, id,
		nullable(p.FathersName), strings.TrimSpace(p.DateOfBirth), p.Gender, p.MaritalStatus, p.Nationality, p.IsDisabled,
		nullable(p.DisabilityType), nullable(p.BloodGroup), nullable(p.IdentificationMark), nullable(p.PresentAddress),
		nullable(p.PresentPinCode), nullable(p.PermanentAddress), nullable(p.PermanentPinCode), nullable(p.EmergencyContactName),
		nullable(p.EmergencyContactRel), nullable(emergencyMobile), nullable(p.PFNumber), nullable(p.AadharNumber),
		nullable(p.PANNumber), nullable(p.AccountHolderName), nullable(p.AccountNumber), nullable(p.AccountIFSCCode),
		nullable(p.AccountType), nullable(p.Qualifications),
		p.PhotographVNodeID, p.AadharVNodeID, p.PANVNodeID, p.PassportVNodeID, p.ResumeVNodeID)
	return err
}

func applyAdminEmployment(ctx context.Context, tx pgx.Tx, id int64, p employeeProfileInput) error {
	code := strings.TrimSpace(p.EmployeeCode)
	if code != "" {
		var dup int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE employee_code = $1 AND id <> $2`, code, id).Scan(&dup); err != nil {
			return err
		}
		if dup > 0 {
			return &ValidationError{Msg: "employee code already in use"}
		}
	}
	var mgr any
	if p.ManagerID != nil {
		mgr = *p.ManagerID
	}
	var sched any
	if p.ScheduleID != nil {
		sched = *p.ScheduleID
	}
	_, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET
		verified = $2,
		manager_id = $3,
		schedule_id = $4,
		employee_code = COALESCE(NULLIF($5,''), employee_code),
		date_of_joining = NULLIF($6,'')::date,
		probation_end_date = NULLIF($7,'')::date,
		base_salary = NULLIF($8,'')::numeric,
		hourly_wage = NULLIF($9,'')::numeric,
		updated_at = now()
		WHERE id = $1`, id,
		p.Verified, mgr, sched, code,
		strings.TrimSpace(p.DateOfJoining), strings.TrimSpace(p.ProbationEndDate),
		strings.TrimSpace(p.BaseSalary), strings.TrimSpace(p.HourlyWage))
	return err
}

type personInput struct {
	Name   string
	Mobile string
	Email  string
}

type employeeProfileInput struct {
	FathersName            string
	DateOfBirth            string
	Gender                 string
	MaritalStatus          string
	Nationality            string
	IsDisabled             bool
	DisabilityType         string
	BloodGroup             string
	IdentificationMark     string
	PresentAddress         string
	PresentPinCode         string
	PermanentAddress       string
	PermanentPinCode       string
	EmergencyContactName   string
	EmergencyContactRel    string
	EmergencyContactMobile string
	PFNumber               string
	AadharNumber           string
	PANNumber              string
	AccountHolderName      string
	AccountNumber          string
	AccountIFSCCode        string
	AccountType            string
	Qualifications         string
	DateOfJoining          string
	ProbationEndDate       string
	BaseSalary             string
	HourlyWage             string
	EmployeeCode           string
	Verified               bool
	ManagerID              *int64
	ScheduleID             *int64
	PhotographVNodeID      *int64
	AadharVNodeID          *int64
	PANVNodeID             *int64
	PassportVNodeID        *int64
	ResumeVNodeID          *int64
}

// sendPortalCredentialsEmail best-effort via otp.services.send_email.
func sendPortalCredentialsEmail(app *core.App, ctx context.Context, to, name, password string) {
	send, ok := app.GetItem[SendEmailFunc]("otp", "services", "send_email")
	if !ok || send == nil {
		return
	}
	body := fmt.Sprintf("Hello %s,\n\nYour portal account has been created.\n\nEmail: %s\nPassword: %s\n\nYou can sign in at the login page using these credentials.\n",
		strings.TrimSpace(name), strings.TrimSpace(to), password)
	if err := send(ctx, strings.TrimSpace(to), body); err != nil {
		// log + swallow; never roll back user creation
	}
}

var _ = usersLib.RoleUnassigned
var _ = time.Now

const maxEmployeeUploadBytes = 25 << 20

func saveEmployeeFile(ctx context.Context, app *core.App, empID, userID int64, slotName string, hdr *multipart.FileHeader, existingID *int64) (*int64, error) {
	if hdr == nil || hdr.Filename == "" {
		return existingID, nil
	}
	if app == nil {
		return existingID, errors.New("app bus missing for file upload")
	}
	f, err := hdr.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxEmployeeUploadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxEmployeeUploadBytes {
		return nil, &ValidationError{Msg: fmt.Sprintf("%s exceeds 25 MB limit", slotName)}
	}
	if existingID != nil && *existingID > 0 {
		if replaceFn, ok := app.GetItem[fsLib.ReplaceContentFunc]("filesystem", "services", "replace_content"); ok && replaceFn != nil {
			if err := replaceFn(ctx, *existingID, data); err == nil {
				return existingID, nil
			}
		}
	}
	createFn, ok := app.GetItem[fsLib.CreateFileAtFunc]("filesystem", "services", "create_file_at")
	if !ok || createFn == nil {
		return nil, errors.New("filesystem.services.create_file_at not found")
	}
	base := filepath.Base(strings.TrimSpace(hdr.Filename))
	if base == "" || base == "." || base == "/" {
		base = "upload"
	}
	filename := slotName + "_" + base
	var owner *int64
	if userID > 0 {
		owner = &userID
	}
	info, err := createFn(ctx, []string{"hr", "employees", strconv.FormatInt(empID, 10)}, filename, data, owner, nil)
	if err != nil {
		return nil, err
	}
	id := info.ID
	return &id, nil
}

func applyEmployeeUploads(ctx context.Context, app *core.App, empID, userID int64, files map[string]*multipart.FileHeader, p *employeeProfileInput, existing *Employee) error {
	if len(files) == 0 || p == nil {
		return nil
	}
	var exPhoto, exAadhar, exPAN, exPassport, exResume *int64
	if existing != nil {
		exPhoto = existing.PhotographVNodeID
		exAadhar = existing.AadharVNodeID
		exPAN = existing.PANVNodeID
		exPassport = existing.PassportVNodeID
		exResume = existing.ResumeVNodeID
	}
	var err error
	if p.PhotographVNodeID, err = saveEmployeeFile(ctx, app, empID, userID, "photograph", files["photograph"], exPhoto); err != nil {
		return err
	}
	if p.AadharVNodeID, err = saveEmployeeFile(ctx, app, empID, userID, "aadhar", files["aadhar_file"], exAadhar); err != nil {
		return err
	}
	if p.PANVNodeID, err = saveEmployeeFile(ctx, app, empID, userID, "pan", files["pan_file"], exPAN); err != nil {
		return err
	}
	if p.PassportVNodeID, err = saveEmployeeFile(ctx, app, empID, userID, "passport", files["passport_file"], exPassport); err != nil {
		return err
	}
	if p.ResumeVNodeID, err = saveEmployeeFile(ctx, app, empID, userID, "resume", files["resume_file"], exResume); err != nil {
		return err
	}
	return nil
}
