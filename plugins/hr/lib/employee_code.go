package lib

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
	"time"

	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
)

// DefaultEmployeeIDFormat empty means built-in: 4-digit year of joining + %05d user id.
const DefaultEmployeeIDFormat = ""

const employeeIDFormatHint = "Go text/template rendered once when an employee is created. " +
	"The context has `employee` (every employee column, snake_case: id, user_id, name, mobile, email, date_of_joining, created_at, ...) " +
	"and `user` (id, name, email, phone, role, timezone, created_at, updated_at, last_login_time). " +
	"Blank uses the default: the 4-digit year of joining, then the user id padded to 5 digits. " +
	"Year uses employee.date_of_joining if set, else employee.created_at. " +
	"Example: {{ upper .employee.name }}-{{ format \"%05d\" .user.id }}. " +
	"Also available: slicing with jslice, upper, lower, trim, replace, default. " +
	"A template saved by the Rust version ({% ... %}) is converted with scripts/jinja_to_gotemplate.py. " +
	"Password material is never exposed."

// EmployeeIDFormatHint exposes the hint string.
func EmployeeIDFormatHint() string { return employeeIDFormatHint }

// RenderEmployeeCode renders an employee-ID template with Go text/template.
// Context: {"employee": <map>, "user": <map>}. Unknown keys error. Result trimmed; empty/control rejected.
func RenderEmployeeCode(format string, emp Employee, user UserSnapshot) (string, error) {
	format = strings.TrimSpace(format)
	if format == "" {
		return defaultEmployeeCode(emp, user), nil
	}
	if err := financecommon.RejectJinjaStatements(format); err != nil {
		return "", &ValidationError{Msg: "invalid employee ID format: " + err.Error()}
	}
	tmpl, err := template.New("employee_id_format").
		Option("missingkey=error").
		Funcs(financecommon.PDFFuncs(financecommon.PDFFuncOptions{})).
		Parse(format)
	if err != nil {
		return "", &ValidationError{Msg: financecommon.JinjaHintError(format, fmt.Errorf("invalid employee ID format: %w", err)).Error()}
	}
	ctx := map[string]any{
		"employee": employeeTemplateCtx(emp),
		"user":     userTemplateCtx(user),
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, ctx); err != nil {
		return "", &ValidationError{Msg: financecommon.JinjaHintError(format, fmt.Errorf("employee ID format failed: %w", err)).Error()}
	}
	code := strings.TrimSpace(buf.String())
	if code == "" {
		return "", &ValidationError{Msg: "employee ID format rendered an empty code"}
	}
	if strings.ContainsAny(code, "\n\r\t") || hasControl(code) {
		return "", &ValidationError{Msg: "employee ID format rendered a code containing a line break or control character"}
	}
	return code, nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func defaultEmployeeCode(emp Employee, user UserSnapshot) string {
	year := time.Now().Year()
	if emp.DateOfJoining != nil {
		year = emp.DateOfJoining.Year()
	} else if emp.CreatedAt != nil {
		year = emp.CreatedAt.Year()
	}
	return fmt.Sprintf("%04d%05d", year, user.ID)
}

// employeeTemplateCtx is the `employee` object: every column under its
// snake_case name, as the Rust entity serialized. Dates are ISO strings, times
// HH:MM:SS, and an unset text or date field is "" (an unset id is nil).
func employeeTemplateCtx(e Employee) map[string]any {
	str := func(p *string) string {
		if p != nil {
			return *p
		}
		return ""
	}
	date := func(t *time.Time) string {
		if t != nil {
			return t.Format("2006-01-02")
		}
		return ""
	}
	clock := func(t *time.Time) string {
		if t != nil {
			return t.Format("15:04:05")
		}
		return ""
	}
	stamp := func(t *time.Time) string {
		if t != nil {
			return t.Format(time.RFC3339)
		}
		return ""
	}
	id := func(p *int64) any {
		if p != nil {
			return *p
		}
		return nil
	}
	var disabled any
	if e.IsDisabled != nil {
		disabled = *e.IsDisabled
	}
	return map[string]any{
		"id":                         e.ID,
		"created_at":                 stamp(e.CreatedAt),
		"updated_at":                 stamp(e.UpdatedAt),
		"user_id":                    e.UserID,
		"employee_code":              e.EmployeeCode,
		"manager_id":                 id(e.ManagerID),
		"name":                       str(e.Name),
		"mobile":                     str(e.Mobile),
		"email":                      str(e.Email),
		"verified":                   e.Verified,
		"fathers_name":               str(e.FathersName),
		"date_of_birth":              date(e.DateOfBirth),
		"gender":                     str(e.Gender),
		"marital_status":             str(e.MaritalStatus),
		"nationality":                str(e.Nationality),
		"is_disabled":                disabled,
		"disability_type":            str(e.DisabilityType),
		"photograph_vnode_id":        id(e.PhotographVNodeID),
		"blood_group":                str(e.BloodGroup),
		"identification_mark":        str(e.IdentificationMark),
		"present_address":            str(e.PresentAddress),
		"present_pin_code":           str(e.PresentPinCode),
		"permanent_address":          str(e.PermanentAddress),
		"permanent_pin_code":         str(e.PermanentPinCode),
		"emergency_contact_name":     str(e.EmergencyContactName),
		"emergency_contact_relation": str(e.EmergencyContactRelation),
		"emergency_contact_mobile":   str(e.EmergencyContactMobile),
		"pf_number":                  str(e.PFNumber),
		"aadhar_number":              str(e.AadharNumber),
		"pan_number":                 str(e.PANNumber),
		"aadhar_vnode_id":            id(e.AadharVNodeID),
		"pan_vnode_id":               id(e.PANVNodeID),
		"passport_vnode_id":          id(e.PassportVNodeID),
		"account_holder_name":        str(e.AccountHolderName),
		"account_number":             str(e.AccountNumber),
		"account_ifsc_code":          str(e.AccountIFSCCode),
		"account_type":               str(e.AccountType),
		"qualifications":             str(e.Qualifications),
		"date_of_joining":            date(e.DateOfJoining),
		"probation_end_date":         date(e.ProbationEndDate),
		"work_start":                 clock(e.WorkStart),
		"work_end":                   clock(e.WorkEnd),
		"base_salary":                str(e.BaseSalary),
		"hourly_wage":                str(e.HourlyWage),
		// joined is the year of joining as text, a shortcut for joined[:4].
		"joined": joinedYear(e),
	}
}

func joinedYear(e Employee) string {
	var t *time.Time
	if e.DateOfJoining != nil {
		t = e.DateOfJoining
	} else if e.CreatedAt != nil {
		t = e.CreatedAt
	}
	if t == nil {
		return fmt.Sprintf("%04d", time.Now().Year())
	}
	return fmt.Sprintf("%04d", t.Year())
}

func userTemplateCtx(u UserSnapshot) map[string]any {
	email := ""
	if u.Email != nil {
		email = *u.Email
	}
	// password_hash / password_salt are NEVER exposed
	return map[string]any{
		"id":              u.ID,
		"name":            u.Name,
		"email":           email,
		"phone":           u.Phone,
		"role":            u.Role,
		"timezone":        u.Timezone,
		"created_at":      "",
		"updated_at":      "",
		"last_login_time": "",
	}
}

// validateEmployeeIDFormat checks a template renders on sample data.
func validateEmployeeIDFormat(format string) error {
	if strings.TrimSpace(format) == "" {
		return nil
	}
	_, err := RenderEmployeeCode(format, sampleEmployeeForValidation(), sampleUserForValidation())
	return err
}

func sampleEmployeeForValidation() Employee {
	name := "Sample"
	joined := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	return Employee{ID: 1, UserID: 1, Name: &name, DateOfJoining: &joined, CreatedAt: &joined}
}

func sampleUserForValidation() UserSnapshot {
	return UserSnapshot{ID: 1, Name: "Sample", Role: roleUnassignedName}
}

const roleUnassignedName = "unassigned"
