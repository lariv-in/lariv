package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestSelfProfileRoutesMounted(t *testing.T) {
	app := newTestApp(t)
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes missing")
	}
	for _, key := range []string{
		"GET /dashboard/hr/profile/edit",
		"GET /partials/dashboard/hr/profile/edit",
		"GET /nav/dashboard/hr/profile/edit",
		"POST /dashboard/hr/profile/edit",
	} {
		if _, ok := (*routes)[key]; !ok {
			t.Fatalf("expected route %q to be mounted", key)
		}
	}
}

func TestIsSelfProfileRequest(t *testing.T) {
	app := newTestApp(t)
	if _, err := httplib.Mount(app, "users", "self", http.MethodGet, "/users/self", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("mount users.self: %v", err)
	}

	for _, tc := range []struct {
		path string
		want bool
	}{
		{"", false},
		{"/users/self", true},
		{"/partials/users/self", true},
		{"/nav/users/self", true},
		{"/users/42", false},
		{"/dashboard/hr", false},
	} {
		ctx := context.Background()
		if tc.path != "" {
			ctx = httplib.ContextWithRequestPath(ctx, tc.path)
		}
		if got := isSelfProfileRequest(app, ctx); got != tc.want {
			t.Errorf("isSelfProfileRequest(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestSelfEmployeeFormExcludesAdminFields(t *testing.T) {
	app := newTestApp(t)
	comp := employeeFormMain(app, "Edit employee details", "/dashboard/hr/profile/edit", employeeValuesFromModel(Employee{
		EmployeeCode: "EMP-001",
		Verified:     true,
	}), "", false, false)

	var buf bytes.Buffer
	if err := comp.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render form: %v", err)
	}
	html := buf.String()

	for _, wantField := range []string{
		`name="user_display"`,
		`disabled`,
		`name="fathers_name"`,
		`name="date_of_birth"`,
		`name="present_address"`,
		`name="aadhar_number"`,
		`name="account_number"`,
		`name="qualifications"`,
	} {
		if !strings.Contains(html, wantField) {
			t.Errorf("expected field %s in form", wantField)
		}
	}

	for _, adminField := range []string{
		`name="user_id"`,
		`name="name"`,
		`name="mobile"`,
		`name="email"`,
		`name="employee_code"`,
		`name="date_of_joining"`,
		`name="probation_end_date"`,
		`name="schedule_id"`,
		`name="base_salary"`,
		`name="net_monthly_salary_before_tax"`,
		`name="hourly_wage"`,
		`name="manager_id"`,
		`name="verified"`,
	} {
		if strings.Contains(html, adminField) {
			t.Errorf("non-self-editable field %s must not appear in self-edit form", adminField)
		}
	}
}

func TestPatchUserProfileFragmentNonSelfPassesThrough(t *testing.T) {
	app := newTestApp(t)
	if _, err := httplib.Mount(app, "users", "self", http.MethodGet, "/users/self", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("mount users.self: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.user_detail", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("<div id=\"base-user\">Base</div>")
	})); err != nil {
		t.Fatalf("register user_detail: %v", err)
	}
	patchUserProfileFragment(app)

	frags, err := httplib.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	ctx := httplib.ContextWithRequestPath(context.Background(), "/users/42")
	var buf bytes.Buffer
	if err := frags["lariv.users.user_detail"].Render(app, ctx).Render(ctx, &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	if buf.String() != `<div id="base-user">Base</div>` {
		t.Fatalf("unexpected output for non-self path: %s", buf.String())
	}
}

func TestSelfProfileEmployeePatchAndModalIntegration(t *testing.T) {
	app, pool, cleanup := setupHRTestDB(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := httplib.Mount(app, "users", "self", http.MethodGet, "/users/self", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("mount users.self: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.user_detail", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("<div id=\"base-user\">Base</div>")
	})); err != nil {
		t.Fatalf("register user_detail: %v", err)
	}
	patchUserProfileFragment(app)

	// Create an employee for user 1.
	empID, err := createEmployeeForUser(ctx, pool, app, 1, personInput{
		Name:   "Ada Lovelace",
		Mobile: "9999999991",
		Email:  "ada@example.com",
	}, employeeProfileInput{
		FathersName: "Lord Byron",
	}, nil, false)
	if err != nil {
		t.Fatalf("createEmployeeForUser: %v", err)
	}

	frags, err := httplib.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	selfCtx := httplib.ContextWithRequestPath(ctx, "/users/self")
	var detailBuf bytes.Buffer
	if err := frags["lariv.users.user_detail"].Render(app, selfCtx).Render(selfCtx, &detailBuf); err != nil {
		t.Fatalf("render patched user_detail: %v", err)
	}
	detailHTML := detailBuf.String()
	if !strings.Contains(detailHTML, "Base") || !strings.Contains(detailHTML, "Lord Byron") {
		t.Fatalf("expected base + employee details in profile, got: %s", detailHTML)
	}
	if !strings.Contains(detailHTML, `/dashboard/hr/profile/edit`) {
		t.Fatalf("expected edit modal button href in profile, got: %s", detailHTML)
	}

	// GET partial modal form.
	req := httptest.NewRequest(http.MethodGet, "/partials/dashboard/hr/profile/edit", nil)
	rec := httptest.NewRecorder()
	employeeSelfEditForm(app, rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET modal status=%d", rec.Code)
	}
	modalHTML := rec.Body.String()
	if !strings.Contains(modalHTML, "<lariv-modal>") {
		t.Fatalf("expected <lariv-modal> wrapper in partial GET")
	}
	if strings.Contains(modalHTML, `name="employee_code"`) || strings.Contains(modalHTML, `name="verified"`) {
		t.Fatalf("admin fields leaked into self-edit modal")
	}

	// POST update with an attempted admin escalation.
	form := url.Values{
		"name":          {"Ada Lovelace"},
		"mobile":        {"9999999991"},
		"email":         {"ada@example.com"},
		"fathers_name":  {"George Gordon Byron"},
		"verified":      {"1"},
		"employee_code": {"HACK-999"},
	}
	postReq := httptest.NewRequest(http.MethodPost, "/dashboard/hr/profile/edit", strings.NewReader(form.Encode()))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postRec := httptest.NewRecorder()
	employeeSelfEditSubmit(app, postRec, postReq)
	if postRec.Code != http.StatusSeeOther || postRec.Header().Get("Location") != "/users/self" {
		t.Fatalf("POST status=%d location=%q", postRec.Code, postRec.Header().Get("Location"))
	}

	updated, found, err := getEmployee(ctx, pool, empID)
	if err != nil || !found {
		t.Fatalf("getEmployee: %v found=%v", err, found)
	}
	if updated.FathersName == nil || *updated.FathersName != "George Gordon Byron" {
		t.Fatalf("expected FathersName updated, got %v", updated.FathersName)
	}
	if updated.Verified || updated.EmployeeCode == "HACK-999" {
		t.Fatalf("admin-only fields must not be modified by self-edit: verified=%v code=%q", updated.Verified, updated.EmployeeCode)
	}
}
