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

func normalizeIFSC(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func syncEmployeeBankAccount(ctx context.Context, tx pgx.Tx, empID int64, rawName, rawNumber, rawIFSC string) error {
	name := strings.TrimSpace(rawName)
	number := strings.TrimSpace(rawNumber)
	ifsc := normalizeIFSC(rawIFSC)

	if name == "" && number == "" && ifsc == "" {
		_, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET bank_account_id = NULL WHERE id = $1`, empID)
		return err
	}
	if name == "" {
		return &ValidationError{Msg: "bank account name is required"}
	}
	if number == "" {
		return &ValidationError{Msg: "bank account number is required"}
	}
	if ifsc == "" {
		return &ValidationError{Msg: "bank IFSC code is required"}
	}
	var ifscExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM bank_accounts.banks WHERE ifsc = $1)`, ifsc).Scan(&ifscExists); err != nil {
		return err
	}
	if !ifscExists {
		return &ValidationError{Msg: fmt.Sprintf("bank IFSC %s not found", ifsc)}
	}

	var bankAccountID *int64
	if err := tx.QueryRow(ctx, `SELECT bank_account_id FROM hr.hr_employees WHERE id = $1`, empID).Scan(&bankAccountID); err != nil {
		return err
	}
	if bankAccountID != nil && *bankAccountID > 0 {
		tag, err := tx.Exec(ctx, `
			UPDATE bank_accounts.bank_accounts
			SET updated_at = now(), name = $2, account_number = $3, ifsc_code = $4
			WHERE id = $1`, *bankAccountID, name, number, ifsc)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			return nil
		}
	}
	var newID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO bank_accounts.bank_accounts (created_at, updated_at, name, account_number, ifsc_code)
		VALUES (now(), now(), $1, $2, $3)
		RETURNING id`, name, number, ifsc).Scan(&newID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET bank_account_id = $2 WHERE id = $1`, empID, newID)
	return err
}

func defaultEmployeeAddressLabel(userName string, empID int64, kind string) string {
	base := strings.TrimSpace(userName)
	if base == "" {
		base = fmt.Sprintf("Employee %d", empID)
	}
	return base + " — " + kind
}

