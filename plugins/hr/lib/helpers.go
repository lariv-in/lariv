package lib

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func phoneStr(p *pgdb.PhoneNumber) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

func dateStr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

func timeStr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("15:04")
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return ""
}

func displayName(e Employee) string {
	if e.Name != nil && *e.Name != "" {
		return *e.Name
	}
	return "Employee " + itoa64(e.ID)
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }

func vnodeDownloadHref(id *int64) string {
	if id == nil || *id <= 0 {
		return ""
	}
	return "/dashboard/filesystem/" + itoa64(*id) + "/download"
}

func employeeValuesFromModel(e Employee) fragments.EmployeeValues {
	disabled := false
	if e.IsDisabled != nil {
		disabled = *e.IsDisabled
	}
	mgr := ""
	if e.ManagerID != nil {
		mgr = itoa64(*e.ManagerID)
	}
	sched := ""
	if e.ScheduleID != nil {
		sched = itoa64(*e.ScheduleID)
	}
	return fragments.EmployeeValues{
		Name: str(e.Name), Mobile: phoneStr(e.Mobile), Email: str(e.Email),
		FathersName: str(e.FathersName), DateOfBirth: dateStr(e.DateOfBirth), Gender: str(e.Gender),
		MaritalStatus: str(e.MaritalStatus), Nationality: str(e.Nationality), IsDisabled: disabled, DisabilityType: str(e.DisabilityType),
		BloodGroup: str(e.BloodGroup), IdentificationMark: str(e.IdentificationMark),
		PresentAddress: str(e.PresentAddress), PresentPinCode: str(e.PresentPinCode),
		PermanentAddress: str(e.PermanentAddress), PermanentPinCode: str(e.PermanentPinCode),
		EmergencyContactName: str(e.EmergencyContactName), EmergencyContactRelation: str(e.EmergencyContactRelation), EmergencyContactMobile: phoneStr(e.EmergencyContactMobile),
		PFNumber: str(e.PFNumber), AadharNumber: str(e.AadharNumber), PANNumber: str(e.PANNumber),
		AccountHolderName: str(e.AccountHolderName), AccountNumber: str(e.AccountNumber), AccountIFSCCode: str(e.AccountIFSCCode), AccountType: str(e.AccountType),
		Qualifications: str(e.Qualifications), Verified: e.Verified,
		DateOfJoining: dateStr(e.DateOfJoining), ProbationEndDate: dateStr(e.ProbationEndDate), ScheduleID: sched,
		BaseSalary: trimDecimal(str(e.BaseSalary)), HourlyWage: trimDecimal(str(e.HourlyWage)), ManagerID: mgr, EmployeeCode: e.EmployeeCode,
		PhotographHref: vnodeDownloadHref(e.PhotographVNodeID),
		AadharHref:     vnodeDownloadHref(e.AadharVNodeID),
		PANHref:        vnodeDownloadHref(e.PANVNodeID),
		PassportHref:   vnodeDownloadHref(e.PassportVNodeID),
		ResumeHref:     vnodeDownloadHref(e.ResumeVNodeID),
	}
}

func employeeValuesFromVals(vals url.Values) fragments.EmployeeValues {
	return fragments.EmployeeValues{
		Name: first(vals, "name"), Mobile: first(vals, "mobile"), Email: first(vals, "email"),
		UserID: first(vals, "user_id"),
		FathersName: first(vals, "fathers_name"), DateOfBirth: first(vals, "date_of_birth"), Gender: first(vals, "gender"),
		MaritalStatus: first(vals, "marital_status"), Nationality: first(vals, "nationality"), IsDisabled: checkbox(vals, "is_disabled"),
		DisabilityType: first(vals, "disability_type"), BloodGroup: first(vals, "blood_group"), IdentificationMark: first(vals, "identification_mark"),
		PresentAddress: first(vals, "present_address"), PresentPinCode: first(vals, "present_pin_code"),
		PermanentAddress: first(vals, "permanent_address"), PermanentPinCode: first(vals, "permanent_pin_code"),
		EmergencyContactName: first(vals, "emergency_contact_name"), EmergencyContactRelation: first(vals, "emergency_contact_relation"), EmergencyContactMobile: first(vals, "emergency_contact_mobile"),
		PFNumber: first(vals, "pf_number"), AadharNumber: first(vals, "aadhar_number"), PANNumber: first(vals, "pan_number"),
		AccountHolderName: first(vals, "account_holder_name"), AccountNumber: first(vals, "account_number"), AccountIFSCCode: first(vals, "account_ifsc_code"), AccountType: first(vals, "account_type"),
		Qualifications: first(vals, "qualifications"), Verified: checkbox(vals, "verified"),
		DateOfJoining: first(vals, "date_of_joining"), ProbationEndDate: first(vals, "probation_end_date"),
		ScheduleID: first(vals, "schedule_id"),
		BaseSalary: first(vals, "base_salary"), HourlyWage: first(vals, "hourly_wage"),
		ManagerID: first(vals, "manager_id"), EmployeeCode: first(vals, "employee_code"),
	}
}

