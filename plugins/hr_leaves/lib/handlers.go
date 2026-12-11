package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_leaves/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const routeOwner = "hr_leaves"

var errPool = errors.New("pg pool not found")

func poolOf(app *core.App) (*pgxpool.Pool, error) {
	p, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || p == nil {
		return nil, errPool
	}
	return p, nil
}

func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	return httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody))
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Shell(app, ctx, fragments.PageFrom(ctx)))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Nav(app, fragments.PageFrom(ctx)))
}

func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	if page.Menu == "" {
		page.Menu = leaveMenu(r.URL.Path)
	}
	req := r.WithContext(httplib.ContextWithApp(fragments.WithPage(r.Context(), page), app))
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, req)
		return
	}
	reg, err := httplib.FromApp(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		http.Error(w, fmt.Sprintf("html fragment %q is not registered", name), http.StatusInternalServerError)
		return
	}
	comp := frag.Render(app, req.Context())
	if comp == nil {
		http.Error(w, "nil component", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := comp.Render(req.Context(), &buf); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func actorInfo(app *core.App, r *http.Request) (int64, bool) {
	actor, ok := hr.CurrentActor(app, r.Context())
	if !ok {
		return 0, false
	}
	return actor.UserID, actor.Superuser
}

func userID(app *core.App, r *http.Request) int64 {
	id, _ := actorInfo(app, r)
	return id
}

func actorMayApprove(ctx context.Context, pool *pgxpool.Pool, actorID int64, isSuper bool, targetUserID int64) bool {
	if isSuper {
		return true
	}
	if actorID <= 0 {
		return false
	}
	var mgr *int64
	err := pool.QueryRow(ctx, `SELECT manager_id FROM hr.hr_employees WHERE user_id = $1 ORDER BY id LIMIT 1`, targetUserID).Scan(&mgr)
	if err != nil || mgr == nil {
		return false
	}
	return *mgr == actorID
}

func applications(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderLeavesList(app, w, r, "applications", "Leave Applications", path(app, "applications", 0))
}

func approved(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderLeavesList(app, w, r, "approved", "Leaves Approved", path(app, "approved", 0))
}

func rejected(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderLeavesList(app, w, r, "rejected", "Leaves Rejected", path(app, "rejected", 0))
}

func renderLeavesList(app *core.App, w http.ResponseWriter, r *http.Request, mode, title, action string) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	vals := requestValues(r)
	q := trimQ(vals)
	actorID, isSuper := actorInfo(app, r)

	from := `
		FROM hr_leaves.hr_leave_applications l
		LEFT JOIN users.users u ON u.id = l.applied_by_id
		WHERE 1=1`

	var args []any
	argIdx := 1
	switch mode {
	case "all", "applications":
		if !isSuper {
			from += fmt.Sprintf(` AND l.applied_by_id = $%d`, argIdx)
			args = append(args, actorID)
			argIdx++
		}
	case "approved":
		from += ` AND l.status = 'approved'`
		if !isSuper {
			from += fmt.Sprintf(` AND l.applied_by_id = $%d`, argIdx)
			args = append(args, actorID)
			argIdx++
		}
	case "rejected":
		from += ` AND l.status = 'rejected'`
		if !isSuper {
			from += fmt.Sprintf(` AND l.applied_by_id = $%d`, argIdx)
			args = append(args, actorID)
			argIdx++
		}
	}
	search, err := hr.NewListSearch(r.Context(), pool, hr.LeaveSearchModel(), q)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cond, args := search.Condition("l", args, func(n int) string {
		return fmt.Sprintf("LOWER(COALESCE(u.name, '')) LIKE $%d", n)
	})
	if cond != "" {
		from += " AND " + cond
	}
	argIdx = len(args) + 1

	var total int64
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	pg := newPaging(action, vals, total)
	sql := `SELECT l.id, COALESCE(u.name, 'User #' || l.applied_by_id::text),
		CASE WHEN l.start_date = l.end_date THEN to_char(l.start_date, 'YYYY-MM-DD')
		     ELSE to_char(l.start_date, 'YYYY-MM-DD') || ' – ' || to_char(l.end_date, 'YYYY-MM-DD') END,
		l.leave_type,
		initcap(l.status) AS status` + from +
		fmt.Sprintf(` ORDER BY l.start_date DESC, l.id DESC LIMIT $%d OFFSET $%d`, argIdx, argIdx+1)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rs.Close()
	var rows []fragments.LeaveRow
	for rs.Next() {
		var id int64
		var uname, d, lt, st string
		if err := rs.Scan(&id, &uname, &d, &lt, &st); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		row := fragments.LeaveRow{
			ID:        id,
			UserName:  uname,
			Date:      d,
			LeaveType: LeaveTypeName(lt),
			Status:    st,
			Href:      path(app, "detail", id),
		}
		if st == "Pending" {
			row.EditHref = path(app, "edit", id)
			row.DeleteHref = path(app, "delete", id)
		}
		rows = append(rows, row)
	}
	if err := rs.Err(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: title,
		Main: fragments.LeaveList(fragments.LeaveListView{
			Title:      title,
			StorageKey: "hr-leaves-" + mode,
			Rows:       rows,
			Query:      q,
			Schema:     search.Schema,
			Error:      search.Error,
			Action:     action,
			CreateHref: path(app, "create", 0),
			Page:       pg.Page,
			Pages:      pg.Pages,
			PageSize:   pg.PageSize,
			PrevHref:   pg.PrevHref,
			NextHref:   pg.NextHref,
		}),
	})
}

