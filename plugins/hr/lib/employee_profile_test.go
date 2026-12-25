package lib

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestRequestFormMultipartFilesAndValues(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("name", "Ada Lovelace")
	_ = mw.WriteField("fathers_name", "Lord Byron")
	_ = mw.WriteField("date_of_joining", "2026-01-15")
	_ = mw.WriteField("schedule_id", "2")
	_ = mw.WriteField("verified", "1")
	_ = mw.WriteField("manager_id", "42")
	_ = mw.WriteField("employee_code", "EMP-042")

	for field, fname := range map[string]string{
		"photograph":    "photo.jpg",
		"aadhar_file":   "aadhar.pdf",
		"pan_file":      "pan.pdf",
		"passport_file": "passport.pdf",
		"resume_file":   "resume.pdf",
	} {
		fw, err := mw.CreateFormFile(field, fname)
		if err != nil {
			t.Fatalf("CreateFormFile(%s): %v", field, err)
		}
		_, _ = fw.Write([]byte("content-" + field))
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/dashboard/hr/employees/1/edit", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	vals, files := requestForm(req)
	if first(vals, "name") != "Ada Lovelace" {
		t.Fatalf("expected name Ada Lovelace, got %q", first(vals, "name"))
	}
	for _, field := range []string{"photograph", "aadhar_file", "pan_file", "passport_file", "resume_file"} {
		if files[field] == nil || files[field].Filename == "" {
			t.Fatalf("expected uploaded file for %s", field)
		}
	}

	p := profileFromVals(vals)
	if p.FathersName != "Lord Byron" || p.DateOfJoining != "2026-01-15" || p.ScheduleID == nil || *p.ScheduleID != 2 || !p.Verified || p.ManagerID == nil || *p.ManagerID != 42 || p.EmployeeCode != "EMP-042" {
		t.Fatalf("profileFromVals missed fields: %+v", p)
	}
}

func TestApplyEmployeeUploadsCreatesAndReplacesVNodes(t *testing.T) {
	app := &core.App{}
	var created []string
	var replaced []int64
	nextID := int64(100)

	app.SetItem(fsLib.CreateFileAtFunc(func(_ context.Context, dir []string, name string, data []byte, ownerID *int64, _ *string) (fsLib.NodeInfo, error) {
		created = append(created, strings.Join(dir, "/")+"/"+name)
		nextID++
		return fsLib.NodeInfo{ID: nextID, Name: name}, nil
	}), "filesystem", "services", "create_file_at")

	app.SetItem(fsLib.ReplaceContentFunc(func(_ context.Context, id int64, _ []byte) error {
		replaced = append(replaced, id)
		return nil
	}), "filesystem", "services", "replace_content")

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for field, fname := range map[string]string{
		"photograph":  "me.png",
		"aadhar_file": "aadhar.pdf",
		"resume_file": "cv.pdf",
	} {
		fw, _ := mw.CreateFormFile(field, fname)
		_, _ = fw.Write([]byte("data"))
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	_, files := requestForm(req)

	existingPhotoID := int64(55)
	existingPANID := int64(77)
	existing := &Employee{
		PhotographVNodeID: &existingPhotoID,
		PANVNodeID:        &existingPANID,
	}
	var p employeeProfileInput
	if err := applyEmployeeUploads(context.Background(), app, 12, 9, files, &p, existing); err != nil {
		t.Fatalf("applyEmployeeUploads: %v", err)
	}

	if len(replaced) != 1 || replaced[0] != 55 {
		t.Fatalf("expected replace_content on 55, got %v", replaced)
	}
	if len(created) != 2 {
		t.Fatalf("expected 2 created files (aadhar + resume), got %v", created)
	}
	if p.PhotographVNodeID == nil || *p.PhotographVNodeID != 55 {
		t.Fatalf("expected PhotographVNodeID 55, got %v", p.PhotographVNodeID)
	}
	if p.PANVNodeID == nil || *p.PANVNodeID != 77 {
		t.Fatalf("expected existing PANVNodeID 77 preserved, got %v", p.PANVNodeID)
	}
	if p.AadharVNodeID == nil || *p.AadharVNodeID <= 100 {
		t.Fatalf("expected new AadharVNodeID > 100, got %v", p.AadharVNodeID)
	}
	if p.ResumeVNodeID == nil || *p.ResumeVNodeID <= 100 {
		t.Fatalf("expected new ResumeVNodeID > 100, got %v", p.ResumeVNodeID)
	}
}

func TestEmployeeFormRendersFileInputsAndAdminGating(t *testing.T) {
	view := fragments.EmployeeFormView{
		Title:                      "Edit employee",
		Action:                     "/dashboard/hr/employees/1/edit",
		CanEditAdmin:               false,
		IFSCPickerHref:             "/dashboard/bank-accounts/banks/pick?for=account_ifsc_code",
		PresentPinCodePickerHref:   "/dashboard/addresses/pin-codes/pick?for=present_pin_code",
		PermanentPinCodePickerHref: "/dashboard/addresses/pin-codes/pick?for=permanent_pin_code",
		E: fragments.EmployeeValues{
			Name:                    "Ada",
			PresentAddress:          "12 Main Rd",
			PresentPinCode:          "504273",
			PresentPinCodeDisplay:   "504273 — KUMURAM BHEEM ASIFABAD, TELANGANA",
			PermanentAddress:        "45 Park St",
			PermanentPinCode:        "400053",
			PermanentPinCodeDisplay: "400053 — MUMBAI, MAHARASHTRA",
			AccountHolderName:       "Ada Lovelace",
			AccountNumber:           "1234567890",
			AccountIFSCCode:         "HDFC0001234",
			AccountIFSCDisplay:      "HDFC0001234 — HDFC Bank / Andheri",
			PhotographHref:          "/dashboard/filesystem/10/download",
			ResumeHref:              "/dashboard/filesystem/11/download",
		},
	}
	var buf bytes.Buffer
	if err := fragments.EmployeeForm(view).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render non-admin form: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{
		`name="photograph"`,
		`name="aadhar_file"`,
		`name="pan_file"`,
		`name="passport_file"`,
		`name="resume_file"`,
		`/dashboard/filesystem/10/download`,
		`/dashboard/filesystem/11/download`,
		`<lariv-input-text name="present_address" label="Present address line 1" value="12 Main Rd"`,
		`<lariv-input-text name="present_address_line_2" label="Present address line 2"`,
		`<lariv-input-text name="present_address_landmark" label="Present landmark"`,
		`<lariv-input-text name="present_address_city" label="Present city"`,
		`<lariv-input-foreign-key id="present_pin_code" name="present_pin_code" label="Present pin code" value="504273" display="504273 — KUMURAM BHEEM ASIFABAD, TELANGANA" href="/dashboard/addresses/pin-codes/pick?for=present_pin_code"`,
		`<lariv-input-text name="permanent_address" label="Permanent address line 1" value="45 Park St"`,
		`<lariv-input-foreign-key id="permanent_pin_code" name="permanent_pin_code" label="Permanent pin code" value="400053" display="400053 — MUMBAI, MAHARASHTRA" href="/dashboard/addresses/pin-codes/pick?for=permanent_pin_code"`,
		`<lariv-input-text name="account_holder_name" label="Bank Account Name" value="Ada Lovelace"`,
		`<lariv-input-text name="account_number" label="Bank Account Number" value="1234567890"`,
		`<lariv-input-foreign-key id="account_ifsc_code" name="account_ifsc_code" label="Bank IFSC Code" value="HDFC0001234" display="HDFC0001234 — HDFC Bank / Andheri" href="/dashboard/bank-accounts/banks/pick?for=account_ifsc_code" placeholder="Select IFSC…"`,
	} {
		if !strings.Contains(html, needle) {
			t.Fatalf("expected %q in rendered form", needle)
		}
	}
	if strings.Contains(html, `<lariv-input-text name="account_ifsc_code"`) {
		t.Fatalf("account_ifsc_code must use lariv-input-foreign-key instead of lariv-input-text")
	}
	for _, forbidden := range []string{`<lariv-input-text name="present_pin_code"`, `<lariv-input-text name="permanent_pin_code"`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("pin code must use lariv-input-foreign-key instead of %s", forbidden)
		}
	}
	if strings.Contains(html, `name="verified"`) || strings.Contains(html, `name="manager_id"`) || strings.Contains(html, `name="employee_code"`) {
		t.Fatalf("non-admin form must not render admin-only fields")
	}
	if !strings.Contains(html, `<lariv-input-checkbox name="is_disabled"`) {
		t.Fatalf("disabled flag must be a lariv-input-checkbox so the form submits it")
	}
	for _, needle := range []string{
		`<lariv-input-searchable-select name="nationality" label="Nationality"`,
		`<option value="Indian">Indian</option>`,
		`<option value="Other">Other</option>`,
	} {
		if !strings.Contains(html, needle) {
			t.Fatalf("expected %q in rendered form", needle)
		}
	}
	if strings.Contains(html, `<lariv-input-text name="nationality"`) {
		t.Fatalf("nationality must use lariv-input-searchable-select instead of lariv-input-text")
	}

	view.CanEditAdmin = true
	view.ManagerHref = "/users/select?for=manager_id"
	view.E.ManagerID = "42"
	view.E.ManagerDisplay = "Grace Hopper"
	view.E.Nationality = "Kenyan"
	buf.Reset()
	if err := fragments.EmployeeForm(view).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render admin form: %v", err)
	}
	adminHTML := buf.String()
	for _, needle := range []string{
		`<lariv-input-checkbox name="verified"`,
		`name="employee_code"`,
		`<lariv-input-date name="date_of_joining"`,
		`<lariv-input-date name="probation_end_date"`,
		`<lariv-input-select name="schedule_id"`,
		`<lariv-input-foreign-key id="manager_id" name="manager_id" label="Manager" value="42" display="Grace Hopper" href="/users/select?for=manager_id"`,
		`<option value="Kenyan" selected>Kenyan</option>`,
	} {
		if !strings.Contains(adminHTML, needle) {
			t.Fatalf("admin form missing %q", needle)
		}
	}
	if strings.Contains(adminHTML, `<lariv-input-select name="manager_id"`) {
		t.Fatalf("manager_id must use lariv-input-foreign-key instead of lariv-input-select")
	}
	if strings.Contains(adminHTML, `<input type="checkbox" name="verified"`) {
		t.Fatalf("verified must not be a native checkbox; lariv-form does not submit those")
	}
}

