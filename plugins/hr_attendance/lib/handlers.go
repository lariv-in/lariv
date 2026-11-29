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
	"github.com/lariv-in/lariv/plugins/hr_attendance/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const routeOwner = "hr_attendance"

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
	return webcomponents.Document(app, reg, fragments.Nav(fragments.PageFrom(ctx)))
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

func list(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderListWithPunchError(app, w, r, "")
}

func renderListWithPunchError(app *core.App, w http.ResponseWriter, r *http.Request, punchErr string) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	actor := userID(app, r)

	var hasOpen bool
	if actor > 0 {
		var openCount int
		_ = pool.QueryRow(r.Context(), `SELECT count(*) FROM hr.hr_attendances WHERE user_id = $1 AND ended_at IS NULL`, actor).Scan(&openCount)
		hasOpen = openCount > 0
	}

	sql := `SELECT a.id, a.user_id, COALESCE(u.name, 'User #' || a.user_id::text),
		to_char(a.started_at, 'YYYY-MM-DD HH24:MI'),
		COALESCE(to_char(a.ended_at, 'YYYY-MM-DD HH24:MI'), '')
		FROM hr.hr_attendances a
		LEFT JOIN users.users u ON u.id = a.user_id`
	var args []any
	if q != "" {
		sql += ` WHERE u.name ILIKE $1 OR a.user_id::text = $2`
		args = append(args, "%"+q+"%", q)
	}
	sql += ` ORDER BY a.started_at DESC LIMIT 100`

	rs, err := pool.Query(r.Context(), sql, args...)
	var rows []fragments.AttendanceRow
	if err == nil {
		defer rs.Close()
		for rs.Next() {
			var id, uid int64
			var uname, s, e string
			_ = rs.Scan(&id, &uid, &uname, &s, &e)
			rows = append(rows, fragments.AttendanceRow{
				ID:        id,
				UserID:    strconv.FormatInt(uid, 10),
				UserName:  uname,
				StartedAt: s,
				EndedAt:   e,
				Href:      path(app, "detail", id),
			})
		}
	}

	view := fragments.AttendanceListView{
		Rows:         rows,
		Query:        q,
		Action:       path(app, "list", 0),
		CreateHref:   path(app, "create", 0),
		PunchInHref:  path(app, "punch_in", 0),
		PunchOutHref: path(app, "punch_out", 0),
		HasOpenPunch: hasOpen,
		PunchError:   punchErr,
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Attendance",
		Main:  fragments.AttendanceList(view),
	})
}

func userID(app *core.App, r *http.Request) int64 {
	if get, ok := app.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user"); ok && get != nil {
		id, _, _, _ := get(r.Context())
		return id
	}
	return 0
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

func punchIn(app *core.App, w http.ResponseWriter, r *http.Request) {
	applyPunch(app, w, r, "punch_in")
}

func punchOut(app *core.App, w http.ResponseWriter, r *http.Request) {
	applyPunch(app, w, r, "punch_out")
}

func applyPunch(app *core.App, w http.ResponseWriter, r *http.Request, service string) {
	uid := userID(app, r)
	var loc *hr.LocationPoint
	if err := r.ParseForm(); err == nil {
		latStr := strings.TrimSpace(r.PostForm.Get("latitude"))
		lonStr := strings.TrimSpace(r.PostForm.Get("longitude"))
		if latStr != "" && lonStr != "" {
			if lat, err1 := strconv.ParseFloat(latStr, 64); err1 == nil {
				if lon, err2 := strconv.ParseFloat(lonStr, 64); err2 == nil {
					loc = &hr.LocationPoint{Latitude: lat, Longitude: lon}
				}
			}
		}
	}
	if fn, ok := app.GetItem[hrPunchFunc]("hr", "services", service); ok && fn != nil {
		if _, err := fn(r.Context(), uid, loc); err != nil {
			renderListWithPunchError(app, w, r, err.Error())
			return
		}
	}
	http.Redirect(w, r, path(app, "list", 0), http.StatusSeeOther)
}

