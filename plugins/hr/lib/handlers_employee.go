package lib

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
)

func parseID(r *http.Request) (int64, bool) {
	s := r.PathValue("id")
	if s == "" {
		s = strings.TrimPrefix(r.URL.Path, "/")
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func employeeCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "New employee",
		Sidebar: hrSidebar(app, "people"),
		Modal:   true,
		Main:    employeeFormMain(app, "New employee", routePath(app, nameEmpCreateSub), fragments.EmployeeValues{}, "", true, actorCanEditAdmin(app, r)),
	})
}

func employeeCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vals, files := requestForm(r)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	person := personInput{Name: first(vals, "name"), Mobile: first(vals, "mobile"), Email: first(vals, "email")}
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		renderEmployeeFormError(app, w, r, "New employee", routePath(app, nameEmpCreateSub), vals, err.Error(), true)
		return
	}
	// provision a new unassigned user with a generated password
	password, _ := generateRandomPassword(app, ctx, 16)
	userID, err := createHrUser(ctx, pool, app, person.Name, person.Mobile, person.Email, RoleUnassigned, password)
	if err != nil {
		renderEmployeeFormError(app, w, r, "New employee", routePath(app, nameEmpCreateSub), vals, err.Error(), true)
		return
	}
	profile := profileFromVals(vals)
	id, err := createEmployeeForUser(ctx, pool, app, userID, person, profile, files, actorCanEditAdmin(app, r))
	if err != nil {
		renderEmployeeFormError(app, w, r, "New employee", routePath(app, nameEmpCreateSub), vals, err.Error(), true)
		return
	}
	// best-effort portal credentials email
	sendPortalCredentialsEmail(app, ctx, person.Email, person.Name, password)
	seeOther(w, r, routePath(app, nameEmpDetail, strconv.FormatInt(id, 10)))
}

func employeeDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	emp, found, err := findEmployeeScoped(ctx, pool, id, actor, Allowed(app, AllowHrPeopleView, actor.Role))
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	editHref := ""
	if actorAllowed(app, AllowEmployeeMutate, actor) {
		editHref = routePath(app, nameEmpEdit, strconv.FormatInt(id, 10))
	}
	fields := employeeDetailFields(emp)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   displayName(emp),
		Sidebar: employeeRecordSidebar(app, ctx, id, displayName(emp), "detail"),
		Crumbs:  employeeCrumbs(app, id, displayName(emp)),
		Main:    fragments.Detail(fragments.DetailView{Title: displayName(emp), Fields: fields, EditHref: editHref}),
	})
}

func employeeEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := parseID(r)
	if !ok {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	emp, found, err := getEmployee(ctx, pool, id)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Edit employee",
		Sidebar: employeeRecordSidebar(app, ctx, id, displayName(emp), "detail"),
		Modal:   true,
		Main:    employeeFormMain(app, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), employeeValuesFromModel(emp), "", false, actorCanEditAdmin(app, r)),
	})
}

func employeeEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := parseID(r)
	if !ok {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	vals, files := requestForm(r)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	existing, found, err := getEmployee(ctx, pool, id)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	person := personInput{Name: first(vals, "name"), Mobile: first(vals, "mobile"), Email: first(vals, "email")}
	if err := validatePerson(person.Name, person.Mobile, person.Email); err != nil {
		renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, err.Error(), false)
		return
	}
	profile := profileFromVals(vals)
	if err := applyEmployeeUploads(ctx, app, id, existing.UserID, files, &profile, &existing); err != nil {
		renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, err.Error(), false)
		return
	}
	// update core + profile
	tx, err := pool.Begin(ctx)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET name=$2, mobile=$3, email=$4, updated_at=now() WHERE id=$1`, id, nullable(person.Name), nullable(person.Mobile), nullable(person.Email)); err != nil {
		renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, err.Error(), false)
		return
	}
	if err := applyProfile(ctx, tx, id, profile); err != nil {
		renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, err.Error(), false)
		return
	}
	// admin-only fields (only for admins editing others); self-edit cannot escalate
	if actorCanEditAdmin(app, r) {
		if err := applyAdminEmployment(ctx, tx, id, profile); err != nil {
			renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, err.Error(), false)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		serverError(w, err)
		return
	}
	seeOther(w, r, routePath(app, nameEmpDetail, strconv.FormatInt(id, 10)))
}

func employeeDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Delete employee",
		Sidebar: employeeRecordSidebar(app, r.Context(), id, "", "detail"),
		Modal:   true,
		Main:    fragments.DeleteConfirm(fragments.ConfirmDelete{Title: "Delete employee", Message: "Delete this employee record?", Action: routePath(app, nameEmpDeleteSub, strconv.FormatInt(id, 10))}),
	})
}

func employeeDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := parseID(r)
	if !ok {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if _, err := pool.Exec(ctx, `DELETE FROM hr.hr_employees WHERE id = $1`, id); err != nil {
		renderPage(app, w, r, statusFor(err), fragments.Page{Title: "Delete employee", Main: fragments.DeleteConfirm(fragments.ConfirmDelete{Title: "Delete employee", Message: err.Error(), Action: routePath(app, nameEmpDeleteSub, strconv.FormatInt(id, 10))})})
		return
	}
	seeOther(w, r, routePath(app, namePeople))
}

func employeeTerminateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Terminate employee",
		Sidebar: employeeRecordSidebar(app, r.Context(), id, "", "detail"),
		Modal:   true,
		Main:    fragments.Terminate(fragments.TerminateForm{Title: "Terminate employee", Action: routePath(app, nameEmpTermSub, strconv.FormatInt(id, 10))}),
	})
}

func employeeTerminateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := parseID(r)
	if !ok {
		seeOther(w, r, routePath(app, namePeople))
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := terminateEmployee(ctx, pool, id); err != nil {
		renderPage(app, w, r, statusFor(err), fragments.Page{Title: "Terminate employee", Modal: true, Main: fragments.Terminate(fragments.TerminateForm{Title: err.Error(), Action: routePath(app, nameEmpTermSub, strconv.FormatInt(id, 10))})})
		return
	}
	var exID int64
	_ = pool.QueryRow(ctx, `SELECT id FROM hr.hr_ex_employees ORDER BY id DESC LIMIT 1`).Scan(&exID)
	seeOther(w, r, routePath(app, nameExDetail, strconv.FormatInt(exID, 10)))
}

func actorCanEditAdmin(app *core.App, r *http.Request) bool {
	actor, ok := currentActor(app, r.Context())
	return ok && actor.Superuser
}

func renderEmployeeFormError(app *core.App, w http.ResponseWriter, r *http.Request, title, action string, vals url.Values, errMsg string, isCreate bool) {
	v := employeeValuesFromVals(vals)
	renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: title, Modal: true, Main: employeeFormMain(app, title, action, v, errMsg, isCreate, actorCanEditAdmin(app, r))})
}
