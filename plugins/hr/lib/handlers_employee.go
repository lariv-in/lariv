package lib

import (
	"context"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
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
	userID, err := parseInt64(first(vals, "user_id"))
	if err != nil || userID <= 0 {
		renderEmployeeFormError(app, w, r, "New employee", routePath(app, nameEmpCreateSub), vals, "user is required", true)
		return
	}
	user, found, err := findUserByID(ctx, pool, userID)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		renderEmployeeFormError(app, w, r, "New employee", routePath(app, nameEmpCreateSub), vals, "selected user not found", true)
		return
	}
	person := personInput{Name: user.Name, Mobile: string(user.Phone), Email: str(user.Email)}
	profile := profileFromVals(vals)
	id, err := createEmployeeForUser(ctx, pool, app, userID, person, profile, files, actorCanEditAdmin(app, r))
	if err != nil {
		renderEmployeeFormError(app, w, r, "New employee", routePath(app, nameEmpCreateSub), vals, err.Error(), true)
		return
	}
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
	emp, found, err := findEmployeeScoped(ctx, pool, id, actor)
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
	fields := employeeDetailFieldsWithDB(ctx, pool, emp)
	var actions []templ.Component
	for _, act := range EmployeeDetailActions(app) {
		if act.Render != nil {
			if c := act.Render(app, ctx, id); c != nil {
				actions = append(actions, c)
			}
		}
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   displayName(emp),
		Sidebar: employeeRecordSidebar(app, ctx, id, displayName(emp), "detail"),
		Crumbs:  employeeCrumbs(app, id, displayName(emp)),
		Main:    fragments.Detail(fragments.DetailView{Title: displayName(emp), Fields: fields, EditHref: editHref, Actions: actions}),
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
	canAdmin := actorCanEditAdmin(app, r)
	userID := existing.UserID
	if canAdmin {
		if raw := strings.TrimSpace(first(vals, "user_id")); raw != "" {
			parsedUID, err := parseInt64(raw)
			if err != nil || parsedUID <= 0 {
				renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, "user is required", false)
				return
			}
			if _, found, err := findUserByID(ctx, pool, parsedUID); err != nil {
				serverError(w, err)
				return
			} else if !found {
				renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, "selected user not found", false)
				return
			}
			if parsedUID != existing.UserID {
				var dup int
				if err := pool.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE user_id = $1 AND id <> $2`, parsedUID, existing.ID).Scan(&dup); err != nil {
					serverError(w, err)
					return
				}
				if dup > 0 {
					renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, "user already has an employee record", false)
					return
				}
			}
			userID = parsedUID
		}
	}
	profile := profileFromVals(vals)
	if err := saveEmployeeProfile(ctx, app, pool, existing, userID, profile, files, canAdmin); err != nil {
		renderEmployeeFormError(app, w, r, "Edit employee", routePath(app, nameEmpEditSub, strconv.FormatInt(id, 10)), vals, err.Error(), false)
		return
	}
	seeOther(w, r, routePath(app, nameEmpDetail, strconv.FormatInt(id, 10)))
}

func employeeSelfEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := currentActor(app, ctx)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	emp, found, err := employeeForUser(ctx, pool, actor.UserID)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		seeOther(w, r, selfProfilePath(app))
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit employee details",
		Modal: true,
		Main:  employeeFormMain(app, "Edit employee details", routePath(app, nameSelfEmpSub), employeeValuesFromModel(emp), "", false, false),
	})
}

func employeeSelfEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := currentActor(app, ctx)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	existing, found, err := employeeForUser(ctx, pool, actor.UserID)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		seeOther(w, r, selfProfilePath(app))
		return
	}
	vals, files := requestForm(r)
	profile := profileFromVals(vals)
	// Strip admin-exclusive fields on self-service updates.
	profile.Verified = false
	profile.ManagerID = nil
	profile.EmployeeCode = ""
	profile.DateOfJoining = ""
	profile.ProbationEndDate = ""
	profile.ScheduleID = existing.ScheduleID
	profile.BaseSalary = ""
	profile.NetMonthlySalaryBeforeTax = ""
	profile.HourlyWage = ""
	if err := saveEmployeeProfile(ctx, app, pool, existing, existing.UserID, profile, files, false); err != nil {
		v := employeeValuesFromVals(vals)
		v.UserID = itoa64(existing.UserID)
		v.UserDisplay = existing.User.Name
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit employee details",
			Modal: true,
			Main:  employeeFormMain(app, "Edit employee details", routePath(app, nameSelfEmpSub), v, err.Error(), false, false),
		})
		return
	}
	seeOther(w, r, selfProfilePath(app))
}

func saveEmployeeProfile(ctx context.Context, app *core.App, pool *pgxpool.Pool, existing Employee, userID int64, profile employeeProfileInput, files map[string]*multipart.FileHeader, applyAdmin bool) error {
	if err := applyEmployeeUploads(ctx, app, existing.ID, existing.UserID, files, &profile, &existing); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if applyAdmin && userID > 0 && userID != existing.UserID {
		if _, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET user_id=$2, updated_at=now() WHERE id=$1`, existing.ID, userID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE hr.hr_employees SET updated_at=now() WHERE id=$1`, existing.ID); err != nil {
			return err
		}
	}
	if err := applyProfile(ctx, tx, existing.ID, profile); err != nil {
		return err
	}
	if applyAdmin {
		if err := applyAdminEmployment(ctx, tx, existing.ID, profile); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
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