// hrPunchFunc mirrors hr.PunchInFunc/hr.PunchOutFunc without importing behavior.
type hrPunchFunc = func(context.Context, int64, *hr.LocationPoint) (hr.Attendance, error)

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New attendance",
		Modal: true,
		Main: fragments.AttendanceForm(fragments.AttendanceFormView{
			Title:  "New attendance",
			Action: path(app, "create_submit", 0),
			Users:  loadUsers(r.Context(), pool),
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
	startedStr := strings.TrimSpace(r.PostForm.Get("started_at"))
	endedStr := strings.TrimSpace(r.PostForm.Get("ended_at"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New attendance",
			Main: fragments.AttendanceForm(fragments.AttendanceFormView{
				Title:     "New attendance",
				Action:    path(app, "create_submit", 0),
				UserID:    uidStr,
				StartedAt: startedStr,
				EndedAt:   endedStr,
				Users:     loadUsers(r.Context(), pool),
				Error:     msg,
			}),
		})
	}

	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		renderErr("user is required")
		return
	}
	startedAt, err := parseDateTime(startedStr)
	if err != nil {
		renderErr("valid started_at is required")
		return
	}
	var endedAt *time.Time
	if endedStr != "" {
		t, err := parseDateTime(endedStr)
		if err != nil {
			renderErr("invalid ended_at")
			return
		}
		if t.Before(startedAt) {
			renderErr("ended_at must not be before started_at")
			return
		}
		endedAt = &t
	}

	var id int64
	err = pool.QueryRow(r.Context(),
		`INSERT INTO hr.hr_attendances (created_at, updated_at, user_id, started_at, ended_at)
		 VALUES (now(), now(), $1, $2, $3) RETURNING id`,
		uid, startedAt, endedAt).Scan(&id)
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
	var uname, s, e string
	err = pool.QueryRow(r.Context(),
		`SELECT a.user_id, COALESCE(u.name, 'User #' || a.user_id::text),
		 to_char(a.started_at, 'YYYY-MM-DD HH24:MI'),
		 COALESCE(to_char(a.ended_at, 'YYYY-MM-DD HH24:MI'), '')
		 FROM hr.hr_attendances a
		 LEFT JOIN users.users u ON u.id = a.user_id
		 WHERE a.id = $1`, id).Scan(&uid, &uname, &s, &e)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Attendance #" + strconv.FormatInt(id, 10),
		Main: fragments.AttendanceDetail(fragments.AttendanceDetailView{
			Title:      "Attendance #" + strconv.FormatInt(id, 10),
			UserName:   uname,
			StartedAt:  s,
			EndedAt:    e,
			EditHref:   path(app, "edit", id),
			DeleteHref: path(app, "delete", id),
		}),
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
	var s, e string
	err = pool.QueryRow(r.Context(),
		`SELECT user_id, to_char(started_at, 'YYYY-MM-DD"T"HH24:MI'), COALESCE(to_char(ended_at, 'YYYY-MM-DD"T"HH24:MI'), '')
		 FROM hr.hr_attendances WHERE id = $1`, id).Scan(&uid, &s, &e)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit attendance",
		Modal: true,
		Main: fragments.AttendanceForm(fragments.AttendanceFormView{
			Title:     "Edit attendance",
			Action:    path(app, "edit_submit", id),
			UserID:    strconv.FormatInt(uid, 10),
			StartedAt: s,
			EndedAt:   e,
			Users:     loadUsers(r.Context(), pool),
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
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uidStr := strings.TrimSpace(r.PostForm.Get("user_id"))
	startedStr := strings.TrimSpace(r.PostForm.Get("started_at"))
	endedStr := strings.TrimSpace(r.PostForm.Get("ended_at"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit attendance",
			Main: fragments.AttendanceForm(fragments.AttendanceFormView{
				Title:     "Edit attendance",
				Action:    path(app, "edit_submit", id),
				UserID:    uidStr,
				StartedAt: startedStr,
				EndedAt:   endedStr,
				Users:     loadUsers(r.Context(), pool),
				Error:     msg,
			}),
		})
	}

	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		renderErr("user is required")
		return
	}
	startedAt, err := parseDateTime(startedStr)
	if err != nil {
		renderErr("valid started_at is required")
		return
	}
	var endedAt *time.Time
	if endedStr != "" {
		t, err := parseDateTime(endedStr)
		if err != nil {
			renderErr("invalid ended_at")
			return
		}
		if t.Before(startedAt) {
			renderErr("ended_at must not be before started_at")
			return
		}
		endedAt = &t
	}

	_, err = pool.Exec(r.Context(),
		`UPDATE hr.hr_attendances SET user_id=$2, started_at=$3, ended_at=$4, updated_at=now() WHERE id=$1`,
		id, uid, startedAt, endedAt)
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Delete attendance",
		Modal: true,
		Main:  fragments.DeleteConfirm(path(app, "delete_submit", id), "this attendance record"),
	})
}

func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr.hr_attendances WHERE id = $1`, id)
	http.Redirect(w, r, path(app, "list", 0), http.StatusSeeOther)
}

func parseDateTime(s string) (time.Time, error) {
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("invalid datetime")
}

func path(app *core.App, name string, id int64, extra ...string) string {
	args := append([]string{}, extra...)
	if id > 0 {
		args = append([]string{strconv.FormatInt(id, 10)}, args...)
	}
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}