func loadUsers(ctx context.Context, pool *pgxpool.Pool) []fragments.UserOption {
	rs, err := pool.Query(ctx, `SELECT id, COALESCE(NULLIF(name,''), email, 'User #' || id::text) FROM users.users ORDER BY id`)
	if err != nil {
		return nil
	}
	defer rs.Close()
	var out []fragments.UserOption
	for rs.Next() {
		var id int64
		var label string
		if err := rs.Scan(&id, &label); err == nil {
			out = append(out, fragments.UserOption{ID: strconv.FormatInt(id, 10), Label: label})
		}
	}
	return out
}

func loadLeaveTypeOptions() []fragments.LeaveTypeOption {
	var out []fragments.LeaveTypeOption
	for _, lt := range LeaveTypes {
		if lt.IsActive {
			out = append(out, fragments.LeaveTypeOption{
				Code:  lt.Code,
				Label: lt.Name,
			})
		}
	}
	return out
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defaultUID := ""
	if uid := userID(app, r); uid > 0 {
		defaultUID = strconv.FormatInt(uid, 10)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New leave application",
		Modal: true,
		Main: fragments.LeaveForm(fragments.LeaveFormView{
			Title:      "New leave application",
			Action:     path(app, "create_submit", 0),
			UserID:     defaultUID,
			DayPart:    DayPartFull,
			Users:      loadUsers(r.Context(), pool),
			LeaveTypes: loadLeaveTypeOptions(),
		}),
	})
}