func TestEmployeeProfileGapsAndCompleteness(t *testing.T) {
	if EmployeeProfileComplete(Employee{}) {
		t.Fatal("empty employee must not be complete")
	}
	gaps := EmployeeProfileGaps(Employee{})
	if len(gaps) != 24 {
		t.Fatalf("expected 24 gaps for empty employee, got %d: %v", len(gaps), gaps)
	}

	s := func(v string) *string { return &v }
	pn := func(v string) *pgdb.PhoneNumber { p := pgdb.PhoneNumber(v); return &p }
	id := func(v int64) *int64 { return &v }
	dob := time.Date(1995, 5, 1, 0, 0, 0, 0, time.UTC)
	notDisabled := false
	emp := Employee{
		User: usersLib.User{
			Name:  "Ada Lovelace",
			Phone: pgdb.PhoneNumber("9999999999"),
			Email: s("ada@example.com"),
		},
		FathersName:              s("Lord Byron"),
		DateOfBirth:              &dob,
		Gender:                   s("female"),
		MaritalStatus:            s("single"),
		Nationality:              s("British"),
		IsDisabled:               &notDisabled,
		PhotographVNodeID:        id(1),
		BloodGroup:               s("O+"),
		IdentificationMark:       s("None"),
		PresentAddress:           s("London"),
		PresentPinCode:           s("100001"),
		PermanentAddress:         s("London"),
		PermanentPinCode:         s("100001"),
		EmergencyContactName:     s("Charles"),
		EmergencyContactRelation: s("Friend"),
		EmergencyContactMobile:   pn("8888888888"),
		AadharNumber:             s("123456789012"),
		PANNumber:                s("ABCDE1234F"),
		AadharVNodeID:            id(2),
		PANVNodeID:               id(3),
		Qualifications:           s("Mathematics"),
	}
	if gaps := EmployeeProfileGaps(emp); len(gaps) != 0 {
		t.Fatalf("expected complete employee with no passport, got gaps: %v", gaps)
	}
	if !EmployeeProfileComplete(emp) {
		t.Fatal("expected EmployeeProfileComplete to be true")
	}

	disabled := true
	emp.IsDisabled = &disabled
	gaps = EmployeeProfileGaps(emp)
	if len(gaps) != 1 || gaps[0] != "disability type" {
		t.Fatalf("expected only disability type gap, got %v", gaps)
	}
	emp.DisabilityType = s("Visual")
	if !EmployeeProfileComplete(emp) {
		t.Fatal("expected EmployeeProfileComplete to be true once disability type is filled")
	}
}

