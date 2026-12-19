package lib

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_holidays/lib/fragments"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func loadUsers(ctx context.Context, pool *pgxpool.Pool) []fragments.UserOption {
	rs, err := pool.Query(ctx, `SELECT id, COALESCE(NULLIF(name,''), email) FROM users.users ORDER BY id`)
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

func parseDateTimeLocal(s string, loc *time.Location) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("required")
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid datetime %q", s)
}

func offBlockKindLabel(k string) string {
	if k == OffBlockPaidOff {
		return "Paid Off (Excused)"
	}
	return "Day Off (OT Eligible)"
}

func offBlockSearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr_holidays", Table: "hr_off_blocks", DefaultSearchField: "title", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*int64]{Column: "user_id"},
		&pgdb.Field[string]{Column: "title", Required: true},
		&pgdb.Field[string]{Column: "kind", Required: true},
		&pgdb.Field[time.Time]{Column: "start_time", Required: true},
		&pgdb.Field[time.Time]{Column: "end_time", Required: true},
	}}
}

func workScheduleSearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr_holidays", Table: "hr_work_schedules", DefaultSearchField: "name", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[string]{Column: "name", Required: true},
		&pgdb.Field[bool]{Column: "is_default", Required: true},
		&pgdb.Field[string]{Column: "timezone", Required: true},
	}}
}