func parseMultipartOrForm(r *http.Request) error {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return r.ParseMultipartForm(32 << 20)
	}
	return r.ParseForm()
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uidStr := strings.TrimSpace(r.PostForm.Get("applied_by_id"))
	startStr := strings.TrimSpace(r.PostForm.Get("start_date"))
	endStr := strings.TrimSpace(r.PostForm.Get("end_date"))
	if endStr == "" {
		endStr = startStr
	}
	dayPart := strings.TrimSpace(r.PostForm.Get("day_part"))
	if dayPart == "" {
		dayPart = DayPartFull
	}
	ltCode := strings.TrimSpace(r.PostForm.Get("leave_type"))
	reason := strings.TrimSpace(r.PostForm.Get("reason"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New leave application",
			Main: fragments.LeaveForm(fragments.LeaveFormView{
				Title:      "New leave application",
				Action:     path(app, "create_submit", 0),
				UserID:     uidStr,
				StartDate:  startStr,
				EndDate:    endStr,
				DayPart:    dayPart,
				LeaveType:  ltCode,
				Reason:     reason,
				Users:      loadUsers(r.Context(), pool),
				LeaveTypes: loadLeaveTypeOptions(),
				Error:      msg,
			}),
		})
	}

	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		renderErr("user is required")
		return
	}
	if ltCode == "" {
		renderErr("leave type is required")
		return
	}
	lt, found := GetLeaveType(ltCode)
	if !found || !lt.IsActive {
		renderErr("invalid leave type")
		return
	}
	sd, err := time.Parse("2006-01-02", startStr)
	if err != nil {
		renderErr("valid start date is required")
		return
	}
	ed, err := time.Parse("2006-01-02", endStr)
	if err != nil {
		renderErr("valid end date is required")
		return
	}
	if (dayPart == DayPartFirstHalf || dayPart == DayPartSecondHalf) && !lt.AllowHalfDay {
		renderErr("half-day leave is not allowed for " + lt.Name)
		return
	}
	workingDays, err := ComputeWorkingDays(r.Context(), app, pool, uid, sd, ed, dayPart, lt.SandwichWeekendsHolidays)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if workingDays <= 0 {
		renderErr("selected dates have 0 working days")
		return
	}

	var id int64
	err = pool.QueryRow(r.Context(),
		`INSERT INTO hr_leaves.hr_leave_applications
		 (created_at, updated_at, applied_by_id, leave_type, start_date, end_date, day_part, working_days, reason, status)
		 VALUES (now(), now(), $1, $2, $3::date, $4::date, $5, $6, $7, 'pending') RETURNING id`,
		uid, lt.Code, startStr, endStr, dayPart, workingDays, reason).Scan(&id)
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func detail(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var uid int64
	var uname, d, dayPart, ltCode, reason, status, rejReason string
	var workingDays float64
	err = pool.QueryRow(r.Context(),
		`SELECT l.applied_by_id, COALESCE(u.name, 'User #' || l.applied_by_id::text),
		 CASE WHEN l.start_date = l.end_date THEN to_char(l.start_date, 'YYYY-MM-DD')
		      ELSE to_char(l.start_date, 'YYYY-MM-DD') || ' – ' || to_char(l.end_date, 'YYYY-MM-DD') END,
		 l.day_part, l.working_days::double precision,
		 l.leave_type,
		 COALESCE(l.reason, ''),
		 initcap(l.status),
		 COALESCE(l.decision_reason, '')
		 FROM hr_leaves.hr_leave_applications l
		 LEFT JOIN users.users u ON u.id = l.applied_by_id
		 WHERE l.id = $1`, id).Scan(&uid, &uname, &d, &dayPart, &workingDays, &ltCode, &reason, &status, &rejReason)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	actorID, isSuper := actorInfo(app, r)
	canApprove := actorMayApprove(r.Context(), pool, actorID, isSuper, uid)
	if !isSuper && uid != actorID && !canApprove {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	v := fragments.LeaveDetailView{
		Title:           "Leave #" + strconv.FormatInt(id, 10),
		UserName:        uname,
		Date:            d,
		WorkingDays:     formatDays(workingDays),
		DayPart:         dayPart,
		LeaveType:       LeaveTypeName(ltCode),
		Reason:          reason,
		Status:          status,
		RejectionReason: rejReason,
	}
	switch status {
	case "Pending":
		v.EditHref = path(app, "edit", id)
		v.DeleteHref = path(app, "delete", id)
		if canApprove {
			v.ApproveHref = path(app, "approve", id)
			v.RejectHref = path(app, "reject", id)
		}
	case "Approved":
		if canApprove {
			v.RevokeApprovalHref = path(app, "revoke_approval", id)
		}
	case "Rejected":
		if canApprove {
			v.RevokeRejectionHref = path(app, "revoke_rejection", id)
		}
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: v.Title,
		Main:  fragments.LeaveDetail(v),
	})
}

func editForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var uid int64
	var sd, ed, dayPart, ltCode, reason string
	err = pool.QueryRow(r.Context(),
		`SELECT applied_by_id, to_char(start_date, 'YYYY-MM-DD'), to_char(end_date, 'YYYY-MM-DD'), day_part, leave_type, COALESCE(reason, '')
		 FROM hr_leaves.hr_leave_applications WHERE id = $1`, id).Scan(&uid, &sd, &ed, &dayPart, &ltCode, &reason)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	if !isSuper && uid != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit leave application",
		Modal: true,
		Main: fragments.LeaveForm(fragments.LeaveFormView{
			Title:      "Edit leave application",
			Action:     path(app, "edit_submit", id),
			DeleteHref: path(app, "delete", id),
			UserID:     strconv.FormatInt(uid, 10),
			StartDate:  sd,
			EndDate:    ed,
			DayPart:    dayPart,
			LeaveType:  ltCode,
			Reason:     reason,
			Users:      loadUsers(r.Context(), pool),
			LeaveTypes: loadLeaveTypeOptions(),
		}),
	})
}

func editSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	var existingUID int64
	var status string
	if err := pool.QueryRow(r.Context(), `SELECT applied_by_id, status FROM hr_leaves.hr_leave_applications WHERE id = $1`, id).Scan(&existingUID, &status); err != nil {
		http.NotFound(w, r)
		return
	}
	if !isSuper && existingUID != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if status != StatusPending {
		http.Error(w, "only pending applications can be edited", http.StatusUnprocessableEntity)
		return
	}
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uidStr := strings.TrimSpace(r.PostForm.Get("applied_by_id"))
	startStr := strings.TrimSpace(r.PostForm.Get("start_date"))
	endStr := strings.TrimSpace(r.PostForm.Get("end_date"))
	if endStr == "" {
		endStr = startStr
	}
	dayPart := strings.TrimSpace(r.PostForm.Get("day_part"))
	if dayPart == "" {
		dayPart = DayPartFull
	}
	ltCode := strings.TrimSpace(r.PostForm.Get("leave_type"))
	reason := strings.TrimSpace(r.PostForm.Get("reason"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit leave application",
			Main: fragments.LeaveForm(fragments.LeaveFormView{
				Title:      "Edit leave application",
				Action:     path(app, "edit_submit", id),
				DeleteHref: path(app, "delete", id),
				UserID:     uidStr,
				StartDate:  startStr,
				EndDate:    endStr,
				DayPart:    dayPart,
				LeaveType:  ltCode,
				Reason:     reason,
				Users:      loadUsers(r.Context(), pool),
				LeaveTypes: loadLeaveTypeOptions(),
				Error:      msg,
			}),
		})
	}

	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		renderErr("user is required")
		return
	}
	if ltCode == "" {
		renderErr("leave type is required")
		return
	}
	lt, found := GetLeaveType(ltCode)
	if !found || !lt.IsActive {
		renderErr("invalid leave type")
		return
	}
	sd, err := time.Parse("2006-01-02", startStr)
	if err != nil {
		renderErr("valid start date is required")
		return
	}
	ed, err := time.Parse("2006-01-02", endStr)
	if err != nil {
		renderErr("valid end date is required")
		return
	}
	if (dayPart == DayPartFirstHalf || dayPart == DayPartSecondHalf) && !lt.AllowHalfDay {
		renderErr("half-day leave is not allowed for " + lt.Name)
		return
	}
	workingDays, err := ComputeWorkingDays(r.Context(), app, pool, uid, sd, ed, dayPart, lt.SandwichWeekendsHolidays)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if workingDays <= 0 {
		renderErr("selected dates have 0 working days")
		return
	}

	_, err = pool.Exec(r.Context(),
		`UPDATE hr_leaves.hr_leave_applications
		 SET applied_by_id=$2, leave_type=$3, start_date=$4::date, end_date=$5::date, day_part=$6, working_days=$7, reason=$8, updated_at=now()
		 WHERE id=$1`,
		id, uid, lt.Code, startStr, endStr, dayPart, workingDays, reason)
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	var uid int64
	if err := pool.QueryRow(r.Context(), `SELECT applied_by_id FROM hr_leaves.hr_leave_applications WHERE id = $1`, id).Scan(&uid); err != nil {
		http.NotFound(w, r)
		return
	}
	if !isSuper && uid != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Delete leave",
		Modal: true,
		Main:  fragments.ConfirmAction("Delete leave", path(app, "delete_submit", id), "Delete this leave application?", "Delete", ""),
	})
}

