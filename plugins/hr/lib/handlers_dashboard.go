package lib

import (
	"context"
	"io"
	"net/http"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// MissingHrProfile kinds.
type MissingHrProfile int

const (
	MissingApplicant MissingHrProfile = iota
	MissingEmployee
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
		// verified/complete employees fall through to normal dashboard launchpad
		renderLaunchpad(app, w, r)
		return
	}
	v := fragments.EmployeeValues{Name: actorName(app, ctx, actor.UserID), Mobile: actorPhone(app, ctx, actor.UserID), Email: actorEmail(app, ctx, actor.UserID)}
	if missing == MissingEmployee {
		if emp, found, _ := employeeForUser(ctx, pool, actor.UserID); found {
			v = employeeValuesFromModel(emp)
		}
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: employeeFormMain(app, "Complete your employee profile", routePath(app, nameDashboardSub), v, "", true, false)})
}

func dashboardGatePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := currentActor(app, ctx)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if _, hasMissing := missingHrProfile(ctx, pool, actor); !hasMissing {
		renderLaunchpad(app, w, r)
		return
	}
	vals := requestValues(r)
	// SECURITY: identity forced from session; escalation fields cleared.
	name := actorName(app, ctx, actor.UserID)
	mobile := actorPhone(app, ctx, actor.UserID)
	email := actorEmail(app, ctx, actor.UserID)
	person := personInput{Name: name, Mobile: mobile, Email: email}
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		renderDashboardError(app, w, r, name, mobile, email, err.Error())
		return
	}
	profile := profileFromVals(vals)
	// clear self-service escalation; preserve admin-only fields from stored row below
	profile.Verified = false
	profile.ManagerID = nil
	profile.EmployeeCode = ""
	profile.BaseSalary = ""
	profile.HourlyWage = ""

	if emp, found, _ := employeeForUser(ctx, pool, actor.UserID); found {
		profile.Verified = emp.Verified
		profile.DateOfJoining = dateStr(emp.DateOfJoining)
		profile.ProbationEndDate = dateStr(emp.ProbationEndDate)
		profile.WorkStart = timeStr(emp.WorkStart)
		profile.WorkEnd = timeStr(emp.WorkEnd)
		profile.BaseSalary = str(emp.BaseSalary)
		profile.HourlyWage = str(emp.HourlyWage)
		profile.ManagerID = emp.ManagerID
		tx, err := pool.Begin(ctx)
		if err != nil {
			serverError(w, err)
			return
		}
		defer tx.Rollback(ctx)
		_ = applyProfile(ctx, tx, emp.ID, profile)
		_ = tx.Commit(ctx)
		renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
		return
	}
	if _, err := createEmployeeForUser(ctx, pool, app, actor.UserID, person, profile, nil); err != nil {
		renderDashboardError(app, w, r, name, mobile, email, err.Error())
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "HR profile", Main: dashboardSuccess()})
}

func renderDashboardError(app *core.App, w http.ResponseWriter, r *http.Request, name, mobile, email, errMsg string) {
	renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "HR profile",
		Main: employeeFormMain(app, "Complete your employee profile", routePath(app, nameDashboardSub), fragments.EmployeeValues{Name: name, Mobile: mobile, Email: email}, errMsg, true, false)})
}

func renderLaunchpad(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := httplib.ContextWithApp(r.Context(), app)
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Dashboard", Main: appsChild(app, ctx)})
}

func appsChild(app *core.App, ctx context.Context) templ.Component {
	return fragments.Child(app, ctx, "lariv.dashboard.apps")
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
			return u.Phone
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
