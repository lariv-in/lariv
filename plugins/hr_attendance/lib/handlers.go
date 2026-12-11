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
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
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
		page.Menu = "attendance"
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

func list(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderListWithPunchError(app, w, r, "")
}

func renderListWithPunchError(app *core.App, w http.ResponseWriter, r *http.Request, punchErr string) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	vals := requestValues(r)
	q := trimQ(vals)
	action := path(app, "list", 0)
	actor, _ := hr.CurrentActor(app, r.Context())

	var hasOpen bool
	var openStartedAt time.Time
	if actor.UserID > 0 {
		if err := pool.QueryRow(r.Context(), `SELECT started_at FROM hr.hr_attendances WHERE user_id = $1 AND ended_at IS NULL ORDER BY started_at DESC LIMIT 1`, actor.UserID).Scan(&openStartedAt); err == nil {
			hasOpen = true
		}
	}

	from := `
		FROM hr.hr_attendances a
		LEFT JOIN users.users u ON u.id = a.user_id
		WHERE 1=1`
	var args []any
	if !actor.Superuser {
		from += ` AND a.user_id = $1`
		args = append(args, actor.UserID)
	}
	search, err := hr.NewListSearch(r.Context(), pool, hr.AttendanceSearchModel(), q)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cond, args := search.Condition("a", args, func(n int) string {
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
	sql := `SELECT a.id, a.user_id, COALESCE(u.name, 'User #' || a.user_id::text),
		a.started_at,
		a.ended_at,
		public.ST_Y(a.started_position::public.geometry), public.ST_X(a.started_position::public.geometry),
		public.ST_Y(a.ended_position::public.geometry), public.ST_X(a.ended_position::public.geometry)` + from +
		fmt.Sprintf(` ORDER BY a.started_at DESC, a.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rs.Close()
	loc := usersLib.Location(app, r.Context())
	canMutate := actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role)
	var rows []fragments.AttendanceRow
	for rs.Next() {
		var id, uid int64
		var uname string
		var startedAt time.Time
		var endedAt *time.Time
		var entryLat, entryLon, exitLat, exitLon *float64
		if err := rs.Scan(&id, &uid, &uname, &startedAt, &endedAt, &entryLat, &entryLon, &exitLat, &exitLon); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		var e string
		if endedAt != nil {
			e = endedAt.In(loc).Format("2006-01-02 15:04")
		}
		row := fragments.AttendanceRow{
			ID:            id,
			UserID:        strconv.FormatInt(uid, 10),
			UserName:      uname,
			StartedAt:     startedAt.In(loc).Format("2006-01-02 15:04"),
			EndedAt:       e,
			EntryLocation: formatLocation(entryLat, entryLon),
			ExitLocation:  formatLocation(exitLat, exitLon),
			Href:          path(app, "detail", id),
		}
		if canMutate {
			row.EditHref = path(app, "edit", id)
			row.DeleteHref = path(app, "delete", id)
		}
		rows = append(rows, row)
	}
	if err := rs.Err(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	var openPunchStartedAt, autoTimeoutAt, autoTimeoutISO string
	if hasOpen {
		openPunchStartedAt = openStartedAt.In(loc).Format("2006-01-02 15:04")
		if shiftDuration := loadShiftDuration(r.Context(), app, pool); shiftDuration > 0 {
			timeoutAt := openStartedAt.Add(shiftDuration)
			autoTimeoutAt = timeoutAt.In(loc).Format("2006-01-02 15:04")
			autoTimeoutISO = timeoutAt.UTC().Format(time.RFC3339)
		}
	}

	enabled := map[string]bool{
		"id":         true,
		"user":       true,
		"started_at": true,
		"ended_at":   true,
	}
	if raw := strings.TrimSpace(vals.Get("columns")); raw != "" {
		parsed := map[string]bool{}
		for c := range strings.SplitSeq(raw, ",") {
			if col := strings.TrimSpace(c); col != "" {
				parsed[col] = true
			}
		}
		if len(parsed) > 0 {
			enabled = parsed
		}
	}

	view := fragments.AttendanceListView{
		Rows:               rows,
		Enabled:            enabled,
		Query:              q,
		Schema:             search.Schema,
		Error:              search.Error,
		Action:             action,
		Page:               pg.Page,
		Pages:              pg.Pages,
		PageSize:           pg.PageSize,
		PrevHref:           pg.PrevHref,
		NextHref:           pg.NextHref,
		CreateHref:         path(app, "create", 0),
		PunchInHref:        path(app, "punch_in", 0),
		PunchOutHref:       path(app, "punch_out", 0),
		HasOpenPunch:       hasOpen,
		OpenPunchStartedAt: openPunchStartedAt,
		AutoTimeoutAt:      autoTimeoutAt,
		AutoTimeoutISO:     autoTimeoutISO,
		PunchError:         punchErr,
	}
	main := fragments.AttendanceList(view)
	if r.Method == httplib.MethodQuery {
		main = fragments.AttendanceTableForm(view)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Attendance",
		Main:  main,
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
	if err := parsePostForm(r); err == nil {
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
			label := "Punch In"
			if service == "punch_out" {
				label = "Punch Out"
			}
			renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
				Title: "Attendance",
				Main:  fragments.PunchForm(path(app, service, 0), label, err.Error(), true),
			})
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
	if err := parsePostForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	form := attendanceFormFromRequest(r)
	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New attendance",
			Main:  fragments.AttendanceForm(form.view("New attendance", path(app, "create_submit", 0), loadUsers(r.Context(), pool), msg)),
		})
	}
	uid, startedAt, endedAt, entry, exit, err := form.parsed(usersLib.Location(app, r.Context()))
	if err != nil {
		renderErr(err.Error())
		return
	}

	var id int64
	err = pool.QueryRow(r.Context(),
		`INSERT INTO hr.hr_attendances (created_at, updated_at, user_id, started_at, ended_at, started_position, ended_position)
		 VALUES (now(), now(), $1, $2, $3, `+pointSQL("$4", "$5")+`, `+pointSQL("$6", "$7")+`) RETURNING id`,
		uid, startedAt, endedAt, coordArg(entry, true), coordArg(entry, false), coordArg(exit, true), coordArg(exit, false)).Scan(&id)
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
	var uname string
	var startedAt time.Time
	var endedAt *time.Time
	var entryLat, entryLon, exitLat, exitLon *float64
	err = pool.QueryRow(r.Context(),
		`SELECT a.user_id, COALESCE(u.name, 'User #' || a.user_id::text),
		 a.started_at,
		 a.ended_at,
		 public.ST_Y(a.started_position::public.geometry), public.ST_X(a.started_position::public.geometry),
		 public.ST_Y(a.ended_position::public.geometry), public.ST_X(a.ended_position::public.geometry)
		 FROM hr.hr_attendances a
		 LEFT JOIN users.users u ON u.id = a.user_id
		 WHERE a.id = $1`, id).Scan(&uid, &uname, &startedAt, &endedAt, &entryLat, &entryLon, &exitLat, &exitLon)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	actor, _ := hr.CurrentActor(app, r.Context())
	if !actor.Superuser && uid != actor.UserID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	loc := usersLib.Location(app, r.Context())
	var e string
	if endedAt != nil {
		e = endedAt.In(loc).Format("2006-01-02 15:04")
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Attendance #" + strconv.FormatInt(id, 10),
		Main: fragments.AttendanceDetail(fragments.AttendanceDetailView{
			Title:         "Attendance #" + strconv.FormatInt(id, 10),
			UserName:      uname,
			StartedAt:     startedAt.In(loc).Format("2006-01-02 15:04"),
			EndedAt:       e,
			EntryLocation: formatLocation(entryLat, entryLon),
			ExitLocation:  formatLocation(exitLat, exitLon),
			EditHref:      path(app, "edit", id),
			DeleteHref:    path(app, "delete", id),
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
	var startedAt time.Time
	var endedAt *time.Time
	var entryLat, entryLon, exitLat, exitLon *float64
	err = pool.QueryRow(r.Context(),
		`SELECT user_id, started_at, ended_at,
		 public.ST_Y(started_position::public.geometry), public.ST_X(started_position::public.geometry),
		 public.ST_Y(ended_position::public.geometry), public.ST_X(ended_position::public.geometry)
		 FROM hr.hr_attendances WHERE id = $1`, id).Scan(&uid, &startedAt, &endedAt, &entryLat, &entryLon, &exitLat, &exitLon)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	actor, _ := hr.CurrentActor(app, r.Context())
	if !actor.Superuser && uid != actor.UserID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	loc := usersLib.Location(app, r.Context())
	var e string
	if endedAt != nil {
		e = endedAt.In(loc).Format("2006-01-02T15:04")
	}
	entryLatText, entryLonText := coordFields(entryLat, entryLon)
	exitLatText, exitLonText := coordFields(exitLat, exitLon)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit attendance",
		Modal: true,
		Main: fragments.AttendanceForm(fragments.AttendanceFormView{
			Title:      "Edit attendance",
			Action:     path(app, "edit_submit", id),
			DeleteHref: path(app, "delete", id),
			UserID:    strconv.FormatInt(uid, 10),
			StartedAt: startedAt.In(loc).Format("2006-01-02T15:04"),
			EndedAt:   e,
			EntryLat:  entryLatText,
			EntryLon:  entryLonText,
			ExitLat:   exitLatText,
			ExitLon:   exitLonText,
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
	if err := parsePostForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	form := attendanceFormFromRequest(r)
	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit attendance",
			Main:  fragments.AttendanceForm(form.view("Edit attendance", path(app, "edit_submit", id), loadUsers(r.Context(), pool), msg)),
		})
	}
	uid, startedAt, endedAt, entry, exit, err := form.parsed(usersLib.Location(app, r.Context()))
	if err != nil {
		renderErr(err.Error())
		return
	}

	_, err = pool.Exec(r.Context(),
		`UPDATE hr.hr_attendances SET user_id=$2, started_at=$3, ended_at=$4,
		 started_position = `+pointSQL("$5", "$6")+`,
		 ended_position = `+pointSQL("$7", "$8")+`,
		 updated_at=now() WHERE id=$1`,
		id, uid, startedAt, endedAt, coordArg(entry, true), coordArg(entry, false), coordArg(exit, true), coordArg(exit, false))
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

type attendanceForm struct {
	UserID    string
	StartedAt string
	EndedAt   string
	EntryLat  string
	EntryLon  string
	ExitLat   string
	ExitLon   string
}

func attendanceFormFromRequest(r *http.Request) attendanceForm {
	return attendanceForm{
		UserID:    strings.TrimSpace(r.PostForm.Get("user_id")),
		StartedAt: strings.TrimSpace(r.PostForm.Get("started_at")),
		EndedAt:   strings.TrimSpace(r.PostForm.Get("ended_at")),
		EntryLat:  strings.TrimSpace(r.PostForm.Get("entry_latitude")),
		EntryLon:  strings.TrimSpace(r.PostForm.Get("entry_longitude")),
		ExitLat:   strings.TrimSpace(r.PostForm.Get("exit_latitude")),
		ExitLon:   strings.TrimSpace(r.PostForm.Get("exit_longitude")),
	}
}

func (f attendanceForm) view(title, action string, users []fragments.UserOption, msg string) fragments.AttendanceFormView {
	return fragments.AttendanceFormView{
		Title:     title,
		Action:    action,
		UserID:    f.UserID,
		StartedAt: f.StartedAt,
		EndedAt:   f.EndedAt,
		EntryLat:  f.EntryLat,
		EntryLon:  f.EntryLon,
		ExitLat:   f.ExitLat,
		ExitLon:   f.ExitLon,
		Users:     users,
		Error:     msg,
	}
}

func (f attendanceForm) parsed(loc *time.Location) (int64, time.Time, *time.Time, *hr.LocationPoint, *hr.LocationPoint, error) {
	uid, err := strconv.ParseInt(f.UserID, 10, 64)
	if err != nil || uid <= 0 {
		return 0, time.Time{}, nil, nil, nil, errors.New("user is required")
	}
	startedAt, err := parseDateTime(f.StartedAt, loc)
	if err != nil {
		return 0, time.Time{}, nil, nil, nil, errors.New("valid started_at is required")
	}
	var endedAt *time.Time
	if f.EndedAt != "" {
		t, err := parseDateTime(f.EndedAt, loc)
		if err != nil {
			return 0, time.Time{}, nil, nil, nil, errors.New("invalid ended_at")
		}
		if t.Before(startedAt) {
			return 0, time.Time{}, nil, nil, nil, errors.New("ended_at must not be before started_at")
		}
		endedAt = &t
	}
	entry, err := parsePoint(f.EntryLat, f.EntryLon, "entry location")
	if err != nil {
		return 0, time.Time{}, nil, nil, nil, err
	}
	exit, err := parsePoint(f.ExitLat, f.ExitLon, "exit location")
	if err != nil {
		return 0, time.Time{}, nil, nil, nil, err
	}
	return uid, startedAt, endedAt, entry, exit, nil
}

func parsePoint(latS, lonS, label string) (*hr.LocationPoint, error) {
	if latS == "" && lonS == "" {
		return nil, nil
	}
	if latS == "" || lonS == "" {
		return nil, fmt.Errorf("%s needs both latitude and longitude", label)
	}
	lat, err1 := strconv.ParseFloat(latS, 64)
	lon, err2 := strconv.ParseFloat(lonS, 64)
	if err1 != nil || err2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return nil, fmt.Errorf("invalid %s", label)
	}
	return &hr.LocationPoint{Latitude: lat, Longitude: lon}, nil
}

func pointSQL(latPlaceholder, lonPlaceholder string) string {
	return fmt.Sprintf(`CASE WHEN %s::double precision IS NULL OR %s::double precision IS NULL THEN NULL ELSE public.ST_SetSRID(public.ST_MakePoint(%s, %s), 4326)::public.geography END`, latPlaceholder, lonPlaceholder, lonPlaceholder, latPlaceholder)
}

func coordArg(p *hr.LocationPoint, latitude bool) any {
	if p == nil {
		return nil
	}
	if latitude {
		return p.Latitude
	}
	return p.Longitude
}

func formatLocation(lat, lon *float64) string {
	if lat == nil || lon == nil {
		return ""
	}
	return strconv.FormatFloat(*lat, 'f', 6, 64) + ", " + strconv.FormatFloat(*lon, 'f', 6, 64)
}

func coordFields(lat, lon *float64) (string, string) {
	if lat == nil || lon == nil {
		return "", ""
	}
	return strconv.FormatFloat(*lat, 'f', -1, 64), strconv.FormatFloat(*lon, 'f', -1, 64)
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

func path(app *core.App, name string, id int64, extra ...string) string {
	args := append([]string{}, extra...)
	if id > 0 {
		args = append([]string{strconv.FormatInt(id, 10)}, args...)
	}
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}

// parsePostForm reads urlencoded and multipart bodies into r.PostForm.
// lariv-form submits FormData, which arrives as multipart.
func parsePostForm(r *http.Request) error {
	const maxMemory = 1 << 20
	err := r.ParseMultipartForm(maxMemory)
	if errors.Is(err, http.ErrNotMultipart) {
		return nil
	}
	return err
}
