package lib

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_attendance/lib/fragments"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type calendarAttendanceEntry struct {
	ID            int64
	StartedAt     time.Time
	EndedAt       *time.Time
	EntryLocation string
	ExitLocation  string
	Href          string
	EditHref      string
	DeleteHref    string
}

type calendarLeaveEntry struct {
	ID        int64
	LeaveType string
	DayPart   string
	StartDate time.Time
	EndDate   time.Time
	Href      string
}

type calendarOffBlock struct {
	Title string
	Kind  string
	Start time.Time
	End   time.Time
}

type calendarOvertimeEntry struct {
	ID               int64
	WorkDate         time.Time
	Status           string // approved | pending
	WeightedOvertime time.Duration
	Href             string
}

func parseCalendarMonth(raw string, now time.Time, loc *time.Location) (int, time.Month) {
	if loc == nil {
		loc = time.UTC
	}
	raw = strings.TrimSpace(raw)
	if len(raw) == 7 {
		if t, err := time.Parse("2006-01", raw); err == nil {
			return t.Year(), t.Month()
		}
	}
	local := now.In(loc)
	return local.Year(), local.Month()
}

func formatCalendarDuration(d time.Duration) string {
	if d <= 0 {
		return "0m"
	}
	totalMins := int64(d.Round(time.Minute).Minutes())
	hours := totalMins / 60
	mins := totalMins % 60
	if hours > 0 && mins > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dm", mins)
}