func TestApplicantFormRendersGateInputs(t *testing.T) {
	var buf bytes.Buffer
	err := fragments.ApplicantForm(fragments.ApplicantFormView{
		Title:  "Applicant details",
		Action: "/dashboard",
		A: fragments.ApplicantValues{
			Name:   "Ada",
			Mobile: "9999999999",
			Email:  "ada@example.com",
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("render applicant form: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{
		"Applicant details",
		`name="resume_file"`,
		`name="job_form_id"`,
		"Submit applicant details",
	} {
		if !strings.Contains(html, needle) {
			t.Fatalf("expected %q in applicant form", needle)
		}
	}
}

func TestAdminEmployeeCreateFormUsesUserFkey(t *testing.T) {
	view := fragments.EmployeeFormView{
		Title:        "New employee",
		Action:       "/dashboard/hr/employees/create",
		IsCreate:     true,
		CanEditAdmin: true,
		UserHref:     "/users/select?for=user_id",
		ManagerHref:  "/users/select?for=manager_id",
		E: fragments.EmployeeValues{
			UserID:      "7",
			UserDisplay: "Ada Lovelace",
		},
	}
	var buf bytes.Buffer
	if err := fragments.EmployeeForm(view).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render admin create form: %v", err)
	}
	html := buf.String()
	want := `<lariv-input-foreign-key slot="inputs" id="user_id" name="user_id" label="User" value="7" display="Ada Lovelace" href="/users/select?for=user_id" placeholder="Select user…" required></lariv-input-foreign-key>`
	if !strings.Contains(html, want) {
		t.Fatalf("expected user fkey field %q in admin create form, got:\n%s", want, html)
	}
	for _, forbidden := range []string{`name="name"`, `name="mobile"`, `name="email"`} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("admin create form must not embed user field %s", forbidden)
		}
	}

	// Admin edit form also renders user_id fkey and omits name/mobile/email.
	vAdminEdit := view
	vAdminEdit.IsCreate = false
	vAdminEdit.CanEditAdmin = true
	buf.Reset()
	if err := fragments.EmployeeForm(vAdminEdit).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render admin_edit: %v", err)
	}
	adminEditOut := buf.String()
	if !strings.Contains(adminEditOut, `name="user_id"`) {
		t.Fatalf("admin_edit must render user_id fkey field, got:\n%s", adminEditOut)
	}
	for _, forbidden := range []string{`name="name"`, `name="mobile"`, `name="email"`} {
		if strings.Contains(adminEditOut, forbidden) {
			t.Fatalf("admin_edit must not embed user field %s", forbidden)
		}
	}

	// Non-admin form renders disabled user_display and omits user_id and name/mobile/email.
	for _, tc := range []struct {
		name     string
		isCreate bool
	}{
		{"self_create", true},
		{"self_edit", false},
	} {
		v := view
		v.IsCreate = tc.isCreate
		v.CanEditAdmin = false
		buf.Reset()
		if err := fragments.EmployeeForm(v).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render %s: %v", tc.name, err)
		}
		out := buf.String()
		if strings.Contains(out, `name="user_id"`) {
			t.Fatalf("%s must not render user_id fkey field", tc.name)
		}
		if !strings.Contains(out, `name="user_display"`) || !strings.Contains(out, `disabled`) {
			t.Fatalf("%s must render disabled user_display field, got:\n%s", tc.name, out)
		}
		for _, forbidden := range []string{`name="name"`, `name="mobile"`, `name="email"`} {
			if strings.Contains(out, forbidden) {
				t.Fatalf("%s must not render %s", tc.name, forbidden)
			}
		}
	}

	vals := employeeValuesFromVals(url.Values{"user_id": {"42"}})
	if vals.UserID != "42" {
		t.Fatalf("expected UserID=42 from employeeValuesFromVals, got %q", vals.UserID)
	}
}
