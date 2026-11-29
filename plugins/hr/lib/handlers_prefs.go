package lib

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
)

func preferencesForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	prefs, _ := loadPreferences(ctx, pool)
	employeeIDFormat := ""
	if prefs.EmployeeIDFormat != nil {
		employeeIDFormat = *prefs.EmployeeIDFormat
	}
	lat, lon, rng := "", "", ""
	if prefs.AttendanceLatitude != nil {
		lat = strconv.FormatFloat(*prefs.AttendanceLatitude, 'f', -1, 64)
	}
	if prefs.AttendanceLongitude != nil {
		lon = strconv.FormatFloat(*prefs.AttendanceLongitude, 'f', -1, 64)
	}
	if prefs.AttendanceRangeMeters != nil {
		rng = strconv.FormatFloat(*prefs.AttendanceRangeMeters, 'f', -1, 64)
	}

	// leave calc prefs
	rows, _ := pool.Query(ctx, `SELECT leave_type, consecutive_required, leave_allocated, schedule_kind, month, day_spec, timezone FROM hr.hr_leave_calc_preferences ORDER BY leave_type`)
	var leaveInfo strings.Builder
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var t, sk, ds, tz string
			var cr, la int64
			var mo *int
			_ = rows.Scan(&t, &cr, &la, &sk, &mo, &ds, &tz)
			leaveInfo.WriteString(t + " ")
		}
	}

	main := fragments.PreferencesForm(fragments.PreferencesView{
		Action:           routePath(app, namePrefsSub),
		EmployeeIDFormat: employeeIDFormat,
		Hint:             EmployeeIDFormatHint(),
		Latitude:         lat,
		Longitude:        lon,
		RangeMeters:      rng,
		LeaveSummary:     leaveInfo.String(),
	})
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Preferences", Sidebar: hrSidebar(app, "preferences"), Crumbs: []fragments.Crumb{{Label: "HR"}, {Label: "Preferences"}}, Main: main})
}

func preferencesSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vals := requestValues(r)
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	prefs, _ := loadPreferences(ctx, pool)
	if ef := strings.TrimSpace(first(vals, "employee_id_format")); ef != "" {
		prefs.EmployeeIDFormat = &ef
	} else {
		prefs.EmployeeIDFormat = nil
	}
	lat, lon, rng, zerr := parseAttendanceZone(first(vals, "attendance_latitude"), first(vals, "attendance_longitude"), first(vals, "attendance_range_meters"))
	if zerr != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "Preferences", Main: fragments.PreferencesForm(fragments.PreferencesView{Action: routePath(app, namePrefsSub), Error: zerr.Error()})})
		return
	}
	prefs.AttendanceLatitude, prefs.AttendanceLongitude, prefs.AttendanceRangeMeters = lat, lon, rng

	// employee ID format validation
	if prefs.EmployeeIDFormat != nil {
		if err := validateEmployeeIDFormat(*prefs.EmployeeIDFormat); err != nil {
			renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "Preferences", Main: fragments.PreferencesForm(fragments.PreferencesView{Action: routePath(app, namePrefsSub), Error: err.Error()})})
			return
		}
	}
	if err := savePreferences(ctx, pool, prefs); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{Title: "Preferences", Main: fragments.PreferencesForm(fragments.PreferencesView{Action: routePath(app, namePrefsSub), Error: err.Error()})})
		return
	}
	// leave-calc preferences (per leave type)
	for _, t := range []string{LeaveCasual, LeaveSick, LeavePrivilege} {
		prefix := "leave_" + t + "_"
		consecutive, _ := strconv.ParseInt(first(vals, prefix+"consecutive"), 10, 64)
		allocated, _ := strconv.ParseInt(first(vals, prefix+"allocated"), 10, 64)
		schedule := first(vals, prefix+"schedule")
		if schedule == "" {
			schedule = ScheduleYearly
		}
		daySpec := first(vals, prefix+"day")
		if daySpec == "" {
			daySpec = DayLast
		}
		tz := first(vals, prefix+"timezone")
		if tz == "" {
			tz = "Asia/Kolkata"
		}
		var month any
		if ms := strings.TrimSpace(first(vals, prefix+"month")); ms != "" {
			if n, err := strconv.Atoi(ms); err == nil {
				month = n
			}
		}
		_, _ = pool.Exec(ctx, `INSERT INTO hr.hr_leave_calc_preferences (created_at, updated_at, leave_type, consecutive_required, leave_allocated, schedule_kind, month, day_spec, timezone)
			VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (leave_type) DO UPDATE SET consecutive_required=EXCLUDED.consecutive_required, leave_allocated=EXCLUDED.leave_allocated, schedule_kind=EXCLUDED.schedule_kind, month=EXCLUDED.month, day_spec=EXCLUDED.day_spec, timezone=EXCLUDED.timezone, updated_at=now()`,
			t, consecutive, allocated, schedule, month, daySpec, tz)
	}
	seeOther(w, r, routePath(app, namePrefs))
}
