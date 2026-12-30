package lib

import (
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// MissingHrProfile identifies which HR profile gate form to show on /dashboard.
type MissingHrProfile int

const (
	// MissingApplicant prompts the user to complete an applicant profile.
	MissingApplicant MissingHrProfile = iota
	// MissingEmployee prompts the user to create or finish an employee profile.
	MissingEmployee
	// MissingExEmployee prompts the user to submit an ex-employee record.
	MissingExEmployee
)

func dashboardGateGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := currentActor(app, ctx)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	missing, hasMissing := missingHrProfile(ctx, pool, actor)
	if !hasMissing {
		if holdSubmittedHrProfile(ctx, pool, actor) {
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
			return
		}
		// verified employees fall through to normal dashboard launchpad
		renderLaunchpad(app, w, r)
		return
	}
	name := actorName(app, ctx, actor.UserID)
	mobile := actorPhone(app, ctx, actor.UserID)
	email := actorEmail(app, ctx, actor.UserID)
	switch missing {
	case MissingApplicant:
		renderPage(app, w, r, http.StatusOK, fragments.Page{
			Title: "HR profile",
			Main: fragments.ApplicantForm(fragments.ApplicantFormView{
				Title:  "Applicant details",
				Action: routePath(app, nameDashboardSub),
				A: fragments.ApplicantValues{
					Name:   name,
					Mobile: mobile,
					Email:  email,
				},
			}),
		})
	case MissingEmployee:
		v := fragments.EmployeeValues{Name: name, Mobile: mobile, Email: email}
		isCreate := true
		if emp, found, _ := employeeForUser(ctx, pool, actor.UserID); found {
			v = employeeValuesFromModel(emp)
			isCreate = false
		}
		renderPage(app, w, r, http.StatusOK, fragments.Page{
			Title: "HR profile",
			Main:  employeeFormMain(app, "Complete your employee profile", routePath(app, nameDashboardSub), v, "", isCreate, false),
		})
	case MissingExEmployee:
		renderPage(app, w, r, http.StatusOK, fragments.Page{
			Title: "HR profile",
			Main: fragments.PersonCreate(fragments.PersonFormView{
				Title:  "Ex-employee details",
				Action: routePath(app, nameDashboardSub),
				Name:   name,
				Mobile: mobile,
				Email:  email,
				Kind:   "ex_employee",
			}),
		})
	}
}

func dashboardGatePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := currentActor(app, ctx)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	missing, hasMissing := missingHrProfile(ctx, pool, actor)
	if !hasMissing {
		if holdSubmittedHrProfile(ctx, pool, actor) {
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
			return
		}
		renderLaunchpad(app, w, r)
		return
	}
	vals, files := requestForm(r)
	// SECURITY: identity forced from session; escalation fields cleared.
	name := actorName(app, ctx, actor.UserID)
	mobile := actorPhone(app, ctx, actor.UserID)
	email := actorEmail(app, ctx, actor.UserID)
	person := personInput{Name: name, Mobile: mobile, Email: email}

	switch missing {
	case MissingApplicant:
		handleApplicantGatePost(app, w, r, ctx, pool, actor, person, vals, files)
	case MissingEmployee:
		handleEmployeeGatePost(app, w, r, ctx, pool, actor, person, vals, files)
	case MissingExEmployee:
		handleExEmployeeGatePost(app, w, r, ctx, pool, actor, person)
	}
}

func handleApplicantGatePost(app *core.App, w http.ResponseWriter, r *http.Request, ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, person personInput, vals url.Values, files map[string]*multipart.FileHeader) {
	a := applicantValuesFromVals(vals, person.Name, person.Mobile, person.Email)
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "HR profile",
			Main: fragments.ApplicantForm(fragments.ApplicantFormView{
				Title:  "Applicant details",
				Action: routePath(app, nameDashboardSub),
				Error:  err.Error(),
				A:      a,
			}),
		})
		return
	}
	if hasApplicant(ctx, pool, actor.UserID) {
		renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
		return
	}
	if _, err := createApplicantForUser(ctx, pool, app, actor.UserID, person, vals, files); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "HR profile",
			Main: fragments.ApplicantForm(fragments.ApplicantFormView{
				Title:  "Applicant details",
				Action: routePath(app, nameDashboardSub),
				Error:  err.Error(),
				A:      a,
			}),
		})
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
}

func handleExEmployeeGatePost(app *core.App, w http.ResponseWriter, r *http.Request, ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, person personInput) {
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "HR profile",
			Main: fragments.PersonCreate(fragments.PersonFormView{
				Title:  "Ex-employee details",
				Action: routePath(app, nameDashboardSub),
				Name:   person.Name,
				Mobile: person.Mobile,
				Email:  person.Email,
				Error:  err.Error(),
				Kind:   "ex_employee",
			}),
		})
		return
	}
	if hasExEmployee(ctx, pool, actor.UserID) {
		renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
		return
	}
	if _, err := createExEmployeeForUser(ctx, pool, actor.UserID, person); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "HR profile",
			Main: fragments.PersonCreate(fragments.PersonFormView{
				Title:  "Ex-employee details",
				Action: routePath(app, nameDashboardSub),
				Name:   person.Name,
				Mobile: person.Mobile,
				Email:  person.Email,
				Error:  err.Error(),
				Kind:   "ex_employee",
			}),
		})
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
}

