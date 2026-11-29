package lib

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
	"time"
)

// DefaultEmployeeIDFormat empty means built-in: 4-digit year of joining + %05d user id.
const DefaultEmployeeIDFormat = ""

const employeeIDFormatHint = "Go text/template rendered once when an employee is created. " +
	"Context has `employee` and `user`. Blank uses the default: 4-digit year of joining then user id padded to 5 digits. " +
	"Year uses employee.date_of_joining if set, else employee.created_at. Example: {{ .employee.name }}-{{ printf \"%05d\" .user.id }}. " +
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
	tmpl, err := template.New("employee_id_format").
		Option("missingkey=error").
		Parse(format)
	if err != nil {
		return "", &ValidationError{Msg: "invalid employee ID format: " + err.Error()}
	}
	ctx := map[string]any{
		"employee": employeeTemplateCtx(emp),
		"user":     userTemplateCtx(user),
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, ctx); err != nil {
		return "", &ValidationError{Msg: "employee ID format failed: " + err.Error()}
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
	createdAt := ""
	if e.CreatedAt != nil {
		createdAt = e.CreatedAt.Format(time.RFC3339)
	}
	return map[string]any{
		"id":             e.ID,
		"user_id":        e.UserID,
		"employee_code":  e.EmployeeCode,
		"name":           str(e.Name),
		"mobile":         str(e.Mobile),
		"email":          str(e.Email),
		"fathers_name":   str(e.FathersName),
		"date_of_birth":  date(e.DateOfBirth),
		"gender":         str(e.Gender),
		"nationality":    str(e.Nationality),
		"marital_status": str(e.MaritalStatus),
		"verified":       e.Verified,
		"created_at":     createdAt,
		// year-of-joining helper string (first 4 chars) matching `joined[:4]`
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
		"id":       u.ID,
		"name":     u.Name,
		"email":    email,
		"phone":    u.Phone,
		"role":     u.Role,
		"timezone": u.Timezone,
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
