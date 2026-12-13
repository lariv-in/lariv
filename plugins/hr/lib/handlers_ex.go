package lib

import (
	"net/http"
	"strconv"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func exCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "New ex-employee",
		Sidebar: hrSidebar(app, "people"),
		Modal:   true,
		Main:    fragments.PersonCreate(fragments.PersonFormView{Title: "New ex-employee", Action: routePath(app, nameExCreateSub), Kind: "ex_employee"}),
	})
}

func exCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vals := requestValues(r)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	name := first(vals, "name")
	mobile := first(vals, "mobile")
	email := first(vals, "email")
	if err := validatePerson(name, mobile, email); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "New ex-employee", Modal: true, Main: fragments.PersonCreate(fragments.PersonFormView{Title: "New ex-employee", Action: routePath(app, nameExCreateSub), Name: name, Mobile: mobile, Email: email, Error: err.Error()})})
		return
	}
	userID, err := createHrUser(ctx, pool, app, name, mobile, email, RoleUnassigned, "")
	if err != nil {
		serverError(w, err)
		return
	}
	var id int64
	err = pool.QueryRow(ctx, `INSERT INTO hr.hr_ex_employees (created_at, user_id, name, mobile, email, terminated_at)
		VALUES (now(), $1, $2, $3, $4, now()) RETURNING id`, userID, name, mobile, email).Scan(&id)
	if err != nil {
		serverError(w, err)
		return
	}
	seeOther(w, r, routePath(app, nameExDetail, strconv.FormatInt(id, 10)))
}

func canViewExEmployee(actor usersLib.Actor, ownerUserID int64) bool {
	return actor.Superuser || ownerUserID == actor.UserID
}

func exDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := parseID(r)
	if !ok {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	actor, _ := currentActor(app, ctx)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	var x ExEmployee
	err = pool.QueryRow(ctx, `SELECT id, created_at, user_id, name, mobile, email, terminated_at FROM hr.hr_ex_employees WHERE id = $1`, id).
		Scan(&x.ID, &x.CreatedAt, &x.UserID, &x.Name, &x.Mobile, &x.Email, &x.TerminatedAt)
	if err != nil {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	if !canViewExEmployee(actor, x.UserID) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   x.Name,
		Sidebar: exEmployeeRecordSidebar(app, id, x.Name),
		Crumbs:  exEmployeeCrumbs(app, id, x.Name),
		Main: fragments.Detail(fragments.DetailView{Title: x.Name, Fields: []fragments.Field{
			{Label: "Mobile", Value: string(x.Mobile)},
			{Label: "Email", Value: x.Email},
			{Label: "Terminated at", Value: x.TerminatedAt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04")},
		}}),
	})
}
