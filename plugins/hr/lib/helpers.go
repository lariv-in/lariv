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
	addresseslib "github.com/lariv-in/lariv/plugins/addresses/lib"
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
	if e.User.Name != "" {
		return e.User.Name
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
		UserID: itoa64(e.UserID), UserDisplay: e.User.Name,
		Name: e.User.Name, Mobile: string(e.User.Phone), Email: str(e.User.Email),
		FathersName: str(e.FathersName), DateOfBirth: dateStr(e.DateOfBirth), Gender: str(e.Gender),
		MaritalStatus: str(e.MaritalStatus), Nationality: str(e.Nationality), IsDisabled: disabled, DisabilityType: str(e.DisabilityType),
		BloodGroup: str(e.BloodGroup), IdentificationMark: str(e.IdentificationMark),
		PresentAddress: str(e.PresentAddress), PresentAddressLine2: e.PresentAddr.Line2, PresentAddressLandmark: e.PresentAddr.Landmark, PresentAddressCity: e.PresentAddr.City,
		PresentPinCode: str(e.PresentPinCode), PresentPinCodeDisplay: formatPinCodeLabel(e.PresentAddr.PinCode, e.PresentAddr.District, e.PresentAddr.StateName),
		PermanentAddress: str(e.PermanentAddress), PermanentAddressLine2: e.PermanentAddr.Line2, PermanentAddressLandmark: e.PermanentAddr.Landmark, PermanentAddressCity: e.PermanentAddr.City,
		PermanentPinCode: str(e.PermanentPinCode), PermanentPinCodeDisplay: formatPinCodeLabel(e.PermanentAddr.PinCode, e.PermanentAddr.District, e.PermanentAddr.StateName),
		EmergencyContactName: str(e.EmergencyContactName), EmergencyContactRelation: str(e.EmergencyContactRelation), EmergencyContactMobile: phoneStr(e.EmergencyContactMobile),
		PFNumber: str(e.PFNumber), AadharNumber: str(e.AadharNumber), PANNumber: str(e.PANNumber),
		AccountHolderName: str(e.AccountHolderName), AccountNumber: str(e.AccountNumber), AccountIFSCCode: str(e.AccountIFSCCode),
		AccountIFSCDisplay: formatBankLabel(e.BankAccount.IfscCode, e.BankAccount.BankName, e.BankAccount.BranchName),
		AccountType:        str(e.AccountType),
		Qualifications: str(e.Qualifications), Verified: e.Verified,
		DateOfJoining: dateStr(e.DateOfJoining), ProbationEndDate: dateStr(e.ProbationEndDate), ScheduleID: sched,
		BaseSalary: trimDecimal(str(e.BaseSalary)), NetMonthlySalaryBeforeTax: trimDecimal(str(e.NetMonthlySalaryBeforeTax)), HourlyWage: trimDecimal(str(e.HourlyWage)), ManagerID: mgr, EmployeeCode: e.EmployeeCode,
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
		PresentAddress: first(vals, "present_address"), PresentAddressLine2: first(vals, "present_address_line_2"), PresentAddressLandmark: first(vals, "present_address_landmark"), PresentAddressCity: first(vals, "present_address_city"), PresentPinCode: first(vals, "present_pin_code"),
		PermanentAddress: first(vals, "permanent_address"), PermanentAddressLine2: first(vals, "permanent_address_line_2"), PermanentAddressLandmark: first(vals, "permanent_address_landmark"), PermanentAddressCity: first(vals, "permanent_address_city"), PermanentPinCode: first(vals, "permanent_pin_code"),
		EmergencyContactName: first(vals, "emergency_contact_name"), EmergencyContactRelation: first(vals, "emergency_contact_relation"), EmergencyContactMobile: first(vals, "emergency_contact_mobile"),
		PFNumber: first(vals, "pf_number"), AadharNumber: first(vals, "aadhar_number"), PANNumber: first(vals, "pan_number"),
		AccountHolderName: first(vals, "account_holder_name"), AccountNumber: first(vals, "account_number"), AccountIFSCCode: first(vals, "account_ifsc_code"), AccountType: first(vals, "account_type"),
		Qualifications: first(vals, "qualifications"), Verified: checkbox(vals, "verified"),
		DateOfJoining: first(vals, "date_of_joining"), ProbationEndDate: first(vals, "probation_end_date"),
		ScheduleID: first(vals, "schedule_id"),
		BaseSalary: first(vals, "base_salary"), NetMonthlySalaryBeforeTax: first(vals, "net_monthly_salary_before_tax"), HourlyWage: first(vals, "hourly_wage"),
		ManagerID: first(vals, "manager_id"), EmployeeCode: first(vals, "employee_code"),
	}
}