func formatSummaryDays(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func buildEmployeeCalendar(
	year int,
	month time.Month,
	now time.Time,
	loc *time.Location,
	dateOfJoining *time.Time,
	resolved []hrholidays.ResolvedDay,
	attendances []calendarAttendanceEntry,
	leaves []calendarLeaveEntry,
	holidayTitles map[string]string,
	offBlocks []calendarOffBlock,
	overtimes []calendarOvertimeEntry,
) ([][]fragments.CalendarDayView, fragments.CalendarSummaryView) {
	if loc == nil {
		loc = time.UTC
	}
	nowLocal := now.In(loc)
	todayKey := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.UTC)

	var joinDate *time.Time
	if dateOfJoining != nil {
		jd := time.Date(dateOfJoining.Year(), dateOfJoining.Month(), dateOfJoining.Day(), 0, 0, 0, 0, time.UTC)
		joinDate = &jd
	}

	resolvedByKey := make(map[string]hrholidays.ResolvedDay, len(resolved))
	for _, r := range resolved {
		resolvedByKey[r.DateKey] = r
	}

	attByDate := map[string][]calendarAttendanceEntry{}
	for _, a := range attendances {
		dk := a.StartedAt.In(loc).Format("2006-01-02")
		attByDate[dk] = append(attByDate[dk], a)
	}

	leavesByDate := map[string][]calendarLeaveEntry{}
	for _, lv := range leaves {
		sd := time.Date(lv.StartDate.Year(), lv.StartDate.Month(), lv.StartDate.Day(), 0, 0, 0, 0, time.UTC)
		ed := time.Date(lv.EndDate.Year(), lv.EndDate.Month(), lv.EndDate.Day(), 0, 0, 0, 0, time.UTC)
		for cur := sd; !cur.After(ed); cur = cur.AddDate(0, 0, 1) {
			if cur.Year() == year && cur.Month() == month {
				dk := cur.Format("2006-01-02")
				leavesByDate[dk] = append(leavesByDate[dk], lv)
			}
		}
	}

	overtimeByDate := map[string][]calendarOvertimeEntry{}
	for _, ot := range overtimes {
		if ot.WeightedOvertime <= 0 {
			continue
		}
		if ot.Status != "approved" && ot.Status != "pending" {
			continue
		}
		wd := time.Date(ot.WorkDate.Year(), ot.WorkDate.Month(), ot.WorkDate.Day(), 0, 0, 0, 0, time.UTC)
		if wd.Year() == year && wd.Month() == month {
			dk := wd.Format("2006-01-02")
			overtimeByDate[dk] = append(overtimeByDate[dk], ot)
		}
	}

	firstDay := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	numDays := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	leading := int(firstDay.Weekday())

	var cells []fragments.CalendarDayView
	for i := 0; i < leading; i++ {
		cells = append(cells, fragments.CalendarDayView{InMonth: false})
	}

	var presentDays, absentDays, leaveDays, holidayOffDays float64
	var totalWorked, approvedOvertime, pendingOvertime time.Duration

	for d := 1; d <= numDays; d++ {
		dayUTC := time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
		dayStart := time.Date(year, month, d, 0, 0, 0, 0, loc)
		dayEnd := dayStart.AddDate(0, 0, 1)
		dateKey := dayUTC.Format("2006-01-02")

		dayType := hrholidays.DayWorking
		isWorking := true
		if rd, ok := resolvedByKey[dateKey]; ok {
			dayType = rd.DayType
			isWorking = rd.IsWorkingDay
		} else if dayUTC.Weekday() == time.Sunday {
			dayType = hrholidays.DayWeekend
			isWorking = false
		}

		isToday := dayUTC.Equal(todayKey)
		isPast := dayUTC.Before(todayKey)
		beforeJoining := joinDate != nil && dayUTC.Before(*joinDate)

		dayAtts := attByDate[dateKey]
		dayLeaves := leavesByDate[dateKey]
		dayOvertimes := overtimeByDate[dateKey]

		var dayDur time.Duration
		hasOpen := false
		for _, a := range dayAtts {
			if a.EndedAt != nil && a.EndedAt.After(a.StartedAt) {
				dayDur += a.EndedAt.Sub(a.StartedAt)
			} else if a.EndedAt == nil {
				hasOpen = true
			}
		}
		totalWorked += dayDur

		var badges []fragments.CalendarBadgeView
		primaryHref := ""
		if len(dayAtts) > 0 {
			primaryHref = dayAtts[0].Href
			for _, a := range dayAtts {
				endStr := "open"
				kind := "open"
				if a.EndedAt != nil {
					endStr = a.EndedAt.In(loc).Format("15:04")
					kind = "present"
				}
				label := a.StartedAt.In(loc).Format("15:04") + "–" + endStr
				badges = append(badges, fragments.CalendarBadgeView{Label: label, Kind: kind, Href: a.Href})
			}
			presentDays++
		}

		dayLeaveAmount := 0.0
		for _, lv := range dayLeaves {
			label := hrleaves.LeaveTypeName(lv.LeaveType)
			amt := 1.0
			if lv.DayPart == hrleaves.DayPartFirstHalf || lv.DayPart == hrleaves.DayPartSecondHalf {
				label += " (½)"
				amt = 0.5
			}
			if isWorking {
				dayLeaveAmount += amt
			}
			badges = append(badges, fragments.CalendarBadgeView{Label: label, Kind: "leave", Href: lv.Href})
		}
		if dayLeaveAmount > 1 {
			dayLeaveAmount = 1
		}
		leaveDays += dayLeaveAmount

		for _, ot := range dayOvertimes {
			durLabel := formatCalendarDuration(ot.WeightedOvertime)
			if ot.Status == "approved" {
				approvedOvertime += ot.WeightedOvertime
				badges = append(badges, fragments.CalendarBadgeView{
					Label: "OT " + durLabel,
					Kind:  "overtime_approved",
					Href:  ot.Href,
				})
			} else if ot.Status == "pending" {
				pendingOvertime += ot.WeightedOvertime
				badges = append(badges, fragments.CalendarBadgeView{
					Label: "OT " + durLabel + " (pending)",
					Kind:  "overtime_pending",
					Href:  ot.Href,
				})
			}
		}

		switch dayType {
		case hrholidays.DayHoliday:
			holidayOffDays++
			label := strings.TrimSpace(holidayTitles[dateKey])
			if label == "" {
				label = "Holiday"
			}
			badges = append(badges, fragments.CalendarBadgeView{Label: label, Kind: "holiday"})
		case hrholidays.DayOff:
			holidayOffDays++
			label := "Day off"
			for _, b := range offBlocks {
				if b.Kind == hrholidays.OffBlockUnscheduled && b.End.After(dayStart) && b.Start.Before(dayEnd) {
					if strings.TrimSpace(b.Title) != "" {
						label = strings.TrimSpace(b.Title)
					}
					break
				}
			}
			badges = append(badges, fragments.CalendarBadgeView{Label: label, Kind: "off_day"})
		case hrholidays.DayWeekend:
			holidayOffDays++
			badges = append(badges, fragments.CalendarBadgeView{Label: "Weekly off", Kind: "weekend"})
		}

		status := "upcoming"
		switch {
		case len(dayAtts) > 0:
			if hasOpen && dayDur == 0 {
				status = "open"
			} else {
				status = "present"
			}
		case len(dayLeaves) > 0:
			status = "leave"
		case dayType == hrholidays.DayHoliday:
			status = "holiday"
		case dayType == hrholidays.DayOff:
			status = "off_day"
		case dayType == hrholidays.DayWeekend:
			status = "weekend"
		case beforeJoining:
			status = "pre_joining"
			badges = append(badges, fragments.CalendarBadgeView{Label: "Before joining", Kind: "pre_joining"})
		case isPast && isWorking:
			status = "absent"
			absentDays++
			badges = append(badges, fragments.CalendarBadgeView{Label: "Absent", Kind: "absent"})
		case isToday && isWorking:
			status = "today"
			badges = append(badges, fragments.CalendarBadgeView{Label: "No punch", Kind: "upcoming"})
		}

		hours := ""
		if dayDur > 0 {
			hours = formatCalendarDuration(dayDur)
		}

		cells = append(cells, fragments.CalendarDayView{
			InMonth:     true,
			Day:         d,
			DateKey:     dateKey,
			IsToday:     isToday,
			Status:      status,
			PrimaryHref: primaryHref,
			Hours:       hours,
			Badges:      badges,
		})
	}

	for len(cells)%7 != 0 {
		cells = append(cells, fragments.CalendarDayView{InMonth: false})
	}

	weeks := make([][]fragments.CalendarDayView, 0, len(cells)/7)
	for i := 0; i < len(cells); i += 7 {
		weeks = append(weeks, cells[i:i+7])
	}

	summary := fragments.CalendarSummaryView{
		PresentDays:      formatSummaryDays(presentDays),
		AbsentDays:       formatSummaryDays(absentDays),
		LeaveDays:        formatSummaryDays(leaveDays),
		HolidayOffDays:   formatSummaryDays(holidayOffDays),
		TotalWorked:      formatCalendarDuration(totalWorked),
		ApprovedOvertime: formatCalendarDuration(approvedOvertime),
		PendingOvertime:  formatCalendarDuration(pendingOvertime),
	}
	return weeks, summary
}