func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	var uid int64
	if err := pool.QueryRow(r.Context(), `SELECT applied_by_id FROM hr_leaves.hr_leave_applications WHERE id = $1`, id).Scan(&uid); err != nil {
		http.NotFound(w, r)
		return
	}
	if !isSuper && uid != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr_leaves.hr_leave_applications WHERE id = $1`, id)
	http.Redirect(w, r, path(app, "applications", 0), http.StatusSeeOther)
}

func approveForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Approve leave",
		Modal: true,
		Main:  fragments.ConfirmAction("Approve leave", path(app, "approve_submit", id), "Approve this leave application?", "Approve", ""),
	})
}

func approve(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := approveLeave(r.Context(), pool, id, userID(app, r)); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Approve leave",
			Main:  fragments.ConfirmAction("Approve leave", path(app, "approve_submit", id), "Approve this leave application?", "Approve", err.Error()),
		})
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func rejectForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Reject leave",
		Modal: true,
		Main:  fragments.RejectForm(path(app, "reject_submit", id), ""),
	})
}

func reject(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var reason *string
	_ = parseMultipartOrForm(r)
	if v := strings.TrimSpace(r.PostForm.Get("reason")); v != "" {
		reason = &v
	} else if v := strings.TrimSpace(r.URL.Query().Get("reason")); v != "" {
		reason = &v
	}
	if err := rejectLeave(r.Context(), pool, id, userID(app, r), reason); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Reject leave",
			Main:  fragments.RejectForm(path(app, "reject_submit", id), err.Error()),
		})
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func revokeRejectionForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Revoke leave rejection",
		Modal: true,
		Main:  fragments.ConfirmAction("Revoke rejection", path(app, "revoke_rejection_submit", id), "Revoke rejection for this leave application?", "Revoke", ""),
	})
}

func revokeRejection(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := revokeLeaveDecision(r.Context(), pool, id); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Revoke leave rejection",
			Main:  fragments.ConfirmAction("Revoke rejection", path(app, "revoke_rejection_submit", id), "Revoke rejection for this leave application?", "Revoke", err.Error()),
		})
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func revokeApprovalForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Revoke leave approval",
		Modal: true,
		Main:  fragments.ConfirmAction("Revoke approval", path(app, "revoke_approval_submit", id), "Revoke approval and restore leave balance?", "Revoke", ""),
	})
}

func revokeApprovalSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := revokeLeaveDecision(r.Context(), pool, id); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Revoke leave approval",
			Main:  fragments.ConfirmAction("Revoke approval", path(app, "revoke_approval_submit", id), "Revoke approval and restore leave balance?", "Revoke", err.Error()),
		})
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func leaveMenu(path string) string {
	path = strings.TrimPrefix(path, httplib.NavPrefix)
	path = strings.TrimPrefix(path, httplib.PartialPrefix)
	if strings.Contains(path, "/approved") {
		return "leaves_approved"
	}
	if strings.Contains(path, "/rejected") {
		return "leaves_rejected"
	}
	return "leave_applications"
}

func path(app *core.App, name string, id int64, extra ...string) string {
	args := append([]string{}, extra...)
	if id > 0 {
		args = append([]string{strconv.FormatInt(id, 10)}, args...)
	}
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}