func employeeDetailFields(e Employee) []fragments.Field {
	f := []fragments.Field{
		{Label: "Employee code", Value: e.EmployeeCode},
		{Label: "Mobile", Value: string(e.User.Phone)},
		{Label: "Email", Value: str(e.User.Email)},
		{Label: "Verified", Value: boolLabel(e.Verified)},
		{Label: "Father's name", Value: str(e.FathersName)},
		{Label: "Date of birth", Value: dateStr(e.DateOfBirth)},
		{Label: "Gender", Value: str(e.Gender)},
		{Label: "Marital status", Value: str(e.MaritalStatus)},
		{Label: "Nationality", Value: str(e.Nationality)},
		{Label: "Blood group", Value: str(e.BloodGroup)},
		{Label: "Present address", Value: formatFullAddress(e.PresentAddr)},
		{Label: "Permanent address", Value: formatFullAddress(e.PermanentAddr)},
		{Label: "Emergency contact", Value: str(e.EmergencyContactName)},
		{Label: "Bank account name", Value: str(e.AccountHolderName)},
		{Label: "Bank account number", Value: str(e.AccountNumber)},
		{Label: "Bank IFSC", Value: formatBankLabel(e.BankAccount.IfscCode, e.BankAccount.BankName, e.BankAccount.BranchName)},
		{Label: "Account type", Value: str(e.AccountType)},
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
		if err := pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(u.name,''), NULLIF(u.email,''), u.id::text) FROM users.users u WHERE u.id = $1`, *e.ManagerID).Scan(&mgr); err == nil && mgr != "" {
			f = append(f, fragments.Field{Label: "Manager", Value: mgr})
		}
	}
	if b := trimDecimal(str(e.BaseSalary)); b != "" {
		f = append(f, fragments.Field{Label: "Base salary", Value: b})
	}
	if n := trimDecimal(str(e.NetMonthlySalaryBeforeTax)); n != "" {
		f = append(f, fragments.Field{Label: "Net monthly salary before tax", Value: n})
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
	if err := pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(u.name,''), NULLIF(u.email,''), u.id::text) FROM users.users u WHERE u.id = $1`, id).Scan(&label); err != nil {
		return ""
	}
	return label
}

func formatBankLabel(ifsc, bank, branch string) string {
	ifsc = strings.TrimSpace(ifsc)
	bank = strings.TrimSpace(bank)
	branch = strings.TrimSpace(branch)
	switch {
	case ifsc == "":
		return ""
	case bank == "" && branch == "":
		return ifsc
	case branch == "":
		return ifsc + " — " + bank
	case bank == "":
		return ifsc + " — " + branch
	default:
		return ifsc + " — " + bank + " / " + branch
	}
}

func ifscPickerPath(app *core.App, forID string) string {
	if app == nil {
		return ""
	}
	p, err := httplib.Path(app, "bank_accounts", "bank_select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", forID)
}

func bankIFSCDisplayLabel(ctx context.Context, pool *pgxpool.Pool, rawIFSC string) string {
	ifsc := normalizeIFSC(rawIFSC)
	if ifsc == "" || pool == nil {
		return ""
	}
	var bank, branch string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(bank_name, ''), COALESCE(branch_name, '') FROM bank_accounts.banks WHERE ifsc = $1`, ifsc).Scan(&bank, &branch); err != nil {
		return ifsc
	}
	return formatBankLabel(ifsc, bank, branch)
}

func formatPinCodeLabel(pin, district, state string) string {
	pin = strings.TrimSpace(pin)
	district = strings.TrimSpace(district)
	state = strings.TrimSpace(state)
	switch {
	case pin == "":
		return ""
	case district == "" && state == "":
		return pin
	case state == "":
		return pin + " — " + district
	case district == "":
		return pin + " — " + state
	default:
		return pin + " — " + district + ", " + state
	}
}

func formatFullAddress(a addresseslib.Address) string {
	var parts []string
	for _, s := range []string{a.Line1, a.Line2, a.Landmark, a.City} {
		if t := strings.TrimSpace(s); t != "" {
			parts = append(parts, t)
		}
	}
	res := strings.Join(parts, ", ")
	if pin := strings.TrimSpace(a.PinCode); pin != "" {
		if res != "" {
			res += " - " + pin
		} else {
			res = pin
		}
	}
	return res
}

func pinCodePickerPath(app *core.App, forID string) string {
	if app == nil {
		return ""
	}
	p, err := httplib.Path(app, "addresses", "pin_code_select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", forID)
}

func pinCodeDisplayLabel(ctx context.Context, pool *pgxpool.Pool, rawPin string) string {
	pin := strings.TrimSpace(rawPin)
	if pin == "" || pool == nil {
		return ""
	}
	var district, state string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(district, ''), COALESCE(state_name, '') FROM addresses.pin_codes WHERE pincode = $1`, pin).Scan(&district, &state); err != nil {
		return pin
	}
	return formatPinCodeLabel(pin, district, state)
}