func loadEmployeeForCalendar(ctx context.Context, app *core.App, pool *pgxpool.Pool, empID int64) (hr.Employee, bool, error) {
	if app != nil {
		if getEmp, ok := app.GetItem[hr.GetEmployeeFunc]("hr", "services", "get_employee"); ok && getEmp != nil {
			return getEmp(ctx, empID)
		}
	}
	var e hr.Employee
	err := pool.QueryRow(ctx, `
		SELECT e.id, e.user_id, e.date_of_joining, COALESCE(u.name, ''), u.email
		FROM hr.hr_employees e
		LEFT JOIN users.users u ON u.id = e.user_id
		WHERE e.id = $1`, empID).Scan(&e.ID, &e.UserID, &e.DateOfJoining, &e.User.Name, &e.User.Email)
	if err != nil {
		return hr.Employee{}, false, nil
	}
	return e, true, nil
}

func loadEmployeeScheduleInfo(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) (*time.Location, string) {
	if app != nil && userID > 0 {
		if fn, ok := app.GetItem[hrholidays.EffectiveScheduleFunc]("hr_holidays", "services", "effective_schedule"); ok && fn != nil {
			if sched, err := fn(ctx, userID); err == nil {
				return sched.Location(), sched.Name
			}
		}
	}
	if loc, err := time.LoadLocation(hr.DefaultLeaveTimezone); err == nil {
		return loc, ""
	}
	return time.UTC, ""
}

