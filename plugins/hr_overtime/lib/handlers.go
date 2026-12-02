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
	"github.com/lariv-in/lariv/plugins/hr_overtime/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const routeOwner = "hr_overtime"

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
		page.Menu = overtimeMenu(r.URL.Path)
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

func overtimeTabs(app *core.App, active string) []fragments.TabLink {
	return []fragments.TabLink{
		{Label: "All", Href: path(app, "list", 0), Active: active == "all"},
		{Label: "Applications", Href: path(app, "applications", 0), Active: active == "applications"},
		{Label: "Approvals", Href: path(app, "approvals", 0), Active: active == "approvals"},
		{Label: "Approved", Href: path(app, "approved", 0), Active: active == "approved"},
	}
}

func list(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderApplicationsList(app, w, r, "all", "Overtime", path(app, "list", 0))
}

func applications(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderApplicationsList(app, w, r, "applications", "Overtime Applications", path(app, "applications", 0))
}

func approvals(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderApplicationsList(app, w, r, "approvals", "Overtime Approvals", path(app, "approvals", 0))
}

func renderApplicationsList(app *core.App, w http.ResponseWriter, r *http.Request, mode, title, action string) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	vals := requestValues(r)
	q := trimQ(vals)
	actorID, isSuper := actorInfo(app, r)

	from := `
		FROM hr.hr_overtime_applications o
		LEFT JOIN users.users u ON u.id = o.user_id
		LEFT JOIN hr.hr_approved_overtimes ao ON ao.overtime_application_id = o.id
		LEFT JOIN hr.hr_rejected_overtimes ro ON ro.overtime_application_id = o.id
		WHERE 1=1`

	var args []any
	argIdx := 1
	switch mode {
	case "all":
		if !isSuper {
			from += fmt.Sprintf(` AND o.user_id = $%d`, argIdx)
			args = append(args, actorID)
			argIdx++
		}
	case "applications":
		if !isSuper {
			from += fmt.Sprintf(` AND o.user_id = $%d`, argIdx)
			args = append(args, actorID)
			argIdx++
		}
	case "approvals":
		from += ` AND ao.id IS NULL AND ro.id IS NULL`
		if !isSuper {
			from += fmt.Sprintf(` AND EXISTS (SELECT 1 FROM hr.hr_employees e WHERE e.user_id = o.user_id AND e.manager_id = $%d)`, argIdx)
			args = append(args, actorID)
			argIdx++
		}
	}
	search, err := hr.NewListSearch(r.Context(), pool, hr.OvertimeSearchModel(), q)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cond, args := search.Condition("o", args, func(n int) string {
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
	sql := `SELECT o.id, COALESCE(u.name, 'User #' || o.user_id::text),
		o.start_time,
		o.end_time,
		CASE
			WHEN ao.id IS NOT NULL THEN 'Approved'
			WHEN ro.id IS NOT NULL THEN 'Rejected'
			ELSE 'Pending'
		END AS status` + from +
		fmt.Sprintf(` ORDER BY o.start_time DESC, o.id DESC LIMIT $%d OFFSET $%d`, argIdx, argIdx+1)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rs.Close()
	loc := usersLib.Location(app, r.Context())
	var rows []fragments.OvertimeRow
	for rs.Next() {
		var id int64
		var uname, st string
		var startAt, endAt time.Time
		if err := rs.Scan(&id, &uname, &startAt, &endAt, &st); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		rows = append(rows, fragments.OvertimeRow{
			ID:        id,
			UserName:  uname,
			StartTime: startAt.In(loc).Format("2006-01-02 15:04"),
			EndTime:   endAt.In(loc).Format("2006-01-02 15:04"),
			Status:    st,
			Href:      path(app, "detail", id),
		})
	}
	if err := rs.Err(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: title,
		Main: fragments.OvertimeList(fragments.OvertimeListView{
			Title:      title,
			StorageKey: "hr-overtime-" + mode,
			Tabs:       overtimeTabs(app, mode),
			Rows:       rows,
			Query:      q,
			Schema:     search.Schema,
			Error:      search.Error,
			Action:     action,
			CreateHref: path(app, "create", 0),
			ShowStatus: true,
			Page:       pg.Page,
			Pages:      pg.Pages,
			PageSize:   pg.PageSize,
			PrevHref:   pg.PrevHref,
			NextHref:   pg.NextHref,
		}),
	})
}