func offList(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	vals := requestValues(r)
	q := trimQ(vals)
	action := path(app, "off_list", 0)

	from := ` FROM hr_holidays.hr_off_blocks b LEFT JOIN users.users u ON u.id = b.user_id`
	search, err := hr.NewListSearch(r.Context(), pool, offBlockSearchModel(), q)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cond, args := search.Condition("b", nil, func(n int) string {
		return fmt.Sprintf("LOWER(COALESCE(u.name, u.email, '')) LIKE $%d", n)
	})
	if cond != "" {
		from += " WHERE " + cond
	}

	var total int64
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	pg := newPaging(action, vals, total)
	sql := `SELECT b.id, COALESCE(NULLIF(u.name,''), u.email, 'All Users (Global)'), b.title, b.kind, b.start_time, b.end_time` +
		from + fmt.Sprintf(` ORDER BY b.start_time DESC, b.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rs.Close()

	loc := usersLib.Location(app, r.Context())
	actor, ok := hr.CurrentActor(app, r.Context())
	canMutate := ok && (actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role))
	var rows []fragments.OffBlockRow
	for rs.Next() {
		var id int64
		var userLabel, title, kind string
		var startAt, endAt time.Time
		if err := rs.Scan(&id, &userLabel, &title, &kind, &startAt, &endAt); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		row := fragments.OffBlockRow{
			ID:    strconv.FormatInt(id, 10),
			User:  userLabel,
			Title: title,
			Kind:  offBlockKindLabel(kind),
			Start: startAt.In(loc).Format("2006-01-02 15:04"),
			End:   endAt.In(loc).Format("2006-01-02 15:04"),
			Href:  path(app, "off_detail", id),
		}
		if canMutate {
			row.EditHref = path(app, "off_edit", id)
			row.DeleteHref = path(app, "off_delete", id)
		}
		rows = append(rows, row)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Off Days & Hours",
		Menu:  "off_blocks",
		Main: fragments.OffBlockList(fragments.OffBlockListView{
			Action: action, Query: q, Schema: search.Schema, Error: search.Error,
			CreateHref: path(app, "off_create", 0),
			Rows:       rows, Page: pg.Page, Pages: pg.Pages, PageSize: pg.PageSize, PrevHref: pg.PrevHref, NextHref: pg.NextHref,
		}),
	})
}

func offCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New off block",
		Modal: true,
		Main: fragments.OffBlockForm(fragments.OffBlockFormView{
			Title: "New off day / hours", Action: path(app, "off_create_submit", 0),
			Kind: OffBlockUnscheduled, Users: loadUsers(r.Context(), pool),
		}),
	})
}

// parseMultipartOrForm handles both multipart FormData submissions from lariv-form
// and standard urlencoded POST bodies.
func parseMultipartOrForm(r *http.Request) error {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return r.ParseMultipartForm(32 << 20)
	}
	return r.ParseForm()
}

func offCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uidStr := strings.TrimSpace(r.PostForm.Get("user_id"))
	title := strings.TrimSpace(r.PostForm.Get("title"))
	kind := strings.TrimSpace(r.PostForm.Get("kind"))
	if kind != OffBlockPaidOff && kind != OffBlockUnscheduled {
		kind = OffBlockUnscheduled
	}
	startStr := strings.TrimSpace(r.PostForm.Get("start_time"))
	endStr := strings.TrimSpace(r.PostForm.Get("end_time"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New off block",
			Main: fragments.OffBlockForm(fragments.OffBlockFormView{
				Title: "New off day / hours", Action: path(app, "off_create_submit", 0),
				UserID: uidStr, Name: title, Kind: kind, Start: startStr, End: endStr,
				Users: loadUsers(r.Context(), pool), Error: msg,
			}),
		})
	}
	if title == "" {
		renderErr("title is required")
		return
	}
	var uid *int64
	if uidStr != "" {
		v, err := strconv.ParseInt(uidStr, 10, 64)
		if err != nil || v <= 0 {
			renderErr("invalid user")
			return
		}
		uid = &v
	}
	loc := usersLib.Location(app, r.Context())
	startAt, err := parseDateTimeLocal(startStr, loc)
	if err != nil {
		renderErr("invalid start time")
		return
	}
	endAt, err := parseDateTimeLocal(endStr, loc)
	if err != nil {
		renderErr("invalid end time")
		return
	}
	if !endAt.After(startAt) {
		renderErr("end time must be after start time")
		return
	}
	var id int64
	if err := pool.QueryRow(r.Context(),
		`INSERT INTO hr_holidays.hr_off_blocks (created_at, updated_at, user_id, title, kind, start_time, end_time) VALUES (now(), now(), $1, $2, $3, $4, $5) RETURNING id`,
		uid, title, kind, startAt, endAt).Scan(&id); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, path(app, "off_detail", id), http.StatusSeeOther)
}

func offDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var scope, title, kind string
	var startAt, endAt time.Time
	err = pool.QueryRow(r.Context(),
		`SELECT COALESCE(NULLIF(u.name,''), u.email, 'All Users (Global)'), b.title, b.kind, b.start_time, b.end_time
		 FROM hr_holidays.hr_off_blocks b
		 LEFT JOIN users.users u ON u.id = b.user_id
		 WHERE b.id = $1`, id).
		Scan(&scope, &title, &kind, &startAt, &endAt)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	loc := usersLib.Location(app, r.Context())
	actor, ok := hr.CurrentActor(app, r.Context())
	canMutate := ok && (actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role))
	v := fragments.OffBlockDetailView{
		Title: title,
		Scope: scope,
		Kind:  offBlockKindLabel(kind),
		Start: startAt.In(loc).Format("2006-01-02 15:04"),
		End:   endAt.In(loc).Format("2006-01-02 15:04"),
	}
	if canMutate {
		v.EditHref = path(app, "off_edit", id)
		v.DeleteHref = path(app, "off_delete", id)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: title,
		Menu:  "off_blocks",
		Sidebar: hr.RecordMenu(app, "off_blocks", "Off Block: "+title, []hr.RecordLink{
			{Title: "Detail", Href: path(app, "off_detail", id), Active: true},
			{Title: "All Off Days", Href: path(app, "off_list", 0)},
		}),
		Main: fragments.OffBlockDetail(v),
	})
}

func offEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var uid *int64
	var title, kind string
	var startAt, endAt time.Time
	err = pool.QueryRow(r.Context(), `SELECT user_id, title, kind, start_time, end_time FROM hr_holidays.hr_off_blocks WHERE id=$1`, id).
		Scan(&uid, &title, &kind, &startAt, &endAt)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	loc := usersLib.Location(app, r.Context())
	uidStr := ""
	if uid != nil {
		uidStr = strconv.FormatInt(*uid, 10)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit off block",
		Modal: true,
		Main: fragments.OffBlockForm(fragments.OffBlockFormView{
			Title: "Edit off day / hours", Action: path(app, "off_edit_submit", id), DeleteHref: path(app, "off_delete", id),
			UserID: uidStr, Name: title, Kind: kind,
			Start: startAt.In(loc).Format("2006-01-02T15:04"),
			End:   endAt.In(loc).Format("2006-01-02T15:04"),
			Users: loadUsers(r.Context(), pool),
		}),
	})
}

func offEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uidStr := strings.TrimSpace(r.PostForm.Get("user_id"))
	title := strings.TrimSpace(r.PostForm.Get("title"))
	kind := strings.TrimSpace(r.PostForm.Get("kind"))
	if kind != OffBlockPaidOff && kind != OffBlockUnscheduled {
		kind = OffBlockUnscheduled
	}
	startStr := strings.TrimSpace(r.PostForm.Get("start_time"))
	endStr := strings.TrimSpace(r.PostForm.Get("end_time"))

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit off block",
			Main: fragments.OffBlockForm(fragments.OffBlockFormView{
				Title: "Edit off day / hours", Action: path(app, "off_edit_submit", id), DeleteHref: path(app, "off_delete", id),
				UserID: uidStr, Name: title, Kind: kind, Start: startStr, End: endStr,
				Users: loadUsers(r.Context(), pool), Error: msg,
			}),
		})
	}
	if title == "" {
		renderErr("title is required")
		return
	}
	var uid *int64
	if uidStr != "" {
		v, err := strconv.ParseInt(uidStr, 10, 64)
		if err != nil || v <= 0 {
			renderErr("invalid user")
			return
		}
		uid = &v
	}
	loc := usersLib.Location(app, r.Context())
	startAt, err := parseDateTimeLocal(startStr, loc)
	if err != nil {
		renderErr("invalid start time")
		return
	}
	endAt, err := parseDateTimeLocal(endStr, loc)
	if err != nil {
		renderErr("invalid end time")
		return
	}
	if !endAt.After(startAt) {
		renderErr("end time must be after start time")
		return
	}
	if _, err := pool.Exec(r.Context(),
		`UPDATE hr_holidays.hr_off_blocks SET user_id=$2, title=$3, kind=$4, start_time=$5, end_time=$6, updated_at=now() WHERE id=$1`,
		id, uid, title, kind, startAt, endAt); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, path(app, "off_detail", id), http.StatusSeeOther)
}

func offDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Delete off block", Modal: true,
		Main: fragments.DeleteConfirm(path(app, "off_delete_submit", id), "this off block"),
	})
}

func offDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr_holidays.hr_off_blocks WHERE id=$1`, id)
	http.Redirect(w, r, path(app, "off_list", 0), http.StatusSeeOther)
}