func loadEmployeeByUserID(ctx context.Context, pool *pgxpool.Pool, userID int64) hr.Employee {
	var e hr.Employee
	err := pool.QueryRow(ctx, `
		SELECT e.id, e.user_id, e.date_of_joining, COALESCE(u.name, ''), u.email
		FROM hr.hr_employees e
		LEFT JOIN users.users u ON u.id = e.user_id
		WHERE e.user_id = $1
		ORDER BY e.id ASC LIMIT 1`, userID).Scan(&e.ID, &e.UserID, &e.DateOfJoining, &e.User.Name, &e.User.Email)
	if err == nil {
		return e
	}
	e = hr.Employee{UserID: userID}
	_ = pool.QueryRow(ctx, `SELECT COALESCE(name, ''), email FROM users.users WHERE id = $1`, userID).Scan(&e.User.Name, &e.User.Email)
	return e
}

func myCalendar(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	emp := loadEmployeeByUserID(ctx, pool, actor.UserID)
	renderCalendarPage(app, w, r, pool, emp, actor, path(app, "my_calendar", 0), nil, "calendar")
}

func employeeCalendar(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	empID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || empID <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	emp, found, err := loadEmployeeForCalendar(ctx, app, pool, empID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	if !actor.Superuser && !hr.Allowed(app, hr.AllowHrPeopleView, actor.Role) && emp.UserID != actor.UserID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	renderCalendarPage(app, w, r, pool, emp, actor, path(app, "employee_calendar", emp.ID), hr.EmployeeMenu(app, ctx, emp.ID, emp.DisplayName(), "calendar"), "")
}

func renderCalendarPage(app *core.App, w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, emp hr.Employee, actor usersLib.Actor, basePath string, sidebar templ.Component, menu string) {
	ctx := r.Context()
	loc, schedName := loadEmployeeScheduleInfo(ctx, app, pool, emp.UserID)
	now := time.Now()
	year, month := parseCalendarMonth(r.URL.Query().Get("month"), now, loc)
	monthStart := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	monthEnd := monthStart.AddDate(0, 1, -1)
	monthEndExcl := monthStart.AddDate(0, 1, 0)

	// Resolved schedule days from hr_holidays.
	var resolved []hrholidays.ResolvedDay
	if fn, ok := app.GetItem[hrholidays.ResolveRangeFunc]("hr_holidays", "services", "resolve_range"); ok && fn != nil {
		resolved, _ = fn(ctx, emp.UserID, monthStart, monthEnd)
	} else {
		resolved, _ = hrholidays.ResolveRange(ctx, pool, emp.UserID, monthStart, monthEnd)
	}

	// Holiday titles (best-effort if hr_holidays tables exist).
	holidayTitles := map[string]string{}
	if hRows, herr := pool.Query(ctx,
		`SELECT to_char(date, 'YYYY-MM-DD'), COALESCE(title, '') FROM hr_holidays.hr_holidays WHERE date >= $1::date AND date <= $2::date AND kind = $3`,
		monthStart.Format("2006-01-02"), monthEnd.Format("2006-01-02"), hrholidays.HolidayPublic); herr == nil {
		for hRows.Next() {
			var dk, title string
			if err := hRows.Scan(&dk, &title); err == nil {
				holidayTitles[dk] = title
			}
		}
		hRows.Close()
	}

	// Off blocks overlapping the month (best-effort).
	var offBlocks []calendarOffBlock
	if bRows, berr := pool.Query(ctx,
		`SELECT COALESCE(title, ''), kind, start_time, end_time FROM hr_holidays.hr_off_blocks
		 WHERE (user_id IS NULL OR user_id = $1) AND end_time > $2 AND start_time < $3`,
		emp.UserID, monthStart, monthEndExcl); berr == nil {
		for bRows.Next() {
			var b calendarOffBlock
			if err := bRows.Scan(&b.Title, &b.Kind, &b.Start, &b.End); err == nil {
				offBlocks = append(offBlocks, b)
			}
		}
		bRows.Close()
	}

	// Attendances in the month for this employee.
	attRows, err := pool.Query(ctx, `
		SELECT id, started_at, ended_at,
		       public.ST_Y(started_position::public.geometry), public.ST_X(started_position::public.geometry),
		       public.ST_Y(ended_position::public.geometry), public.ST_X(ended_position::public.geometry)
		FROM hr.hr_attendances
		WHERE user_id = $1 AND started_at >= $2 AND started_at < $3
		ORDER BY started_at ASC, id ASC`,
		emp.UserID, monthStart, monthEndExcl)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var atts []calendarAttendanceEntry
	for attRows.Next() {
		var a calendarAttendanceEntry
		var entryLat, entryLon, exitLat, exitLon *float64
		if err := attRows.Scan(&a.ID, &a.StartedAt, &a.EndedAt, &entryLat, &entryLon, &exitLat, &exitLon); err != nil {
			attRows.Close()
			http.Error(w, err.Error(), 500)
			return
		}
		a.EntryLocation = formatLocation(entryLat, entryLon)
		a.ExitLocation = formatLocation(exitLat, exitLon)
		a.Href = path(app, "detail", a.ID)
		atts = append(atts, a)
	}
	attRows.Close()
	if err := attRows.Err(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	// Approved leaves overlapping the month (best-effort if hr_leaves is installed).
	var leaves []calendarLeaveEntry
	if lRows, lerr := pool.Query(ctx, `
		SELECT id, leave_type, day_part, start_date, end_date
		FROM hr_leaves.hr_leave_applications
		WHERE applied_by_id = $1 AND status = $2
		  AND end_date >= $3::date AND start_date <= $4::date
		ORDER BY start_date ASC, id ASC`,
		emp.UserID, hrleaves.StatusApproved, monthStart.Format("2006-01-02"), monthEnd.Format("2006-01-02")); lerr == nil {
		for lRows.Next() {
			var lv calendarLeaveEntry
			if err := lRows.Scan(&lv.ID, &lv.LeaveType, &lv.DayPart, &lv.StartDate, &lv.EndDate); err == nil {
				lv.Href, _ = httplib.Path(app, "hr_leaves", "detail", strconv.FormatInt(lv.ID, 10))
				leaves = append(leaves, lv)
			}
		}
		lRows.Close()
	}

	// Approved and pending overtime entries in the month (best-effort if hr_overtime is installed).
	var overtimes []calendarOvertimeEntry
	hasOvertime := false
	canViewOvertime := actor.Superuser || hr.Allowed(app, "hr_overtime.view", actor.Role)
	if otRows, oerr := pool.Query(ctx, `
		SELECT id, work_date, status, weighted_overtime
		FROM hr_overtime.hr_overtime_entries
		WHERE user_id = $1 AND status IN ('approved', 'pending')
		  AND work_date >= $2::date AND work_date <= $3::date
		  AND weighted_overtime > 0
		ORDER BY work_date ASC, id ASC`,
		emp.UserID, monthStart.Format("2006-01-02"), monthEnd.Format("2006-01-02")); oerr == nil {
		hasOvertime = true
		for otRows.Next() {
			var ot calendarOvertimeEntry
			var wtNanos int64
			if err := otRows.Scan(&ot.ID, &ot.WorkDate, &ot.Status, &wtNanos); err == nil {
				ot.WeightedOvertime = time.Duration(wtNanos)
				if canViewOvertime {
					ot.Href, _ = httplib.Path(app, "hr_overtime", "queue_detail", strconv.FormatInt(ot.ID, 10))
				}
				overtimes = append(overtimes, ot)
			}
		}
		otRows.Close()
	}

	weeks, summary := buildEmployeeCalendar(year, month, now, loc, emp.DateOfJoining, resolved, atts, leaves, holidayTitles, offBlocks, overtimes)
	if !hasOvertime {
		summary.ApprovedOvertime = ""
		summary.PendingOvertime = ""
	}

	prevMonth := monthStart.AddDate(0, -1, 0).Format("2006-01")
	nextMonth := monthStart.AddDate(0, 1, 0).Format("2006-01")
	dojStr := ""
	if emp.DateOfJoining != nil {
		dojStr = emp.DateOfJoining.Format("2006-01-02")
	}
	empName := emp.DisplayName()
	if empName == "" {
		if emp.ID > 0 {
			empName = fmt.Sprintf("Employee #%d", emp.ID)
		} else {
			empName = fmt.Sprintf("User #%d", emp.UserID)
		}
	}
	canMutate := actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role)
	createHref := ""
	if canMutate {
		createHref = path(app, "create", 0)
	}

	view := fragments.EmployeeCalendarView{
		Title:         "Calendar",
		EmployeeName:  empName,
		ScheduleName:  schedName,
		DateOfJoining: dojStr,
		Month:         monthStart.Format("2006-01"),
		Today:         now.In(loc).Format("2006-01-02"),
		MonthLabel:    monthStart.Format("January 2006"),
		PrevMonthHref: webcomponents.AppendQuery(basePath, "month", prevMonth),
		NextMonthHref: webcomponents.AppendQuery(basePath, "month", nextMonth),
		CreateHref:    createHref,
		Summary:       summary,
		Weeks:         weeks,
	}
	main := fragments.EmployeeCalendar(view)
	if httplib.IsPartial(r) {
		main = fragments.EmployeeCalendarWidget(view)
	}
	pageTitle := "Calendar"
	if empName != "" && sidebar != nil {
		pageTitle = empName + " - Calendar"
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   pageTitle,
		Menu:    menu,
		Sidebar: sidebar,
		Main:    main,
	})
}

