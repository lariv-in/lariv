package lib

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
)

func preferencesAddonComponents(app *core.App, ctx context.Context) []templ.Component {
	addons := PreferencesAddons(app)
	out := make([]templ.Component, 0, len(addons))
	for _, addon := range addons {
		if addon.Render != nil {
			if c := addon.Render(app, ctx); c != nil {
				out = append(out, c)
			}
		}
	}
	return out
}

func preferencesViewFromModels(app *core.App, ctx context.Context, prefs Preferences, leavePrefs [3]LeaveCalcPreference, errMsg string) fragments.PreferencesView {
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

	monthStr := func(m *int) string {
		if m == nil {
			return "1"
		}
		return strconv.Itoa(*m)
	}
	dayStr := func(d string) string {
		if strings.EqualFold(strings.TrimSpace(d), DayLast) {
			return DayLast
		}
		return d
	}

	return fragments.PreferencesView{
		Action:               routePath(app, namePrefsSub),
		Error:                errMsg,
		EmployeeIDFormat:     employeeIDFormat,
		Hint:                 EmployeeIDFormatHint(),
		Latitude:             lat,
		Longitude:            lon,
		RangeMeters:          rng,
		ShiftDuration:        formatShiftDuration(prefs.ShiftDuration),
		Timezone:             leavePrefs[0].Timezone,
		CasualAllocated:      strconv.FormatInt(leavePrefs[0].LeaveAllocated, 10),
		CasualScheduleKind:   leavePrefs[0].ScheduleKind,
		CasualMonth:          monthStr(leavePrefs[0].Month),
		CasualDay:            dayStr(leavePrefs[0].DaySpec),
		SickAllocated:        strconv.FormatInt(leavePrefs[1].LeaveAllocated, 10),
		SickScheduleKind:     leavePrefs[1].ScheduleKind,
		SickMonth:            monthStr(leavePrefs[1].Month),
		SickDay:              dayStr(leavePrefs[1].DaySpec),
		PrivilegeConsecutive: strconv.FormatInt(leavePrefs[2].ConsecutiveRequired, 10),
		PrivilegeAllocated:   strconv.FormatInt(leavePrefs[2].LeaveAllocated, 10),
		Addons:               preferencesAddonComponents(app, ctx),
	}
}

func preferencesForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}
	prefs, _ := loadPreferences(ctx, pool)
	leavePrefs, err := LoadLeaveCalcPreferences(ctx, pool)
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	main := fragments.PreferencesForm(preferencesViewFromModels(app, ctx, prefs, leavePrefs, errMsg))
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Preferences",
		Sidebar: hrSidebar(app, "preferences"),
		Crumbs:  []fragments.Crumb{{Label: "HR"}, {Label: "Preferences"}},
		Main:    main,
	})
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

	leaveInput := LeaveCalcPreferencesInput{
		Timezone:                     first(vals, "leave_timezone"),
		CasualLeaveAllocated:         first(vals, "leave_casual_allocated"),
		CasualScheduleKind:           first(vals, "leave_casual_schedule"),
		CasualMonth:                  first(vals, "leave_casual_month"),
		CasualDay:                    first(vals, "leave_casual_day"),
		SickLeaveAllocated:           first(vals, "leave_sick_allocated"),
		SickScheduleKind:             first(vals, "leave_sick_schedule"),
		SickMonth:                    first(vals, "leave_sick_month"),
		SickDay:                      first(vals, "leave_sick_day"),
		PrivilegeConsecutiveRequired: first(vals, "leave_privilege_consecutive"),
		PrivilegeLeaveAllocated:      first(vals, "leave_privilege_allocated"),
	}

	renderErr := func(msg string) {
		view := fragments.PreferencesView{
			Action:               routePath(app, namePrefsSub),
			Error:                msg,
			EmployeeIDFormat:     first(vals, "employee_id_format"),
			Hint:                 EmployeeIDFormatHint(),
			Latitude:             first(vals, "attendance_latitude"),
			Longitude:            first(vals, "attendance_longitude"),
			RangeMeters:          first(vals, "attendance_range_meters"),
			ShiftDuration:        first(vals, "shift_duration"),
			Timezone:             leaveInput.Timezone,
			CasualAllocated:      leaveInput.CasualLeaveAllocated,
			CasualScheduleKind:   leaveInput.CasualScheduleKind,
			CasualMonth:          leaveInput.CasualMonth,
			CasualDay:            leaveInput.CasualDay,
			SickAllocated:        leaveInput.SickLeaveAllocated,
			SickScheduleKind:     leaveInput.SickScheduleKind,
			SickMonth:            leaveInput.SickMonth,
			SickDay:              leaveInput.SickDay,
			PrivilegeConsecutive: leaveInput.PrivilegeConsecutiveRequired,
			PrivilegeAllocated:   leaveInput.PrivilegeLeaveAllocated,
			Addons:               preferencesAddonComponents(app, ctx),
		}
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   "Preferences",
			Sidebar: hrSidebar(app, "preferences"),
			Crumbs:  []fragments.Crumb{{Label: "HR"}, {Label: "Preferences"}},
			Main:    fragments.PreferencesForm(view),
		})
	}

	lat, lon, rng, zerr := parseAttendanceZone(first(vals, "attendance_latitude"), first(vals, "attendance_longitude"), first(vals, "attendance_range_meters"))
	if zerr != nil {
		renderErr(zerr.Error())
		return
	}
	prefs.AttendanceLatitude, prefs.AttendanceLongitude, prefs.AttendanceRangeMeters = lat, lon, rng

	shiftDuration, serr := parseShiftDuration(first(vals, "shift_duration"))
	if serr != nil {
		renderErr(serr.Error())
		return
	}
	prefs.ShiftDuration = shiftDuration

	if prefs.EmployeeIDFormat != nil {
		if err := validateEmployeeIDFormat(*prefs.EmployeeIDFormat); err != nil {
			renderErr(err.Error())
			return
		}
	}
	if err := savePreferences(ctx, pool, prefs); err != nil {
		renderErr(err.Error())
		return
	}
	if err := SaveLeaveCalcPreferences(ctx, pool, leaveInput); err != nil {
		renderErr(err.Error())
		return
	}
	for _, addon := range PreferencesAddons(app) {
		if addon.Save != nil {
			if err := addon.Save(app, ctx, vals); err != nil {
				renderErr(err.Error())
				return
			}
		}
	}
	seeOther(w, r, routePath(app, namePrefs))
}