func employeeDetailFields(e Employee) []fragments.Field {
	f := []fragments.Field{
		{Label: "Employee code", Value: e.EmployeeCode},
		{Label: "Mobile", Value: phoneStr(e.Mobile)},
		{Label: "Email", Value: str(e.Email)},
		{Label: "Verified", Value: boolLabel(e.Verified)},
		{Label: "Father's name", Value: str(e.FathersName)},
		{Label: "Date of birth", Value: dateStr(e.DateOfBirth)},
		{Label: "Gender", Value: str(e.Gender)},
		{Label: "Marital status", Value: str(e.MaritalStatus)},
		{Label: "Nationality", Value: str(e.Nationality)},
		{Label: "Blood group", Value: str(e.BloodGroup)},
		{Label: "Present address", Value: str(e.PresentAddress)},
		{Label: "Emergency contact", Value: str(e.EmergencyContactName)},
		{Label: "Qualifications", Value: str(e.Qualifications)},
		{Label: "Date of joining", Value: dateStr(e.DateOfJoining)},
	}
	if href := vnodeDownloadHref(e.PhotographVNodeID); href != "" {
		f = append(f, fragments.Field{Label: "Photograph", Value: "Download", Href: href})
	}
	if href := vnodeDownloadHref(e.AadharVNodeID); href != "" {
		f = append(f, fragments.Field{Label: "Aadhar document", Value: "Download", Href: href})
	}
	if href := vnodeDownloadHref(e.PANVNodeID); href != "" {
		f = append(f, fragments.Field{Label: "PAN document", Value: "Download", Href: href})
	}
	if href := vnodeDownloadHref(e.PassportVNodeID); href != "" {
		f = append(f, fragments.Field{Label: "Passport document", Value: "Download", Href: href})
	}
	if href := vnodeDownloadHref(e.ResumeVNodeID); href != "" {
		f = append(f, fragments.Field{Label: "Resume", Value: "Download", Href: href})
	}
	return f
}

func trimDecimal(s string) string {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

func employeeDetailFieldsWithDB(ctx context.Context, pool *pgxpool.Pool, e Employee) []fragments.Field {
	f := employeeDetailFields(e)
	if p := dateStr(e.ProbationEndDate); p != "" {
		f = append(f, fragments.Field{Label: "Probation end", Value: p})
	}
	schedLabel := "Company default"
	if e.ScheduleID != nil && *e.ScheduleID > 0 && pool != nil {
		var name string
		if err := pool.QueryRow(ctx, `SELECT name FROM hr_holidays.hr_work_schedules WHERE id = $1`, *e.ScheduleID).Scan(&name); err == nil && name != "" {
			schedLabel = name
		} else {
			schedLabel = "#" + itoa64(*e.ScheduleID)
		}
	}
	f = append(f, fragments.Field{Label: "Work schedule", Value: schedLabel})
	if e.ManagerID != nil && *e.ManagerID > 0 && pool != nil {
		var mgr string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(e.name,''), NULLIF(u.name,''), NULLIF(u.email,''), u.id::text) FROM users.users u LEFT JOIN hr.hr_employees e ON e.user_id = u.id WHERE u.id = $1`, *e.ManagerID).Scan(&mgr); err == nil && mgr != "" {
			f = append(f, fragments.Field{Label: "Manager", Value: mgr})
		}
	}
	if b := trimDecimal(str(e.BaseSalary)); b != "" {
		f = append(f, fragments.Field{Label: "Base salary", Value: b})
	}
	if h := trimDecimal(str(e.HourlyWage)); h != "" {
		f = append(f, fragments.Field{Label: "Hourly wage", Value: h})
	}
	return f
}

func boolLabel(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

func userPickerPath(app *core.App, forID string) string {
	if app == nil {
		return ""
	}
	p, err := httplib.Path(app, "users", "select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", forID)
}

func userDisplayLabel(ctx context.Context, pool *pgxpool.Pool, rawID string) string {
	id, err := parseInt64(rawID)
	if err != nil || id <= 0 {
		return ""
	}
	var label string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(e.name,''), NULLIF(u.name,''), NULLIF(u.email,''), u.id::text) FROM users.users u LEFT JOIN hr.hr_employees e ON e.user_id = u.id WHERE u.id = $1`, id).Scan(&label); err != nil {
		return ""
	}
	return label
}