func approved(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	vals := requestValues(r)
	q := trimQ(vals)
	actorID, isSuper := actorInfo(app, r)
	action := path(app, "approved", 0)

	from := `
		FROM hr.hr_approved_overtimes ao
		LEFT JOIN users.users u ON u.id = ao.user_id
		WHERE 1=1`
	var args []any
	if !isSuper {
		from += ` AND ao.user_id = $1`
		args = append(args, actorID)
	}
	search, err := hr.NewListSearch(r.Context(), pool, hr.ApprovedOvertimeSearchModel(), q)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cond, args := search.Condition("ao", args, func(n int) string {
		return fmt.Sprintf("LOWER(COALESCE(u.name, '')) LIKE $%d", n)
	})
	if cond != "" {
		from += " AND " + cond
	}
	var total int64
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	pg := newPaging(action, vals, total)
	sql := `SELECT ao.id, COALESCE(u.name, 'User #' || ao.user_id::text),
		ao.start_time,
		ao.end_time,
		COALESCE(ao.overtime_application_id, 0)` + from +
		fmt.Sprintf(` ORDER BY ao.start_time DESC, ao.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rs.Close()
	loc := usersLib.Location(app, r.Context())
	var rows []fragments.OvertimeRow
	for rs.Next() {
		var id, appID int64
		var uname string
		var startAt, endAt time.Time
		if err := rs.Scan(&id, &uname, &startAt, &endAt, &appID); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		href := ""
		if appID > 0 {
			href = path(app, "detail", appID)
		}
		rows = append(rows, fragments.OvertimeRow{
			ID:        id,
			UserName:  uname,
			StartTime: startAt.In(loc).Format("2006-01-02 15:04"),
			EndTime:   endAt.In(loc).Format("2006-01-02 15:04"),
			Href:      href,
		})
	}
	if err := rs.Err(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	createHref := ""
	if isSuper {
		createHref = path(app, "approved_create", 0)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Approved Overtime",
		Main: fragments.OvertimeList(fragments.OvertimeListView{
			Title:      "Approved Overtime",
			StorageKey: "hr-overtime-approved",
			Tabs:       overtimeTabs(app, "approved"),
			Rows:       rows,
			Query:      q,
			Schema:     search.Schema,
			Error:      search.Error,
			Action:     action,
			CreateHref: createHref,
			ShowStatus: false,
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

func approvedCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New approved overtime",
		Modal: true,
		Main: fragments.OvertimeForm(fragments.OvertimeFormView{
			Title:      "New approved overtime",
			Action:     path(app, "approved_create_submit", 0),
			ShowReason: false,
			Users:      loadUsers(r.Context(), pool),
		}),
	})
}

func approvedCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	actorID, _ := actorInfo(app, r)
	uidStr := strings.TrimSpace(r.PostForm.Get("user_id"))
	startStr := strings.TrimSpace(r.PostForm.Get("start_time"))
	endStr := strings.TrimSpace(r.PostForm.Get("end_time"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New approved overtime",
			Main: fragments.OvertimeForm(fragments.OvertimeFormView{
				Title:      "New approved overtime",
				Action:     path(app, "approved_create_submit", 0),
				UserID:     uidStr,
				StartTime:  startStr,
				EndTime:    endStr,
				ShowReason: false,
				Users:      loadUsers(r.Context(), pool),
				Error:      msg,
			}),
		})
	}

	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		renderErr("user is required")
		return
	}
	loc := usersLib.Location(app, r.Context())
	startAt, err := parseDateTime(startStr, loc)
	if err != nil {
		renderErr("valid start_time is required")
		return
	}
	endAt, err := parseDateTime(endStr, loc)
	if err != nil {
		renderErr("valid end_time is required")
		return
	}
	if !endAt.After(startAt) {
		renderErr("end_time must be after start_time")
		return
	}
	_, err = pool.Exec(r.Context(),
		`INSERT INTO hr.hr_approved_overtimes (created_at, user_id, start_time, end_time, approved_by_id, approved_at)
		 VALUES (now(), $1, $2, $3, $4, now())`,
		uid, startAt, endAt, actorID)
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, path(app, "approved", 0), http.StatusSeeOther)
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, _ := actorInfo(app, r)
	defaultUID := ""
	if actorID > 0 {
		defaultUID = strconv.FormatInt(actorID, 10)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New overtime application",
		Modal: true,
		Main: fragments.OvertimeForm(fragments.OvertimeFormView{
			Title:      "New overtime application",
			Action:     path(app, "create_submit", 0),
			UserID:     defaultUID,
			ShowReason: true,
			Users:      loadUsers(r.Context(), pool),
		}),
	})
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uidStr := strings.TrimSpace(r.PostForm.Get("user_id"))
	startStr := strings.TrimSpace(r.PostForm.Get("start_time"))
	endStr := strings.TrimSpace(r.PostForm.Get("end_time"))
	reason := strings.TrimSpace(r.PostForm.Get("reason"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New overtime application",
			Main: fragments.OvertimeForm(fragments.OvertimeFormView{
				Title:      "New overtime application",
				Action:     path(app, "create_submit", 0),
				UserID:     uidStr,
				StartTime:  startStr,
				EndTime:    endStr,
				Reason:     reason,
				ShowReason: true,
				Users:      loadUsers(r.Context(), pool),
				Error:      msg,
			}),
		})
	}

	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		renderErr("user is required")
		return
	}
	loc := usersLib.Location(app, r.Context())
	startAt, err := parseDateTime(startStr, loc)
	if err != nil {
		renderErr("valid start_time is required")
		return
	}
	endAt, err := parseDateTime(endStr, loc)
	if err != nil {
		renderErr("valid end_time is required")
		return
	}
	if !endAt.After(startAt) {
		renderErr("end_time must be after start_time")
		return
	}

	var id int64
	err = pool.QueryRow(r.Context(),
		`INSERT INTO hr.hr_overtime_applications (created_at, updated_at, user_id, start_time, end_time, reason)
		 VALUES (now(), now(), $1, $2, $3, $4) RETURNING id`,
		uid, startAt, endAt, reason).Scan(&id)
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
	var uname, reason, status string
	var startAt, endAt time.Time
	err = pool.QueryRow(r.Context(),
		`SELECT o.user_id, COALESCE(u.name, 'User #' || o.user_id::text),
		 o.start_time,
		 o.end_time,
		 COALESCE(o.reason, ''),
		 CASE
			WHEN ao.id IS NOT NULL THEN 'Approved'
			WHEN ro.id IS NOT NULL THEN 'Rejected'
			ELSE 'Pending'
		 END
		 FROM hr.hr_overtime_applications o
		 LEFT JOIN users.users u ON u.id = o.user_id
		 LEFT JOIN hr.hr_approved_overtimes ao ON ao.overtime_application_id = o.id
		 LEFT JOIN hr.hr_rejected_overtimes ro ON ro.overtime_application_id = o.id
		 WHERE o.id = $1`, id).Scan(&uid, &uname, &startAt, &endAt, &reason, &status)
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
	loc := usersLib.Location(app, r.Context())

	v := fragments.OvertimeDetailView{
		Title:     "Overtime #" + strconv.FormatInt(id, 10),
		UserName:  uname,
		StartTime: startAt.In(loc).Format("2006-01-02 15:04"),
		EndTime:   endAt.In(loc).Format("2006-01-02 15:04"),
		Reason:    reason,
		Status:    status,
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
		Main:  fragments.OvertimeDetail(v),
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
	var reason string
	var startAt, endAt time.Time
	err = pool.QueryRow(r.Context(),
		`SELECT user_id, start_time, end_time, COALESCE(reason, '')
		 FROM hr.hr_overtime_applications WHERE id = $1`, id).Scan(&uid, &startAt, &endAt, &reason)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	if !isSuper && uid != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	loc := usersLib.Location(app, r.Context())
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit overtime application",
		Modal: true,
		Main: fragments.OvertimeForm(fragments.OvertimeFormView{
			Title:      "Edit overtime application",
			Action:     path(app, "edit_submit", id),
			UserID:     strconv.FormatInt(uid, 10),
			StartTime:  startAt.In(loc).Format("2006-01-02T15:04"),
			EndTime:    endAt.In(loc).Format("2006-01-02T15:04"),
			Reason:     reason,
			ShowReason: true,
			Users:      loadUsers(r.Context(), pool),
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
	if err := pool.QueryRow(r.Context(), `SELECT user_id FROM hr.hr_overtime_applications WHERE id = $1`, id).Scan(&existingUID); err != nil {
		http.NotFound(w, r)
		return
	}
	if !isSuper && existingUID != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uidStr := strings.TrimSpace(r.PostForm.Get("user_id"))
	startStr := strings.TrimSpace(r.PostForm.Get("start_time"))
	endStr := strings.TrimSpace(r.PostForm.Get("end_time"))
	reason := strings.TrimSpace(r.PostForm.Get("reason"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit overtime application",
			Main: fragments.OvertimeForm(fragments.OvertimeFormView{
				Title:      "Edit overtime application",
				Action:     path(app, "edit_submit", id),
				UserID:     uidStr,
				StartTime:  startStr,
				EndTime:    endStr,
				Reason:     reason,
				ShowReason: true,
				Users:      loadUsers(r.Context(), pool),
				Error:      msg,
			}),
		})
	}

	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		renderErr("user is required")
		return
	}
	loc := usersLib.Location(app, r.Context())
	startAt, err := parseDateTime(startStr, loc)
	if err != nil {
		renderErr("valid start_time is required")
		return
	}
	endAt, err := parseDateTime(endStr, loc)
	if err != nil {
		renderErr("valid end_time is required")
		return
	}
	if !endAt.After(startAt) {
		renderErr("end_time must be after start_time")
		return
	}

	_, err = pool.Exec(r.Context(),
		`UPDATE hr.hr_overtime_applications SET user_id=$2, start_time=$3, end_time=$4, reason=$5, updated_at=now() WHERE id=$1`,
		id, uid, startAt, endAt, reason)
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
	if err := pool.QueryRow(r.Context(), `SELECT user_id FROM hr.hr_overtime_applications WHERE id = $1`, id).Scan(&uid); err != nil {
		http.NotFound(w, r)
		return
	}
	if !isSuper && uid != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Delete overtime application",
		Modal: true,
		Main:  fragments.ConfirmAction("Delete overtime", path(app, "delete_submit", id), "Delete this overtime application?", "Delete", ""),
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
	if err := pool.QueryRow(r.Context(), `SELECT user_id FROM hr.hr_overtime_applications WHERE id = $1`, id).Scan(&uid); err != nil {
		http.NotFound(w, r)
		return
	}
	if !isSuper && uid != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr.hr_overtime_applications WHERE id = $1`, id)
	http.Redirect(w, r, path(app, "list", 0), http.StatusSeeOther)
}

func approveForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Approve overtime",
		Modal: true,
		Main:  fragments.ConfirmAction("Approve overtime", path(app, "approve_submit", id), "Approve this overtime application?", "Approve", ""),
	})
}

func approveSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)

	tx, err := pool.Begin(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer tx.Rollback(r.Context())

	var uid int64
	var startAt, endAt time.Time
	if err := tx.QueryRow(r.Context(), `SELECT user_id, start_time, end_time FROM hr.hr_overtime_applications WHERE id = $1`, id).Scan(&uid, &startAt, &endAt); err != nil {
		http.NotFound(w, r)
		return
	}
	if !actorMayApprove(r.Context(), pool, actorID, isSuper, uid) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var existing int
	_ = tx.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM hr.hr_approved_overtimes WHERE overtime_application_id=$1) + (SELECT count(*) FROM hr.hr_rejected_overtimes WHERE overtime_application_id=$1)`, id).Scan(&existing)
	if existing > 0 {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Approve overtime",
			Main:  fragments.ConfirmAction("Approve overtime", path(app, "approve_submit", id), "Approve this overtime application?", "Approve", "overtime application is not pending"),
		})
		return
	}
	if _, err := tx.Exec(r.Context(),
		`INSERT INTO hr.hr_approved_overtimes (created_at, user_id, start_time, end_time, approved_by_id, approved_at, overtime_application_id)
		 VALUES (now(), $1, $2, $3, $4, now(), $5)`,
		uid, startAt, endAt, actorID, id); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func rejectForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Reject overtime",
		Modal: true,
		Main:  fragments.ConfirmAction("Reject overtime", path(app, "reject_submit", id), "Reject this overtime application?", "Reject", ""),
	})
}

func rejectSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)

	tx, err := pool.Begin(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer tx.Rollback(r.Context())

	var uid int64
	if err := tx.QueryRow(r.Context(), `SELECT user_id FROM hr.hr_overtime_applications WHERE id = $1`, id).Scan(&uid); err != nil {
		http.NotFound(w, r)
		return
	}
	if !actorMayApprove(r.Context(), pool, actorID, isSuper, uid) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var existing int
	_ = tx.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM hr.hr_approved_overtimes WHERE overtime_application_id=$1) + (SELECT count(*) FROM hr.hr_rejected_overtimes WHERE overtime_application_id=$1)`, id).Scan(&existing)
	if existing > 0 {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Reject overtime",
			Main:  fragments.ConfirmAction("Reject overtime", path(app, "reject_submit", id), "Reject this overtime application?", "Reject", "overtime application is not pending"),
		})
		return
	}
	if _, err := tx.Exec(r.Context(),
		`INSERT INTO hr.hr_rejected_overtimes (created_at, overtime_application_id, rejected_by_id, rejected_at)
		 VALUES (now(), $1, $2, now())`,
		id, actorID); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func revokeApprovalForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Revoke overtime approval",
		Modal: true,
		Main:  fragments.ConfirmAction("Revoke approval", path(app, "revoke_approval_submit", id), "Revoke approval for this overtime application?", "Revoke", ""),
	})
}

func revokeApprovalSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	var uid int64
	if err := pool.QueryRow(r.Context(), `SELECT user_id FROM hr.hr_overtime_applications WHERE id = $1`, id).Scan(&uid); err != nil {
		http.NotFound(w, r)
		return
	}
	if !actorMayApprove(r.Context(), pool, actorID, isSuper, uid) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr.hr_approved_overtimes WHERE overtime_application_id = $1`, id)
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func revokeRejectionForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Revoke overtime rejection",
		Modal: true,
		Main:  fragments.ConfirmAction("Revoke rejection", path(app, "revoke_rejection_submit", id), "Revoke rejection for this overtime application?", "Revoke", ""),
	})
}

func revokeRejectionSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	var uid int64
	if err := pool.QueryRow(r.Context(), `SELECT user_id FROM hr.hr_overtime_applications WHERE id = $1`, id).Scan(&uid); err != nil {
		http.NotFound(w, r)
		return
	}
	if !actorMayApprove(r.Context(), pool, actorID, isSuper, uid) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr.hr_rejected_overtimes WHERE overtime_application_id = $1`, id)
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func parseDateTime(s string, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errors.New("invalid datetime")
}

func overtimeMenu(path string) string {
	path = strings.TrimPrefix(path, httplib.NavPrefix)
	path = strings.TrimPrefix(path, httplib.PartialPrefix)
	if strings.Contains(path, "/approvals") {
		return "overtime_approvals"
	}
	return "overtime"
}

func path(app *core.App, name string, id int64, extra ...string) string {
	args := append([]string{}, extra...)
	if id > 0 {
		args = append([]string{strconv.FormatInt(id, 10)}, args...)
	}
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}