func handleEmployeeGatePost(app *core.App, w http.ResponseWriter, r *http.Request, ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, person personInput, vals url.Values, files map[string]*multipart.FileHeader) {
	emp, found, _ := employeeForUser(ctx, pool, actor.UserID)
	isCreate := !found
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		renderDashboardError(app, w, r, person.Name, person.Mobile, person.Email, vals, err.Error(), isCreate)
		return
	}
	profile := profileFromVals(vals)
	// clear self-service escalation; only applyProfile runs on self-service submissions
	profile.Verified = false
	profile.ManagerID = nil
	profile.EmployeeCode = ""
	profile.DateOfJoining = ""
	profile.ProbationEndDate = ""
	profile.ScheduleID = nil
	profile.BaseSalary = ""
	profile.NetMonthlySalaryBeforeTax = ""
	profile.HourlyWage = ""

	if found {
		if err := applyEmployeeUploads(ctx, app, emp.ID, actor.UserID, files, &profile, &emp); err != nil {
			renderDashboardError(app, w, r, person.Name, person.Mobile, person.Email, vals, err.Error(), false)
			return
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			serverError(w, err)
			return
		}
		defer tx.Rollback(ctx)
		if err := applyProfile(ctx, tx, emp.ID, profile); err != nil {
			renderDashboardError(app, w, r, person.Name, person.Mobile, person.Email, vals, err.Error(), false)
			return
		}
		if err := tx.Commit(ctx); err != nil {
			serverError(w, err)
			return
		}
	} else {
		if _, err := createEmployeeForUser(ctx, pool, app, actor.UserID, person, profile, files, false); err != nil {
			renderDashboardError(app, w, r, person.Name, person.Mobile, person.Email, vals, err.Error(), true)
			return
		}
	}

	updated, ok, err := employeeForUser(ctx, pool, actor.UserID)
	if err != nil {
		serverError(w, err)
		return
	}
	if ok {
		if gaps := EmployeeProfileGaps(updated); len(gaps) > 0 {
			renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
				Title: "HR profile",
				Main: employeeFormMain(
					app,
					"Complete your employee profile",
					routePath(app, nameDashboardSub),
					employeeValuesFromModel(updated),
					"Fill in the remaining fields: "+strings.Join(gaps, ", ")+".",
					false,
					false,
				),
			})
			return
		}
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
}

func applicantValuesFromVals(vals url.Values, name, mobile, email string) fragments.ApplicantValues {
	return fragments.ApplicantValues{
		Name:        name,
		Mobile:      mobile,
		Email:       email,
		DateOfBirth: first(vals, "date_of_birth"),
		Gender:      first(vals, "gender"),
		Address:     first(vals, "address"),
		Remarks:     first(vals, "remarks"),
		JobFormID:   first(vals, "job_form_id"),
	}
}

func renderDashboardError(app *core.App, w http.ResponseWriter, r *http.Request, name, mobile, email string, vals url.Values, errMsg string, isCreate bool) {
	v := employeeValuesFromVals(vals)
	v.Name = name
	v.Mobile = mobile
	v.Email = email
	renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "HR profile",
		Main: employeeFormMain(app, "Complete your employee profile", routePath(app, nameDashboardSub), v, errMsg, isCreate, false)})
}

func renderLaunchpad(app *core.App, w http.ResponseWriter, r *http.Request) {
	req := r.WithContext(httplib.ContextWithApp(r.Context(), app))
	name := "lariv.dashboard.document"
	if httplib.IsNav(r) {
		name = "lariv.dashboard.nav"
	}
	httplib.HTMLFragHandler(name).ServeHTTP(w, req)
}

func missingHrProfile(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor) (MissingHrProfile, bool) {
	if actor.Superuser {
		return MissingEmployee, false
	}
	emp, found, _ := employeeForUser(ctx, pool, actor.UserID)
	if !found {
		return MissingEmployee, true
	}
	if emp.Verified || EmployeeProfileComplete(emp) {
		return MissingEmployee, false
	}
	return MissingEmployee, true
}

func holdSubmittedHrProfile(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor) bool {
	if actor.Superuser {
		return false
	}
	emp, found, _ := employeeForUser(ctx, pool, actor.UserID)
	return found && !emp.Verified
}

func dashboardSuccess() templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		_, err := w.Write([]byte(`<p>Profile submitted. An administrator will verify your profile.</p>`))
		return err
	})
}

func actorName(app *core.App, ctx context.Context, userID int64) string {
	if pool, err := poolOf(app); err == nil {
		if u, ok, _ := findUserByID(ctx, pool, userID); ok {
			return u.Name
		}
	}
	return ""
}

func actorPhone(app *core.App, ctx context.Context, userID int64) string {
	if pool, err := poolOf(app); err == nil {
		if u, ok, _ := findUserByID(ctx, pool, userID); ok {
			return string(u.Phone)
		}
	}
	return ""
}

func actorEmail(app *core.App, ctx context.Context, userID int64) string {
	if pool, err := poolOf(app); err == nil {
		if u, ok, _ := findUserByID(ctx, pool, userID); ok && u.Email != nil {
			return *u.Email
		}
	}
	return ""
}