func employeeFormMain(app *core.App, title, action string, v fragments.EmployeeValues, errMsg string, isCreate, canAdmin bool) templ.Component {
	var managerHref string
	var userHref string
	var schedules []fragments.ScheduleOption
	if canAdmin && app != nil {
		managerHref = userPickerPath(app, "manager_id")
		if isCreate {
			userHref = userPickerPath(app, "user_id")
		}
		if pool, err := poolOf(app); err == nil {
			if v.ManagerID != "" && v.ManagerDisplay == "" {
				v.ManagerDisplay = userDisplayLabel(context.Background(), pool, v.ManagerID)
			}
			if v.UserID != "" && v.UserDisplay == "" {
				v.UserDisplay = userDisplayLabel(context.Background(), pool, v.UserID)
			}
			if rs, err := pool.Query(context.Background(), `SELECT id, name, is_default FROM hr_holidays.hr_work_schedules ORDER BY is_default DESC, id ASC`); err == nil {
				for rs.Next() {
					var id int64
					var name string
					var isDef bool
					if err := rs.Scan(&id, &name, &isDef); err == nil {
						if isDef && !strings.EqualFold(strings.TrimSpace(name), "Default") {
							name += " (Default)"
						}
						schedules = append(schedules, fragments.ScheduleOption{ID: strconv.FormatInt(id, 10), Label: name})
					}
				}
				rs.Close()
			}
		}
	}
	return fragments.EmployeeForm(fragments.EmployeeFormView{Title: title, Action: action, Error: errMsg, E: v, IsCreate: isCreate, CanEditAdmin: canAdmin, ManagerHref: managerHref, UserHref: userHref, Schedules: schedules})
}

func profileFromVals(vals url.Values) employeeProfileInput {
	var mgr *int64
	if ms := strings.TrimSpace(first(vals, "manager_id")); ms != "" {
		if n, err := parseInt64(ms); err == nil {
			mgr = &n
		}
	}
	var sched *int64
	if ss := strings.TrimSpace(first(vals, "schedule_id")); ss != "" {
		if n, err := parseInt64(ss); err == nil && n > 0 {
			sched = &n
		}
	}
	return employeeProfileInput{
		FathersName: first(vals, "fathers_name"), DateOfBirth: first(vals, "date_of_birth"), Gender: first(vals, "gender"),
		MaritalStatus: first(vals, "marital_status"), Nationality: first(vals, "nationality"), IsDisabled: checkbox(vals, "is_disabled"),
		DisabilityType: first(vals, "disability_type"), BloodGroup: first(vals, "blood_group"), IdentificationMark: first(vals, "identification_mark"),
		PresentAddress: first(vals, "present_address"), PresentPinCode: first(vals, "present_pin_code"),
		PermanentAddress: first(vals, "permanent_address"), PermanentPinCode: first(vals, "permanent_pin_code"),
		EmergencyContactName: first(vals, "emergency_contact_name"), EmergencyContactRel: first(vals, "emergency_contact_relation"), EmergencyContactMobile: first(vals, "emergency_contact_mobile"),
		PFNumber: first(vals, "pf_number"), AadharNumber: first(vals, "aadhar_number"), PANNumber: first(vals, "pan_number"),
		AccountHolderName: first(vals, "account_holder_name"), AccountNumber: first(vals, "account_number"), AccountIFSCCode: first(vals, "account_ifsc_code"), AccountType: first(vals, "account_type"),
		Qualifications: first(vals, "qualifications"),
		DateOfJoining:  first(vals, "date_of_joining"), ProbationEndDate: first(vals, "probation_end_date"),
		BaseSalary: first(vals, "base_salary"), HourlyWage: first(vals, "hourly_wage"),
		EmployeeCode: first(vals, "employee_code"), Verified: checkbox(vals, "verified"), ManagerID: mgr, ScheduleID: sched,
	}
}

func parseInt64(s string) (int64, error) { return strconv.ParseInt(s, 10, 64) }