func employeeAttendance(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	empID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || empID <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	emp, found, err := loadEmployeeForCalendar(ctx, app, pool, empID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	if !actor.Superuser && !hr.Allowed(app, hr.AllowHrPeopleView, actor.Role) && emp.UserID != actor.UserID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	vals := requestValues(r)
	q := trimQ(vals)
	action := path(app, "employee_attendance", emp.ID)

	from := ` FROM hr.hr_attendances a WHERE a.user_id = $1`
	args := []any{emp.UserID}
	search, err := hr.NewListSearch(ctx, pool, hr.AttendanceSearchModel(), q)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cond, args := search.Condition("a", args, nil)
	if cond != "" {
		from += " AND " + cond
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	pg := newPaging(action, vals, total)
	sql := `SELECT a.id, a.started_at, a.ended_at,
		public.ST_Y(a.started_position::public.geometry), public.ST_X(a.started_position::public.geometry),
		public.ST_Y(a.ended_position::public.geometry), public.ST_X(a.ended_position::public.geometry)` +
		from + fmt.Sprintf(` ORDER BY a.started_at DESC, a.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(ctx, sql, args...)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rs.Close()

	loc, schedName := loadEmployeeScheduleInfo(ctx, app, pool, emp.UserID)
	canMutate := actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role)
	var rows []fragments.EmployeeCalendarAttendanceRow
	for rs.Next() {
		var id int64
		var startedAt time.Time
		var endedAt *time.Time
		var entryLat, entryLon, exitLat, exitLon *float64
		if err := rs.Scan(&id, &startedAt, &endedAt, &entryLat, &entryLon, &exitLat, &exitLon); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		endedStr := "In progress"
		durStr := "-"
		if endedAt != nil {
			endedStr = endedAt.In(loc).Format("2006-01-02 15:04")
			if endedAt.After(startedAt) {
				durStr = formatCalendarDuration(endedAt.Sub(startedAt))
			}
		}
		row := fragments.EmployeeCalendarAttendanceRow{
			ID:            id,
			Date:          startedAt.In(loc).Format("2006-01-02"),
			StartedAt:     startedAt.In(loc).Format("15:04"),
			EndedAt:       endedStr,
			Duration:      durStr,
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

	empName := emp.DisplayName()
	if empName == "" {
		empName = fmt.Sprintf("Employee #%d", emp.ID)
	}
	createHref := ""
	if canMutate {
		createHref = path(app, "create", 0)
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   empName + " - Attendance",
		Sidebar: hr.EmployeeMenu(app, ctx, emp.ID, emp.DisplayName(), "attendance"),
		Main: fragments.EmployeeAttendance(fragments.EmployeeAttendanceView{
			Title:        "Attendance",
			EmployeeName: empName,
			ScheduleName: schedName,
			Query:        q,
			Schema:       search.Schema,
			Error:        search.Error,
			Action:       action,
			CreateHref:   createHref,
			Rows:         rows,
			Page:         pg.Page,
			Pages:        pg.Pages,
			PageSize:     pg.PageSize,
			PrevHref:     pg.PrevHref,
			NextHref:     pg.NextHref,
		}),
	})
}
