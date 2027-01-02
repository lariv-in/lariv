package lib

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_overtime/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var overtimeQueueColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "employee", Label: "Employee", Default: true},
	{Key: "work_date", Label: "Date", Default: true},
	{Key: "day_type", Label: "Day Type", Default: true},
	{Key: "worked", Label: "Worked", Default: true},
	{Key: "overtime", Label: "Overtime", Default: true},
	{Key: "payout", Label: "Payout", Default: false},
	{Key: "co", Label: "CO", Default: true},
	{Key: "status", Label: "Status", Default: true},
}

var overtimePayoutColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "employee", Label: "Employee", Default: true},
	{Key: "rate_expr", Label: "Rate Formula", Default: false},
	{Key: "salary", Label: "Basic Salary", Default: false},
	{Key: "hourly_rate", Label: "Rate / hr", Default: false},
	{Key: "approved_ot", Label: "Approved OT", Default: true},
	{Key: "approved_payout", Label: "Approved Payout", Default: false},
	{Key: "pending_ot", Label: "Pending OT", Default: true},
	{Key: "pending_payout", Label: "Pending Payout", Default: false},
	{Key: "unpaid_leave_days", Label: "LWP / Unpaid Days", Default: true},
}

func overtimeEntrySearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr_overtime", Table: "hr_overtime_entries", DefaultSearchField: "day_type", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[int64]{Column: "user_id", Required: true},
		&pgdb.Field[time.Time]{Column: "work_date", Required: true},
		&pgdb.Field[string]{Column: "day_type", Required: true},
		&pgdb.Field[int64]{Column: "worked_duration", Required: true},
		&pgdb.Field[int64]{Column: "expected_duration", Required: true},
		&pgdb.Field[int64]{Column: "overtime_duration", Required: true},
		&pgdb.Field[int64]{Column: "undertime_duration", Required: true},
		&pgdb.Field[float64]{Column: "multiplier", Required: true},
		&pgdb.Field[int64]{Column: "weighted_overtime", Required: true},
		&pgdb.Field[float64]{Column: "proposed_co", Required: true},
		&pgdb.Field[float64]{Column: "approved_co", Required: true},
		&pgdb.Field[string]{Column: "status", Required: true},
		&pgdb.Field[*int64]{Column: "decided_by_id"},
		&pgdb.Field[*time.Time]{Column: "decided_at"},
		&pgdb.Field[string]{Column: "decision_note", Required: true},
	}}
}

func overtimeQueueOrderSQL(sort string) string {
	desc := strings.HasPrefix(sort, "-")
	key := strings.TrimPrefix(sort, "-")
	dir := "ASC"
	if desc {
		dir = "DESC"
	}
	switch key {
	case "employee":
		return fmt.Sprintf("COALESCE(NULLIF(u.name,''), u.email, 'User #' || e.user_id::text) %s, e.work_date DESC, e.id DESC", dir)
	case "work_date":
		return fmt.Sprintf("e.work_date %s, e.id DESC", dir)
	case "day_type":
		return fmt.Sprintf("e.day_type %s, e.work_date DESC, e.id DESC", dir)
	case "worked":
		return fmt.Sprintf("e.worked_duration %s, e.work_date DESC, e.id DESC", dir)
	case "overtime":
		return fmt.Sprintf("e.weighted_overtime %s, e.work_date DESC, e.id DESC", dir)
	case "co":
		return fmt.Sprintf("(CASE WHEN e.status = 'approved' THEN e.approved_co ELSE e.proposed_co END) %s, e.work_date DESC, e.id DESC", dir)
	case "status":
		return fmt.Sprintf("e.status %s, e.work_date DESC, e.id DESC", dir)
	default:
		return "e.work_date DESC, e.id DESC"
	}
}

func toggleOvertimeSort(current, col string) string {
	if current == col {
		return "-" + col
	}
	return col
}

func overtimeSortDir(current, col string) string {
	switch current {
	case col:
		return "asc"
	case "-" + col:
		return "desc"
	default:
		return ""
	}
}

func overtimeQueueURL(basePath, table, q, sort string, page int, columns string, pageSize int) string {
	v := url.Values{}
	if table != "" {
		v.Set("table", table)
	}
	if q != "" {
		v.Set("q", q)
	}
	if sort != "" {
		v.Set("sort", sort)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if columns != "" {
		v.Set("columns", columns)
	}
	if pageSize > 0 && pageSize != webcomponents.PageSizeChoices[0] {
		v.Set("page_size", strconv.Itoa(pageSize))
	}
	enc := v.Encode()
	if enc == "" {
		return basePath
	}
	return basePath + "?" + enc
}

var employeeOvertimeQueueColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "work_date", Label: "Date", Default: true},
	{Key: "day_type", Label: "Day Type", Default: true},
	{Key: "worked", Label: "Worked", Default: true},
	{Key: "overtime", Label: "Overtime", Default: true},
	{Key: "payout", Label: "Payout", Default: false},
	{Key: "co", Label: "CO", Default: true},
	{Key: "status", Label: "Status", Default: true},
}