func employeeFormMain(app *core.App, title, action string, v fragments.EmployeeValues, errMsg string, isCreate, canAdmin bool) templ.Component {
	var managerHref string
	var userHref string
	var ifscPickerHref string
	var presentPinHref string
	var permanentPinHref string
	var schedules []fragments.ScheduleOption
	if app != nil {
		ifscPickerHref = ifscPickerPath(app, "account_ifsc_code")
		presentPinHref = pinCodePickerPath(app, "present_pin_code")
		permanentPinHref = pinCodePickerPath(app, "permanent_pin_code")
		if pool, err := poolOf(app); err == nil {
			if v.UserID != "" && v.UserDisplay == "" {
				v.UserDisplay = userDisplayLabel(context.Background(), pool, v.UserID)
			}
			if v.AccountIFSCCode != "" && v.AccountIFSCDisplay == "" {
				v.AccountIFSCDisplay = bankIFSCDisplayLabel(context.Background(), pool, v.AccountIFSCCode)
			}
			if v.PresentPinCode != "" && v.PresentPinCodeDisplay == "" {
				v.PresentPinCodeDisplay = pinCodeDisplayLabel(context.Background(), pool, v.PresentPinCode)
			}
			if v.PermanentPinCode != "" && v.PermanentPinCodeDisplay == "" {
				v.PermanentPinCodeDisplay = pinCodeDisplayLabel(context.Background(), pool, v.PermanentPinCode)
			}
			if canAdmin {
				managerHref = userPickerPath(app, "manager_id")
				userHref = userPickerPath(app, "user_id")
				if v.ManagerID != "" && v.ManagerDisplay == "" {
					v.ManagerDisplay = userDisplayLabel(context.Background(), pool, v.ManagerID)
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
	}
	return fragments.EmployeeForm(fragments.EmployeeFormView{
		Title: title, Action: action, Error: errMsg, E: v, IsCreate: isCreate, CanEditAdmin: canAdmin,
		ManagerHref: managerHref, UserHref: userHref, IFSCPickerHref: ifscPickerHref,
		PresentPinCodePickerHref: presentPinHref, PermanentPinCodePickerHref: permanentPinHref,
		Schedules: schedules,
	})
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
		PresentAddress: first(vals, "present_address"), PresentAddressLine2: first(vals, "present_address_line_2"), PresentAddressLandmark: first(vals, "present_address_landmark"), PresentAddressCity: first(vals, "present_address_city"), PresentPinCode: first(vals, "present_pin_code"),
		PermanentAddress: first(vals, "permanent_address"), PermanentAddressLine2: first(vals, "permanent_address_line_2"), PermanentAddressLandmark: first(vals, "permanent_address_landmark"), PermanentAddressCity: first(vals, "permanent_address_city"), PermanentPinCode: first(vals, "permanent_pin_code"),
		EmergencyContactName: first(vals, "emergency_contact_name"), EmergencyContactRel: first(vals, "emergency_contact_relation"), EmergencyContactMobile: first(vals, "emergency_contact_mobile"),
		PFNumber: first(vals, "pf_number"), AadharNumber: first(vals, "aadhar_number"), PANNumber: first(vals, "pan_number"),
		AccountHolderName: first(vals, "account_holder_name"), AccountNumber: first(vals, "account_number"), AccountIFSCCode: first(vals, "account_ifsc_code"), AccountType: first(vals, "account_type"),
		Qualifications: first(vals, "qualifications"),
		DateOfJoining:  first(vals, "date_of_joining"), ProbationEndDate: first(vals, "probation_end_date"),
		BaseSalary: first(vals, "base_salary"), NetMonthlySalaryBeforeTax: first(vals, "net_monthly_salary_before_tax"), HourlyWage: first(vals, "hourly_wage"),
		EmployeeCode: first(vals, "employee_code"), Verified: checkbox(vals, "verified"), ManagerID: mgr, ScheduleID: sched,
	}
}

func parseInt64(s string) (int64, error) { return strconv.ParseInt(s, 10, 64) }