func schedList(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	vals := requestValues(r)
	q := trimQ(vals)
	action := path(app, "sched_list", 0)

	from := ` FROM hr_holidays.hr_work_schedules`
	search, err := hr.NewListSearch(r.Context(), pool, workScheduleSearchModel(), q)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cond, args := search.Condition("", nil, nil)
	if cond != "" {
		from += " WHERE " + cond
	}

	var total int64
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	pg := newPaging(action, vals, total)
	sql := `SELECT ` + workScheduleCols + from + fmt.Sprintf(` ORDER BY is_default DESC, id ASC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rs.Close()

	actor, ok := hr.CurrentActor(app, r.Context())
	canMutate := ok && (actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role))
	var rows []fragments.WorkScheduleRow
	for rs.Next() {
		s, err := scanWorkSchedule(rs)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		shift := "-"
		if s.WorkStart != nil && s.WorkEnd != nil {
			shift = formatClockPtr(s.WorkStart) + " – " + formatClockPtr(s.WorkEnd)
		}
		defStr := "No"
		if s.IsDefault {
			defStr = "Yes"
		}
		row := fragments.WorkScheduleRow{
			ID:            strconv.FormatInt(s.ID, 10),
			Name:          s.Name,
			IsDefault:     defStr,
			Timezone:      s.Timezone,
			WeeklyOffDays: formatWeekdays(s.WeeklyOffDays),
			Shift:         shift,
			Href:          path(app, "sched_detail", s.ID),
		}
		if canMutate {
			row.EditHref = path(app, "sched_edit", s.ID)
			row.DeleteHref = path(app, "sched_delete", s.ID)
		}
		rows = append(rows, row)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Work Schedules",
		Menu:  "work_schedules",
		Main: fragments.WorkScheduleList(fragments.WorkScheduleListView{
			Action: action, Query: q, Schema: search.Schema, Error: search.Error,
			CreateHref: path(app, "sched_create", 0),
			Rows:       rows, Page: pg.Page, Pages: pg.Pages, PageSize: pg.PageSize, PrevHref: pg.PrevHref, NextHref: pg.NextHref,
		}),
	})
}

func schedCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New work schedule", Modal: true,
		Main: fragments.WorkScheduleForm(fragments.WorkScheduleFormView{
			Title: "New work schedule", Action: path(app, "sched_create_submit", 0),
			Timezone: "Asia/Kolkata", WeeklyOff: map[int16]bool{0: true},
			WeekendOTMultiplier: "1.0", HolidayOTMultiplier: "1.0",
		}),
	})
}

func parseScheduleForm(r *http.Request) (WorkSchedule, fragments.WorkScheduleFormView, error) {
	if err := parseMultipartOrForm(r); err != nil {
		return WorkSchedule{}, fragments.WorkScheduleFormView{}, err
	}
	name := strings.TrimSpace(r.PostForm.Get("name"))
	isDefault := r.PostForm.Get("is_default") == "true"
	tz := strings.TrimSpace(r.PostForm.Get("timezone"))
	if tz == "" {
		tz = "Asia/Kolkata"
	}
	weeklySet := map[int16]bool{}
	weeklyOff := []int16{}
	dayFields := []struct {
		key string
		day int16
	}{
		{"off_sun", 0}, {"off_mon", 1}, {"off_tue", 2}, {"off_wed", 3},
		{"off_thu", 4}, {"off_fri", 5}, {"off_sat", 6},
	}
	for _, df := range dayFields {
		if r.PostForm.Get(df.key) == "true" {
			weeklySet[df.day] = true
			weeklyOff = append(weeklyOff, df.day)
		}
	}
	wsStr := strings.TrimSpace(r.PostForm.Get("work_start"))
	weStr := strings.TrimSpace(r.PostForm.Get("work_end"))
	expStr := strings.TrimSpace(r.PostForm.Get("expected_hours"))
	autoStr := strings.TrimSpace(r.PostForm.Get("auto_timeout"))
	wMultStr := strings.TrimSpace(r.PostForm.Get("weekend_ot_multiplier"))
	hMultStr := strings.TrimSpace(r.PostForm.Get("holiday_ot_multiplier"))
	if wMultStr == "" {
		wMultStr = "1.0"
	}
	if hMultStr == "" {
		hMultStr = "1.0"
	}

	view := fragments.WorkScheduleFormView{
		Name: name, IsDefault: isDefault, Timezone: tz, WeeklyOff: weeklySet,
		WorkStart: wsStr, WorkEnd: weStr, ExpectedHours: expStr, AutoTimeout: autoStr,
		WeekendOTMultiplier: wMultStr, HolidayOTMultiplier: hMultStr,
	}
	if name == "" {
		return WorkSchedule{}, view, fmt.Errorf("name is required")
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return WorkSchedule{}, view, fmt.Errorf("invalid timezone %q", tz)
	}
	var expDur, autoDur *time.Duration
	if expStr != "" {
		d, err := time.ParseDuration(expStr)
		if err != nil || d <= 0 {
			return WorkSchedule{}, view, fmt.Errorf("expected hours must be a positive duration (e.g. 8h)")
		}
		expDur = &d
	}
	if autoStr != "" {
		d, err := time.ParseDuration(autoStr)
		if err != nil || d <= 0 {
			return WorkSchedule{}, view, fmt.Errorf("auto-timeout must be a positive duration (e.g. 10h)")
		}
		autoDur = &d
	}
	wMult, err := strconv.ParseFloat(wMultStr, 64)
	if err != nil || wMult < 0 {
		return WorkSchedule{}, view, fmt.Errorf("invalid weekend OT multiplier")
	}
	hMult, err := strconv.ParseFloat(hMultStr, 64)
	if err != nil || hMult < 0 {
		return WorkSchedule{}, view, fmt.Errorf("invalid holiday OT multiplier")
	}

	return WorkSchedule{
		Name: name, IsDefault: isDefault, Timezone: tz, WeeklyOffDays: weeklyOff,
		WorkStart: parseClockStr(&wsStr), WorkEnd: parseClockStr(&weStr),
		ExpectedHours: expDur, AutoTimeout: autoDur,
		WeekendOTMultiplier: wMult, HolidayOTMultiplier: hMult,
	}, view, nil
}

func schedCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s, view, err := parseScheduleForm(r)
	if err != nil {
		view.Title = "New work schedule"
		view.Action = path(app, "sched_create_submit", 0)
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "New work schedule", Main: fragments.WorkScheduleForm(view)})
		return
	}
	tx, err := pool.Begin(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer tx.Rollback(r.Context())
	if s.IsDefault {
		_, _ = tx.Exec(r.Context(), `UPDATE hr_holidays.hr_work_schedules SET is_default = false`)
	}
	var expNanos, autoNanos *int64
	if s.ExpectedHours != nil {
		v := int64(*s.ExpectedHours)
		expNanos = &v
	}
	if s.AutoTimeout != nil {
		v := int64(*s.AutoTimeout)
		autoNanos = &v
	}
	var wsVal, weVal *string
	if s.WorkStart != nil {
		v := s.WorkStart.Format("15:04:05")
		wsVal = &v
	}
	if s.WorkEnd != nil {
		v := s.WorkEnd.Format("15:04:05")
		weVal = &v
	}
	var schedID int64
	if err := tx.QueryRow(r.Context(),
		`INSERT INTO hr_holidays.hr_work_schedules
		 (created_at, updated_at, name, is_default, timezone, weekly_off_days, work_start, work_end, expected_hours, auto_timeout, weekend_ot_multiplier, holiday_ot_multiplier)
		 VALUES (now(), now(), $1, $2, $3, $4, $5::time, $6::time, $7, $8, $9, $10) RETURNING id`,
		s.Name, s.IsDefault, s.Timezone, s.WeeklyOffDays, wsVal, weVal, expNanos, autoNanos, s.WeekendOTMultiplier, s.HolidayOTMultiplier).Scan(&schedID); err != nil {
		view.Title = "New work schedule"
		view.Action = path(app, "sched_create_submit", 0)
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "New work schedule", Main: fragments.WorkScheduleForm(view)})
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, path(app, "sched_detail", schedID), http.StatusSeeOther)
}

func schedDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s, ok, err := getWorkSchedule(r.Context(), pool, id)
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}
	defStr := "No"
	if s.IsDefault {
		defStr = "Yes"
	}
	actor, hasActor := hr.CurrentActor(app, r.Context())
	canMutate := hasActor && (actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role))
	v := fragments.WorkScheduleDetailView{
		Name:                s.Name,
		IsDefault:           defStr,
		Timezone:            s.Timezone,
		WeeklyOffDays:       formatWeekdays(s.WeeklyOffDays),
		WorkStart:           formatClockPtr(s.WorkStart),
		WorkEnd:             formatClockPtr(s.WorkEnd),
		ExpectedHours:       formatDurationPtr(s.ExpectedHours),
		AutoTimeout:         formatDurationPtr(s.AutoTimeout),
		WeekendOTMultiplier: strconv.FormatFloat(s.WeekendOTMultiplier, 'f', -1, 64) + "x",
		HolidayOTMultiplier: strconv.FormatFloat(s.HolidayOTMultiplier, 'f', -1, 64) + "x",
	}
	if canMutate {
		v.EditHref = path(app, "sched_edit", id)
		v.DeleteHref = path(app, "sched_delete", id)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: s.Name,
		Menu:  "work_schedules",
		Sidebar: hr.RecordMenu(app, "work_schedules", "Schedule: "+s.Name, []hr.RecordLink{
			{Title: "Detail", Href: path(app, "sched_detail", id), Active: true},
		}),
		Main: fragments.WorkScheduleDetail(v),
	})
}

func schedEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s, ok, err := getWorkSchedule(r.Context(), pool, id)
	if err != nil || !ok {
		http.NotFound(w, r)
		return
	}
	weeklySet := map[int16]bool{}
	for _, d := range s.WeeklyOffDays {
		weeklySet[d] = true
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit work schedule", Modal: true,
		Main: fragments.WorkScheduleForm(fragments.WorkScheduleFormView{
			Title: "Edit work schedule", Action: path(app, "sched_edit_submit", id), DeleteHref: path(app, "sched_delete", id),
			Name: s.Name, IsDefault: s.IsDefault, Timezone: s.Timezone, WeeklyOff: weeklySet,
			WorkStart: formatClockPtr(s.WorkStart), WorkEnd: formatClockPtr(s.WorkEnd),
			ExpectedHours: formatDurationPtr(s.ExpectedHours), AutoTimeout: formatDurationPtr(s.AutoTimeout),
			WeekendOTMultiplier: strconv.FormatFloat(s.WeekendOTMultiplier, 'f', -1, 64),
			HolidayOTMultiplier: strconv.FormatFloat(s.HolidayOTMultiplier, 'f', -1, 64),
		}),
	})
}

func schedEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s, view, err := parseScheduleForm(r)
	if err != nil {
		view.Title = "Edit work schedule"
		view.Action = path(app, "sched_edit_submit", id)
		view.DeleteHref = path(app, "sched_delete", id)
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "Edit work schedule", Main: fragments.WorkScheduleForm(view)})
		return
	}
	tx, err := pool.Begin(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer tx.Rollback(r.Context())
	if s.IsDefault {
		_, _ = tx.Exec(r.Context(), `UPDATE hr_holidays.hr_work_schedules SET is_default = false WHERE id <> $1`, id)
	}
	var expNanos, autoNanos *int64
	if s.ExpectedHours != nil {
		v := int64(*s.ExpectedHours)
		expNanos = &v
	}
	if s.AutoTimeout != nil {
		v := int64(*s.AutoTimeout)
		autoNanos = &v
	}
	var wsVal, weVal *string
	if s.WorkStart != nil {
		v := s.WorkStart.Format("15:04:05")
		wsVal = &v
	}
	if s.WorkEnd != nil {
		v := s.WorkEnd.Format("15:04:05")
		weVal = &v
	}
	if _, err := tx.Exec(r.Context(),
		`UPDATE hr_holidays.hr_work_schedules
		 SET name=$2, is_default=$3, timezone=$4, weekly_off_days=$5, work_start=$6::time, work_end=$7::time,
		     expected_hours=$8, auto_timeout=$9, weekend_ot_multiplier=$10, holiday_ot_multiplier=$11, updated_at=now()
		 WHERE id=$1`,
		id, s.Name, s.IsDefault, s.Timezone, s.WeeklyOffDays, wsVal, weVal, expNanos, autoNanos, s.WeekendOTMultiplier, s.HolidayOTMultiplier); err != nil {
		view.Title = "Edit work schedule"
		view.Action = path(app, "sched_edit_submit", id)
		view.DeleteHref = path(app, "sched_delete", id)
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "Edit work schedule", Main: fragments.WorkScheduleForm(view)})
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, path(app, "sched_detail", id), http.StatusSeeOther)
}

func schedDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Delete work schedule", Modal: true,
		Main: fragments.DeleteConfirm(path(app, "sched_delete_submit", id), "this work schedule"),
	})
}

func schedDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr_holidays.hr_work_schedules WHERE id=$1`, id)
	http.Redirect(w, r, path(app, "sched_list", 0), http.StatusSeeOther)
}