func queueColumnSpecsFor(isEmployee, showPayouts bool) []webcomponents.ColumnSpec {
	base := overtimeQueueColumnSpecs
	if isEmployee {
		base = employeeOvertimeQueueColumnSpecs
	}
	if showPayouts {
		return base
	}
	out := make([]webcomponents.ColumnSpec, 0, len(base))
	for _, spec := range base {
		if spec.Key == "payout" {
			continue
		}
		out = append(out, spec)
	}
	return out
}

func employeeDisplayName(emp hr.Employee) string {
	if name := emp.DisplayName(); name != "" {
		return name
	}
	return fmt.Sprintf("Employee #%d", emp.ID)
}

func loadEmployeeForOvertime(app *core.App, w http.ResponseWriter, r *http.Request) (hr.Employee, bool) {
	ctx := r.Context()
	empID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || empID <= 0 {
		http.NotFound(w, r)
		return hr.Employee{}, false
	}
	getEmp, ok := app.GetItem[hr.GetEmployeeFunc]("hr", "services", "get_employee")
	if !ok || getEmp == nil {
		http.Error(w, "hr get_employee service not found", http.StatusInternalServerError)
		return hr.Employee{}, false
	}
	emp, found, err := getEmp(ctx, empID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return hr.Employee{}, false
	}
	if !found {
		http.NotFound(w, r)
		return hr.Employee{}, false
	}
	actor, hasActor := hr.CurrentActor(app, ctx)
	if !hasActor {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return hr.Employee{}, false
	}
	if !actor.Superuser && !hr.Allowed(app, hr.AllowHrPeopleView, actor.Role) && emp.UserID != actor.UserID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return hr.Employee{}, false
	}
	return emp, true
}

func safeOvertimeRedirect(app *core.App, raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "/dashboard/hr/employees/") && !strings.HasPrefix(s, "//") {
		return s
	}
	if (s == "/dashboard/hr/overtime" || strings.HasPrefix(s, "/dashboard/hr/overtime?") || strings.HasPrefix(s, "/dashboard/hr/overtime/")) && !strings.HasPrefix(s, "//") {
		return s
	}
	return path(app, "overtime", 0)
}

func overtimeOverview(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderOvertimeOverview(app, w, r, nil)
}

func employeeOvertime(app *core.App, w http.ResponseWriter, r *http.Request) {
	emp, ok := loadEmployeeForOvertime(app, w, r)
	if !ok {
		return
	}
	renderOvertimeOverview(app, w, r, &emp)
}

func employeeRateExprForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	emp, ok := loadEmployeeForOvertime(app, w, r)
	if !ok {
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	override, _ := loadUserRateExpressionOverride(r.Context(), pool, emp.UserID)
	prefDefault := DefaultHourlyRateExpression
	if prefs, err := loadOvertimePreferences(r.Context(), pool); err == nil && strings.TrimSpace(prefs.HourlyRateExpression) != "" {
		prefDefault = prefs.HourlyRateExpression
	}
	action := path(app, "employee_rate_expr", emp.ID)
	if next := strings.TrimSpace(r.URL.Query().Get("next")); next != "" {
		action = webcomponents.AppendQuery(action, "next", safeOvertimeRedirect(app, next))
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Overtime rate formula",
		Modal: true,
		Main:  fragments.OvertimeRateExprForm(action, emp.DisplayName(), override, prefDefault, ""),
	})
}

func employeeRateExprSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	emp, ok := loadEmployeeForOvertime(app, w, r)
	if !ok {
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = parseMultipartOrForm(r)
	rawExpr := strings.TrimSpace(r.PostForm.Get("hourly_rate_expression"))
	if err := saveUserRateExpressionOverride(r.Context(), pool, emp.UserID, rawExpr); err != nil {
		prefDefault := DefaultHourlyRateExpression
		if prefs, perr := loadOvertimePreferences(r.Context(), pool); perr == nil && strings.TrimSpace(prefs.HourlyRateExpression) != "" {
			prefDefault = prefs.HourlyRateExpression
		}
		action := path(app, "employee_rate_expr", emp.ID)
		if next := strings.TrimSpace(r.URL.Query().Get("next")); next != "" {
			action = webcomponents.AppendQuery(action, "next", safeOvertimeRedirect(app, next))
		}
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Overtime rate formula",
			Main:  fragments.OvertimeRateExprForm(action, emp.DisplayName(), rawExpr, prefDefault, err.Error()),
		})
		return
	}
	next := strings.TrimSpace(r.PostForm.Get("next"))
	if next == "" {
		next = strings.TrimSpace(r.URL.Query().Get("next"))
	}
	target := path(app, "employee_overtime", emp.ID)
	if next != "" {
		target = safeOvertimeRedirect(app, next)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func entryCountLabel(n int64) string {
	if n == 1 {
		return "1 entry"
	}
	return fmt.Sprintf("%d entries", n)
}

type overtimeSummaryStats struct {
	ApprovedOT    time.Duration
	ApprovedCount int64
	PendingOT     time.Duration
	PendingCount  int64
	Undertime     time.Duration
	RejectedCount int64
}

func loadOvertimeSummaryStats(ctx context.Context, pool *pgxpool.Pool, filterUID int64) (overtimeSummaryStats, error) {
	query := `
		SELECT
			COALESCE(SUM(CASE WHEN status = 'approved' THEN weighted_overtime ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'approved' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'pending' THEN weighted_overtime ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(undertime_duration), 0),
			COALESCE(SUM(CASE WHEN status = 'rejected' THEN 1 ELSE 0 END), 0)
		FROM hr_overtime.hr_overtime_entries`
	var args []any
	if filterUID > 0 {
		query += ` WHERE user_id = $1`
		args = append(args, filterUID)
	}
	var approvedNanos, pendingNanos, undertimeNanos int64
	var st overtimeSummaryStats
	err := pool.QueryRow(ctx, query, args...).Scan(
		&approvedNanos, &st.ApprovedCount,
		&pendingNanos, &st.PendingCount,
		&undertimeNanos, &st.RejectedCount,
	)
	if err != nil {
		return overtimeSummaryStats{}, err
	}
	st.ApprovedOT = time.Duration(approvedNanos)
	st.PendingOT = time.Duration(pendingNanos)
	st.Undertime = time.Duration(undertimeNanos)
	return st, nil
}

func buildOvertimePayoutsView(
	app *core.App,
	title, storageKey, action, backURL string,
	canMutate bool,
	payoutSums []EmployeePayoutSummary,
	totApprovedPay, totPendingPay float64,
	vals url.Values,
) fragments.OvertimePayoutsView {
	colOpts, colEnabled, _ := webcomponents.ParseColumns(vals.Get("columns"), overtimePayoutColumnSpecs)
	var payoutRows []fragments.OvertimePayoutRow
	var totUnpaidDays float64
	for _, s := range payoutSums {
		baseStr := "-"
		if s.BaseSalary > 0 {
			baseStr = strconv.FormatFloat(s.BaseSalary, 'f', 2, 64)
		}
		rateStr := "-"
		if s.HourlyRate > 0 {
			rateStr = strconv.FormatFloat(s.HourlyRate, 'f', 2, 64)
		}
		rateExprHref := ""
		if canMutate && s.EmployeeID > 0 {
			rateExprHref = webcomponents.AppendQuery(path(app, "employee_rate_expr_form", s.EmployeeID), "next", backURL)
		}
		totUnpaidDays += s.UnpaidLeaveDays
		payoutRows = append(payoutRows, fragments.OvertimePayoutRow{
			EmployeeName:    s.EmployeeName,
			RateExpr:        s.RateExpression,
			RateExprError:   s.RateError,
			RateExprHref:    rateExprHref,
			BaseSalary:      baseStr,
			HourlyRate:      rateStr,
			ApprovedOT:      formatSignedDuration(s.ApprovedOT),
			ApprovedPayout:  strconv.FormatFloat(s.ApprovedPayout, 'f', 2, 64),
			PendingOT:       formatSignedDuration(s.PendingOT),
			PendingPayout:   strconv.FormatFloat(s.PendingPayout, 'f', 2, 64),
			UnpaidLeaveDays: formatLeaveFloat(s.UnpaidLeaveDays),
		})
	}
	return fragments.OvertimePayoutsView{
		Title:                title,
		TableKey:             TablePayouts,
		StorageKey:           storageKey,
		Action:               action,
		Columns:              colOpts,
		Enabled:              colEnabled,
		Rows:                 payoutRows,
		TotalApprovedPayout:  strconv.FormatFloat(totApprovedPay, 'f', 2, 64),
		TotalPendingPayout:   strconv.FormatFloat(totPendingPay, 'f', 2, 64),
		TotalUnpaidLeaveDays: formatLeaveFloat(totUnpaidDays),
	}
}

func renderOvertimeOverview(app *core.App, w http.ResponseWriter, r *http.Request, emp *hr.Employee) {
	ctx := r.Context()
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	isSuper := actor.Superuser
	canMutate := isSuper || hr.Allowed(app, AllowMutate, actor.Role)
	canDecide := canMutate || isSuper

	scope := ScopeGlobal
	action := path(app, "overtime", 0)
	title := "Overtime"
	pageTitle := "Overtime"
	storagePrefix := "hr-overtime-"
	payoutStorageKey := "hr-overtime-payout-summary"
	var filterUID int64
	if emp != nil {
		scope = ScopeEmployee
		action = path(app, "employee_overtime", emp.ID)
		pageTitle = employeeDisplayName(*emp) + " - Overtime"
		storagePrefix = "hr-employee-overtime-"
		payoutStorageKey = "hr-employee-overtime-payouts"
		filterUID = emp.UserID
	} else if !isSuper && !canMutate {
		filterUID = actor.UserID
	}

	showPending := isTableVisible(app, ctx, actor, scope, emp, TablePending)
	showApproved := isTableVisible(app, ctx, actor, scope, emp, TableApproved)
	showRejected := isTableVisible(app, ctx, actor, scope, emp, TableRejected)
	showPayouts := isTableVisible(app, ctx, actor, scope, emp, TablePayouts)
	showLeaves := emp != nil && isTableVisible(app, ctx, actor, scope, emp, TableLeaves)

	vals := requestValues(r)
	tableKey := strings.TrimSpace(vals.Get("table"))
	if tableKey != "" && (r.Method == httplib.MethodQuery || (httplib.IsPartial(r) && !httplib.IsNav(r))) {
		switch tableKey {
		case TablePending:
			if !showPending {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			pool, err := poolOf(app)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			v, err := buildOvertimeQueueView(ctx, app, pool, actor.UserID, isSuper, canMutate, canDecide, "pending", "Overtime Pending", storagePrefix+"pending", action, emp, showPayouts, vals)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: pageTitle, Main: fragments.OvertimeQueueTable(v)})
			return
		case TableApproved:
			if !showApproved {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			pool, err := poolOf(app)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			v, err := buildOvertimeQueueView(ctx, app, pool, actor.UserID, isSuper, canMutate, canDecide, "approved", "Overtime Approved", storagePrefix+"approved", action, emp, showPayouts, vals)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: pageTitle, Main: fragments.OvertimeQueueTable(v)})
			return
		case TableRejected:
			if !showRejected {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			pool, err := poolOf(app)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			v, err := buildOvertimeQueueView(ctx, app, pool, actor.UserID, isSuper, canMutate, canDecide, "rejected", "Overtime Rejected", storagePrefix+"rejected", action, emp, showPayouts, vals)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: pageTitle, Main: fragments.OvertimeQueueTable(v)})
			return
		case TablePayouts:
			if !showPayouts {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			pool, err := poolOf(app)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			payoutSums, totApprovedPay, totPendingPay, err := LoadOvertimePayoutSummaries(ctx, app, pool, filterUID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			v := buildOvertimePayoutsView(app, "Overtime Payout Summary", payoutStorageKey, action, action, canMutate, payoutSums, totApprovedPay, totPendingPay, vals)
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: pageTitle, Main: fragments.OvertimePayouts(v)})
			return
		}
	}

	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	showApprovedCard := isCardVisible(app, ctx, actor, scope, emp, CardApprovedOT)
	showPendingCard := isCardVisible(app, ctx, actor, scope, emp, CardPendingOT)
	showUndertimeCard := isCardVisible(app, ctx, actor, scope, emp, CardUndertime)
	showRejectedCard := isCardVisible(app, ctx, actor, scope, emp, CardRejectedCount)
	showUnpaidCard := isCardVisible(app, ctx, actor, scope, emp, CardUnpaidLeaveDays)

	var payoutSums []EmployeePayoutSummary
	var totApprovedPay, totPendingPay float64
	if showPayouts || showUnpaidCard {
		payoutSums, totApprovedPay, totPendingPay, err = LoadOvertimePayoutSummaries(ctx, app, pool, filterUID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	var stats overtimeSummaryStats
	if showApprovedCard || showPendingCard || showUndertimeCard || showRejectedCard {
		stats, err = loadOvertimeSummaryStats(ctx, pool, filterUID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	var unpaidDays float64
	if showUnpaidCard {
		if len(payoutSums) > 0 {
			for _, s := range payoutSums {
				unpaidDays += s.UnpaidLeaveDays
			}
		} else if filterUID > 0 {
			unpaidDays = loadUnpaidLeaveDays(ctx, app, pool, filterUID)
		}
	}

	var cards []fragments.OvertimeSummaryCard
	if showApprovedCard {
		cards = append(cards, fragments.OvertimeSummaryCard{
			Title:   "Approved OT",
			Value:   formatSignedDuration(stats.ApprovedOT),
			Subtext: entryCountLabel(stats.ApprovedCount),
			Tone:    "success",
		})
	}
	if showPendingCard {
		cards = append(cards, fragments.OvertimeSummaryCard{
			Title:   "Pending OT",
			Value:   formatSignedDuration(stats.PendingOT),
			Subtext: entryCountLabel(stats.PendingCount),
			Tone:    "selection",
		})
	}
	if showUndertimeCard {
		cards = append(cards, fragments.OvertimeSummaryCard{
			Title:   "Undertime",
			Value:   formatSignedDuration(stats.Undertime),
			Subtext: "Recorded across entries",
			Tone:    "default",
		})
	}
	if showRejectedCard {
		cards = append(cards, fragments.OvertimeSummaryCard{
			Title:   "Rejected Entries",
			Value:   strconv.FormatInt(stats.RejectedCount, 10),
			Subtext: "Rejected overtime",
			Tone:    "danger",
		})
	}
	if showUnpaidCard {
		cards = append(cards, fragments.OvertimeSummaryCard{
			Title:   "LWP / Unpaid Days",
			Value:   formatLeaveFloat(unpaidDays),
			Subtext: "Unpaid leave taken",
			Tone:    "default",
		})
	}

	var pendingView, approvedView, rejectedView fragments.OvertimeQueueView
	if showPending {
		pendingView, err = buildOvertimeQueueView(ctx, app, pool, actor.UserID, isSuper, canMutate, canDecide, "pending", "Overtime Pending", storagePrefix+"pending", action, emp, showPayouts, url.Values{"table": {TablePending}})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if showApproved {
		approvedView, err = buildOvertimeQueueView(ctx, app, pool, actor.UserID, isSuper, canMutate, canDecide, "approved", "Overtime Approved", storagePrefix+"approved", action, emp, showPayouts, url.Values{"table": {TableApproved}})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if showRejected {
		rejectedView, err = buildOvertimeQueueView(ctx, app, pool, actor.UserID, isSuper, canMutate, canDecide, "rejected", "Overtime Rejected", storagePrefix+"rejected", action, emp, showPayouts, url.Values{"table": {TableRejected}})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	var payoutsView fragments.OvertimePayoutsView
	if showPayouts {
		payoutsView = buildOvertimePayoutsView(app, "Overtime Payout Summary", payoutStorageKey, action, action, canMutate, payoutSums, totApprovedPay, totPendingPay, url.Values{"table": {TablePayouts}})
	}

	var leaveRows []fragments.LeaveSummaryRow
	if showLeaves {
		leaveRows = loadEmployeeLeaveRows(ctx, app, pool, emp.UserID)
	}

	rateExprHref := ""
	if emp != nil && canMutate && showPayouts {
		rateExprHref = webcomponents.AppendQuery(path(app, "employee_rate_expr_form", emp.ID), "next", action)
	}

	notice := ""
	if scanned := strings.TrimSpace(r.URL.Query().Get("scanned")); scanned != "" {
		notice = fmt.Sprintf("Scan complete: %s pending overtime entries recalculated from current schedules and attendances.", scanned)
	}

	page := fragments.Page{
		Title: pageTitle,
		Menu:  "overtime",
		Main: fragments.OvertimeOverview(fragments.OvertimeOverviewView{
			Title:         title,
			Notice:        notice,
			RateExprLabel: "Rate Formula",
			RateExprHref:  rateExprHref,
			SummaryCards:  cards,
			ShowPending:      showPending,
			Pending:          pendingView,
			ShowApproved:     showApproved,
			Approved:         approvedView,
			ShowRejected:     showRejected,
			Rejected:         rejectedView,
			ShowPayouts:      showPayouts,
			Payouts:          payoutsView,
			ShowLeaves:       showLeaves,
			Leaves:           leaveRows,
		}),
	}
	if emp != nil {
		page.Sidebar = hr.EmployeeMenu(app, ctx, emp.ID, emp.DisplayName(), "overtime")
	}
	renderPage(app, w, r, http.StatusOK, page)
}

func buildOvertimeQueueView(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	actorID int64,
	isSuper, canMutate, canDecide bool,
	statusFilter, title, storageKey, action string,
	emp *hr.Employee,
	showPayouts bool,
	vals url.Values,
) (fragments.OvertimeQueueView, error) {
	colSpecs := queueColumnSpecsFor(emp != nil, showPayouts)
	q := trimQ(vals)
	sort := strings.TrimSpace(vals.Get("sort"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), colSpecs)

	from := `
		FROM hr_overtime.hr_overtime_entries e
		LEFT JOIN users.users u ON u.id = e.user_id
		WHERE e.status = $1`
	args := []any{statusFilter}
	if emp != nil {
		from += ` AND e.user_id = $2`
		args = append(args, emp.UserID)
	} else if !isSuper && !canMutate {
		from += ` AND e.user_id = $2`
		args = append(args, actorID)
	}

	search, err := hr.NewListSearch(ctx, pool, overtimeEntrySearchModel(), q)
	if err != nil {
		return fragments.OvertimeQueueView{}, err
	}
	var userSearchFallback func(int) string
	if emp == nil {
		userSearchFallback = func(n int) string {
			return fmt.Sprintf("(LOWER(COALESCE(u.name, '')) LIKE $%d OR LOWER(COALESCE(u.email, '')) LIKE $%d)", n, n)
		}
	}
	cond, args := search.Condition("e", args, userSearchFallback)
	if cond != "" {
		from += " AND " + cond
	}

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		return fragments.OvertimeQueueView{}, err
	}
	pg := newPaging(action, vals, total)

	query := `
		SELECT e.id, e.user_id, COALESCE(NULLIF(u.name,''), u.email, 'User #' || e.user_id::text),
		       to_char(e.work_date, 'YYYY-MM-DD'), e.day_type,
		       e.worked_duration, e.expected_duration, e.weighted_overtime,
		       CASE WHEN e.status = 'approved' THEN e.approved_co::double precision ELSE e.proposed_co::double precision END,
		       initcap(e.status)` + from +
		fmt.Sprintf(` ORDER BY %s LIMIT $%d OFFSET $%d`, overtimeQueueOrderSQL(sort), len(args)+1, len(args)+2)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(ctx, query, args...)
	if err != nil {
		return fragments.OvertimeQueueView{}, err
	}
	defer rs.Close()

	var rateByUser map[int64]float64
	if showPayouts && colEnabled["payout"] {
		var filterUID int64
		if emp != nil {
			filterUID = emp.UserID
		} else if !isSuper && !canMutate {
			filterUID = actorID
		}
		payoutSums, _, _, _ := LoadOvertimePayoutSummaries(ctx, app, pool, filterUID)
		rateByUser = make(map[int64]float64, len(payoutSums))
		for _, s := range payoutSums {
			rateByUser[s.UserID] = s.HourlyRate
		}
	}

	var rows []fragments.OvertimeEntryRow
	for rs.Next() {
		var id, uid, workedNanos, expNanos, otNanos int64
		var uname, workDate, dayType, st string
		var coVal float64
		if err := rs.Scan(&id, &uid, &uname, &workDate, &dayType, &workedNanos, &expNanos, &otNanos, &coVal, &st); err != nil {
			return fragments.OvertimeQueueView{}, err
		}
		idStr := strconv.FormatInt(id, 10)
		payoutStr := "-"
		if rateByUser != nil {
			if rate := rateByUser[uid]; rate > 0 {
				payoutStr = strconv.FormatFloat(computePayout(time.Duration(otNanos), rate), 'f', 2, 64)
			}
		}
		row := fragments.OvertimeEntryRow{
			ID:         idStr,
			UserName:   uname,
			WorkDate:   workDate,
			DayType:    dayType,
			Worked:     formatSignedDuration(time.Duration(workedNanos)),
			Expected:   formatSignedDuration(time.Duration(expNanos)),
			Overtime:   formatSignedDuration(time.Duration(otNanos)),
			Payout:     payoutStr,
			ProposedCO: formatLeaveFloat(coVal),
			Status:     st,
			Href:       path(app, "queue_detail", id),
		}
		if canMutate || actorMayApprove(ctx, pool, actorID, isSuper, uid) {
			row.ApproveHref = path(app, "queue_approve", id)
			row.RejectHref = path(app, "queue_reject", id)
			row.RevokeHref = path(app, "queue_revoke", id)
		}
		rows = append(rows, row)
	}
	if err := rs.Err(); err != nil {
		return fragments.OvertimeQueueView{}, err
	}

	sortHeader := func(key, label string) fragments.QueueSortHeader {
		return fragments.QueueSortHeader{
			Label: label,
			Href:  overtimeQueueURL(action, statusFilter, q, toggleOvertimeSort(sort, key), 1, colEncoded, pg.PageSize),
			Dir:   overtimeSortDir(sort, key),
		}
	}

	scanHref := path(app, "queue_scan", 0)
	bulkApproveHref := webcomponents.AppendQuery(path(app, "queue_bulk_approve", 0), "next", action)
	bulkRejectHref := webcomponents.AppendQuery(path(app, "queue_bulk_reject", 0), "next", action)
	if emp != nil {
		scanHref = ""
	}

	return fragments.OvertimeQueueView{
		Title:           title,
		TableKey:        statusFilter,
		StorageKey:      storageKey,
		Action:          action,
		StatusFilter:    statusFilter,
		Query:           q,
		Schema:          search.Schema,
		Sort:            sort,
		Error:           search.Error,
		Columns:         colOpts,
		Enabled:         colEnabled,
		EmployeeSort:    sortHeader("employee", "Employee"),
		DateSort:        sortHeader("work_date", "Date"),
		DayTypeSort:     sortHeader("day_type", "Day Type"),
		WorkedSort:      sortHeader("worked", "Worked"),
		OvertimeSort:    sortHeader("overtime", "Overtime"),
		COSort:          sortHeader("co", "CO"),
		StatusSort:      sortHeader("status", "Status"),
		ScanHref:        scanHref,
		BulkApproveHref: bulkApproveHref,
		BulkRejectHref:  bulkRejectHref,
		CanDecide:       canDecide,
		Rows:            rows,
		Page:            pg.Page,
		Pages:           pg.Pages,
		PageSize:        pg.PageSize,
		PrevHref:        pg.PrevHref,
		NextHref:        pg.NextHref,
	}, nil
}

func queueDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var uid, workedNanos, expNanos, otNanos, underNanos, weightedNanos int64
	var uname, workDate, dayType, st, decidedBy, decidedAt, note string
	var mult, proposedCO, approvedCO float64
	err = pool.QueryRow(r.Context(), `
		SELECT e.user_id, COALESCE(NULLIF(u.name,''), u.email, 'User #' || e.user_id::text),
		       to_char(e.work_date, 'YYYY-MM-DD'), e.day_type, initcap(e.status),
		       e.worked_duration, e.expected_duration, e.overtime_duration, e.undertime_duration,
		       e.multiplier::double precision, e.weighted_overtime,
		       e.proposed_co::double precision, e.approved_co::double precision,
		       COALESCE(NULLIF(d.name,''), d.email, ''),
		       COALESCE(to_char(e.decided_at, 'YYYY-MM-DD HH24:MI'), ''),
		       COALESCE(e.decision_note, '')
		FROM hr_overtime.hr_overtime_entries e
		LEFT JOIN users.users u ON u.id = e.user_id
		LEFT JOIN users.users d ON d.id = e.decided_by_id
		WHERE e.id = $1`, id).
		Scan(&uid, &uname, &workDate, &dayType, &st,
			&workedNanos, &expNanos, &otNanos, &underNanos,
			&mult, &weightedNanos, &proposedCO, &approvedCO,
			&decidedBy, &decidedAt, &note)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	actorID, isSuper := actorInfo(app, r)
	canMutate := isSuper || hr.Allowed(app, AllowMutate, func() string {
		if a, ok := hr.CurrentActor(app, r.Context()); ok {
			return a.Role
		}
		return ""
	}())
	canDecide := canMutate || actorMayApprove(r.Context(), pool, actorID, isSuper, uid)
	if !isSuper && !canDecide && uid != actorID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	rateExpr, _, hourlyRate, rateErr := loadUserRateExprAndRate(r.Context(), app, pool, uid)
	rateStr := "Not set"
	payoutStr := "-"
	if rateErr != "" {
		rateStr = "Error: " + rateErr
	} else if hourlyRate > 0 {
		rateStr = strconv.FormatFloat(hourlyRate, 'f', 2, 64)
		payoutStr = strconv.FormatFloat(computePayout(time.Duration(weightedNanos), hourlyRate), 'f', 2, 64)
	}

	menuKey := "overtime"
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Overtime Entry #" + strconv.FormatInt(id, 10),
		Menu:  menuKey,
		Sidebar: hr.RecordMenu(app, menuKey, "Overtime: "+uname+" ("+workDate+")", []hr.RecordLink{
			{Title: "Detail", Href: path(app, "queue_detail", id), Active: true},
		}),
		Main: fragments.OvertimeEntryDetail(fragments.OvertimeEntryDetailView{
			Title:            "Overtime Entry #" + strconv.FormatInt(id, 10),
			UserName:         uname,
			WorkDate:         workDate,
			DayType:          dayType,
			Status:           st,
			Worked:           formatSignedDuration(time.Duration(workedNanos)),
			Expected:         formatSignedDuration(time.Duration(expNanos)),
			Overtime:         formatSignedDuration(time.Duration(otNanos)),
			Undertime:        formatSignedDuration(time.Duration(underNanos)),
			Multiplier:       strconv.FormatFloat(mult, 'f', -1, 64) + "x",
			WeightedOvertime: formatSignedDuration(time.Duration(weightedNanos)),
			RateExpr:         rateExpr,
			HourlyRate:       rateStr,
			Payout:           payoutStr,
			ProposedCO:       formatLeaveFloat(proposedCO),
			ApprovedCO:       formatLeaveFloat(approvedCO),
			DecidedBy:        decidedBy,
			DecidedAt:        decidedAt,
			DecisionNote:     note,
			CanDecide:        canDecide,
			ApproveHref:      path(app, "queue_approve", id),
			RejectHref:       path(app, "queue_reject", id),
			RevokeHref:       path(app, "queue_revoke", id),
			QueueHref:        path(app, "overtime", 0),
		}),
	})
}

func queueScanSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	count, err := DetectPendingOvertime(r.Context(), app, pool)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("%s?scanned=%d", path(app, "overtime", 0), count), http.StatusSeeOther)
}