func syncEmployeeAddress(ctx context.Context, tx pgx.Tx, empID int64, idCol, defaultLabel, rawLine1, rawLine2, rawLandmark, rawCity, rawPin, kindLabel string) error {
	line1 := strings.TrimSpace(rawLine1)
	line2 := strings.TrimSpace(rawLine2)
	landmark := strings.TrimSpace(rawLandmark)
	city := strings.TrimSpace(rawCity)
	pin := strings.TrimSpace(rawPin)

	if line1 == "" && line2 == "" && landmark == "" && city == "" && pin == "" {
		_, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE hr.hr_employees SET %s = NULL WHERE id = $1`, idCol), empID)
		return err
	}
	if line1 == "" {
		return &ValidationError{Msg: fmt.Sprintf("%s address line 1 is required", kindLabel)}
	}
	if pin == "" {
		return &ValidationError{Msg: fmt.Sprintf("%s pin code is required", kindLabel)}
	}
	var pinExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM addresses.pin_codes WHERE pincode = $1)`, pin).Scan(&pinExists); err != nil {
		return err
	}
	if !pinExists {
		return &ValidationError{Msg: fmt.Sprintf("%s pin code %s not found", kindLabel, pin)}
	}

	var addrID *int64
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT %s FROM hr.hr_employees WHERE id = $1`, idCol), empID).Scan(&addrID); err != nil {
		return err
	}
	if addrID != nil && *addrID > 0 {
		tag, err := tx.Exec(ctx, `
			UPDATE addresses.addresses
			SET updated_at = now(), line_1 = $2, line_2 = $3, landmark = $4, city = $5, pincode = $6
			WHERE id = $1`, *addrID, line1, nullable(line2), nullable(landmark), nullable(city), pin)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			return nil
		}
	}
	var newID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO addresses.addresses (created_at, updated_at, label, line_1, line_2, landmark, city, pincode)
		VALUES (now(), now(), $1, $2, $3, $4, $5, $6)
		RETURNING id`, defaultLabel, line1, nullable(line2), nullable(landmark), nullable(city), pin).Scan(&newID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE hr.hr_employees SET %s = $2 WHERE id = $1`, idCol), empID, newID)
	return err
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
	if err := syncEmployeeBankAccount(ctx, tx, id, p.AccountHolderName, p.AccountNumber, p.AccountIFSCCode); err != nil {
		return err
	}
	var userName string
	_ = tx.QueryRow(ctx, `SELECT COALESCE(u.name, '') FROM hr.hr_employees e LEFT JOIN users.users u ON u.id = e.user_id WHERE e.id = $1`, id).Scan(&userName)
	if err := syncEmployeeAddress(ctx, tx, id, "present_address_id", defaultEmployeeAddressLabel(userName, id, "Present"),
		p.PresentAddress, p.PresentAddressLine2, p.PresentAddressLandmark, p.PresentAddressCity, p.PresentPinCode, "present"); err != nil {
		return err
	}
	if err := syncEmployeeAddress(ctx, tx, id, "permanent_address_id", defaultEmployeeAddressLabel(userName, id, "Permanent"),
		p.PermanentAddress, p.PermanentAddressLine2, p.PermanentAddressLandmark, p.PermanentAddressCity, p.PermanentPinCode, "permanent"); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET
		fathers_name = $2, date_of_birth = NULLIF($3,'')::date, gender = NULLIF($4,''), marital_status = NULLIF($5,''),
		nationality = NULLIF($6,''), is_disabled = $7, disability_type = NULLIF($8,''), blood_group = NULLIF($9,'')::hr.hr_blood_group,
		identification_mark = NULLIF($10,''), emergency_contact_name = NULLIF($11,''),
		emergency_contact_relation = NULLIF($12,''), emergency_contact_mobile = NULLIF($13,''), pf_number = NULLIF($14,''),
		aadhar_number = NULLIF($15,''), pan_number = NULLIF($16,''), account_type = NULLIF($17,''),
		qualifications = NULLIF($18,''),
		photograph_vnode_id = COALESCE($19, photograph_vnode_id),
		aadhar_vnode_id = COALESCE($20, aadhar_vnode_id),
		pan_vnode_id = COALESCE($21, pan_vnode_id),
		passport_vnode_id = COALESCE($22, passport_vnode_id),
		resume_vnode_id = COALESCE($23, resume_vnode_id),
		updated_at = now()
		WHERE id = $1`, id,
		nullable(p.FathersName), strings.TrimSpace(p.DateOfBirth), p.Gender, p.MaritalStatus, p.Nationality, p.IsDisabled,
		nullable(p.DisabilityType), nullable(p.BloodGroup), nullable(p.IdentificationMark), nullable(p.EmergencyContactName),
		nullable(p.EmergencyContactRel), nullable(emergencyMobile), nullable(p.PFNumber), nullable(p.AadharNumber),
		nullable(p.PANNumber), nullable(p.AccountType), nullable(p.Qualifications),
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
		net_monthly_salary_before_tax = NULLIF($9,'')::numeric,
		hourly_wage = NULLIF($10,'')::numeric,
		updated_at = now()
		WHERE id = $1`, id,
		p.Verified, mgr, sched, code,
		strings.TrimSpace(p.DateOfJoining), strings.TrimSpace(p.ProbationEndDate),
		strings.TrimSpace(p.BaseSalary), strings.TrimSpace(p.NetMonthlySalaryBeforeTax), strings.TrimSpace(p.HourlyWage))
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
	PresentAddress           string
	PresentAddressLine2      string
	PresentAddressLandmark   string
	PresentAddressCity       string
	PresentPinCode           string
	PermanentAddress         string
	PermanentAddressLine2    string
	PermanentAddressLandmark string
	PermanentAddressCity     string
	PermanentPinCode         string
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
	BaseSalary                string
	NetMonthlySalaryBeforeTax string
	HourlyWage                string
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