func parseMultipartOrForm(r *http.Request) error {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return r.ParseMultipartForm(32 << 20)
	}
	return r.ParseForm()
}

func parseOvertimeIDs(raw []string) []int64 {
	seen := make(map[int64]bool, len(raw))
	var ids []int64
	for _, s := range raw {
		id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

func loadOvertimeDecisionSummary(ctx context.Context, app *core.App, pool *pgxpool.Pool, ids []int64, pendingOnly bool) (fragments.OvertimeDecisionSummary, float64, error) {
	if len(ids) == 0 {
		return fragments.OvertimeDecisionSummary{
			TotalOvertime:   "0m",
			TotalPayout:     "-",
			TotalProposedCO: "0",
		}, 0, nil
	}
	query := `
		SELECT e.id, e.user_id, COALESCE(NULLIF(u.name,''), u.email, 'User #' || e.user_id::text),
		       to_char(e.work_date, 'YYYY-MM-DD'), e.day_type,
		       e.worked_duration, e.expected_duration, e.weighted_overtime,
		       CASE WHEN e.status = 'approved' THEN e.approved_co::double precision ELSE e.proposed_co::double precision END,
		       initcap(e.status)
		FROM hr_overtime.hr_overtime_entries e
		LEFT JOIN users.users u ON u.id = e.user_id
		WHERE e.id = ANY($1::bigint[])`
	if pendingOnly {
		query += ` AND e.status = 'pending'`
	}
	query += ` ORDER BY e.work_date DESC, e.id DESC`

	rs, err := pool.Query(ctx, query, ids)
	if err != nil {
		return fragments.OvertimeDecisionSummary{}, 0, err
	}
	defer rs.Close()

	rateByUser := map[int64]float64{}
	var rows []fragments.OvertimeEntryRow
	var totalOT time.Duration
	var totalPayout float64
	var hasRate bool
	var totalCO float64
	var firstProposedCO float64

	for rs.Next() {
		var id, uid, workedNanos, expNanos, otNanos int64
		var uname, workDate, dayType, st string
		var coVal float64
		if err := rs.Scan(&id, &uid, &uname, &workDate, &dayType, &workedNanos, &expNanos, &otNanos, &coVal, &st); err != nil {
			return fragments.OvertimeDecisionSummary{}, 0, err
		}
		rate, ok := rateByUser[uid]
		if !ok {
			_, rate = loadUserHourlyRate(ctx, app, pool, uid)
			rateByUser[uid] = rate
		}
		payoutStr := "-"
		if rate > 0 {
			hasRate = true
			p := computePayout(time.Duration(otNanos), rate)
			totalPayout += p
			payoutStr = strconv.FormatFloat(p, 'f', 2, 64)
		}
		if len(rows) == 0 {
			firstProposedCO = coVal
		}
		totalOT += time.Duration(otNanos)
		totalCO += coVal
		rows = append(rows, fragments.OvertimeEntryRow{
			ID:         strconv.FormatInt(id, 10),
			UserName:   uname,
			WorkDate:   workDate,
			DayType:    dayType,
			Worked:     formatSignedDuration(time.Duration(workedNanos)),
			Expected:   formatSignedDuration(time.Duration(expNanos)),
			Overtime:   formatSignedDuration(time.Duration(otNanos)),
			Payout:     payoutStr,
			ProposedCO: formatLeaveFloat(coVal),
			Status:     st,
		})
	}
	if err := rs.Err(); err != nil {
		return fragments.OvertimeDecisionSummary{}, 0, err
	}

	totalPayoutStr := "-"
	if hasRate {
		totalPayoutStr = strconv.FormatFloat(totalPayout, 'f', 2, 64)
	}
	return fragments.OvertimeDecisionSummary{
		Count:           len(rows),
		TotalOvertime:   formatSignedDuration(totalOT),
		TotalPayout:     totalPayoutStr,
		TotalProposedCO: formatLeaveFloat(totalCO),
		Rows:            rows,
	}, firstProposedCO, nil
}

func queueApproveForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	summary, proposedCO, err := loadOvertimeDecisionSummary(r.Context(), app, pool, []int64{id}, false)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if summary.Count == 0 {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Approve overtime",
		Modal: true,
		Main:  fragments.OvertimeEntryApproveForm(path(app, "queue_approve", id), formatLeaveFloat(proposedCO), summary, ""),
	})
}

func queueApproveSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_ = parseMultipartOrForm(r)
	var coOverride *float64
	if raw := strings.TrimSpace(r.PostForm.Get("approved_co")); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || v < 0 {
			http.Error(w, "invalid approved_co", http.StatusUnprocessableEntity)
			return
		}
		coOverride = &v
	}
	note := strings.TrimSpace(r.PostForm.Get("decision_note"))
	actorID, _ := actorInfo(app, r)
	if err := ApproveOvertimeEntry(r.Context(), app, pool, id, actorID, coOverride, note); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	http.Redirect(w, r, path(app, "queue_detail", id), http.StatusSeeOther)
}

func queueRejectForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	summary, _, err := loadOvertimeDecisionSummary(r.Context(), app, pool, []int64{id}, false)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if summary.Count == 0 {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Reject overtime",
		Modal: true,
		Main:  fragments.OvertimeEntryRejectForm(path(app, "queue_reject", id), summary, ""),
	})
}

func queueRejectSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_ = parseMultipartOrForm(r)
	note := strings.TrimSpace(r.PostForm.Get("decision_note"))
	actorID, _ := actorInfo(app, r)
	if err := RejectOvertimeEntry(r.Context(), pool, id, actorID, note); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	http.Redirect(w, r, path(app, "queue_detail", id), http.StatusSeeOther)
}

func queueRevokeForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Revoke overtime decision",
		Modal: true,
		Main:  fragments.ConfirmAction("Revoke decision", path(app, "queue_revoke", id), "Revoke this decision and reset the entry to Pending?", "Revoke", ""),
	})
}

func queueRevokeSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := RevokeOvertimeEntry(r.Context(), app, pool, id); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	http.Redirect(w, r, path(app, "overtime", 0), http.StatusSeeOther)
}

func queueBulkApproveForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderBulkOvertimeForm(app, w, r, true)
}

func queueBulkRejectForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderBulkOvertimeForm(app, w, r, false)
}

func renderBulkOvertimeForm(app *core.App, w http.ResponseWriter, r *http.Request, approve bool) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_ = r.ParseForm()
	ids := parseOvertimeIDs(append(append([]string{}, r.Form["id"]...), r.Form["entry_ids"]...))
	summary, _, err := loadOvertimeDecisionSummary(r.Context(), app, pool, ids, true)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	routeName := "queue_bulk_reject"
	title := "Reject selected overtime"
	if approve {
		routeName = "queue_bulk_approve"
		title = "Approve selected overtime"
	}
	action := path(app, routeName, 0)
	if next := strings.TrimSpace(r.URL.Query().Get("next")); next != "" {
		action = webcomponents.AppendQuery(action, "next", safeOvertimeRedirect(app, next))
	}
	main := fragments.OvertimeBulkRejectForm(action, summary, "")
	if approve {
		main = fragments.OvertimeBulkApproveForm(action, summary, "")
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: title,
		Modal: true,
		Main:  main,
	})
}

func queueBulkDecideSubmit(app *core.App, w http.ResponseWriter, r *http.Request, defaultNote string, fn func(pool *pgxpool.Pool, id, actorID int64, note string)) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	actorID, _ := actorInfo(app, r)
	note := strings.TrimSpace(r.PostForm.Get("decision_note"))
	if note == "" {
		note = defaultNote
	}
	ids := parseOvertimeIDs(append(append([]string{}, r.PostForm["id"]...), r.PostForm["entry_ids"]...))
	for _, id := range ids {
		fn(pool, id, actorID, note)
	}
	http.Redirect(w, r, safeOvertimeRedirect(app, r.URL.Query().Get("next")), http.StatusSeeOther)
}

func queueBulkApproveSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	queueBulkDecideSubmit(app, w, r, "Bulk approved", func(pool *pgxpool.Pool, id, actorID int64, note string) {
		_ = ApproveOvertimeEntry(r.Context(), app, pool, id, actorID, nil, note)
	})
}

func queueBulkRejectSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	queueBulkDecideSubmit(app, w, r, "Bulk rejected", func(pool *pgxpool.Pool, id, actorID int64, note string) {
		_ = RejectOvertimeEntry(r.Context(), pool, id, actorID, note)
	})
}
