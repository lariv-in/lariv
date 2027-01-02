package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_leaves/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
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
	return fragments.Shell(app, ctx, fragments.PageFrom(ctx))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	return fragments.Nav(app, fragments.PageFrom(ctx))
}

func renderBody(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Body(fragments.PageFrom(ctx))
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	// Preserve modal wrapping only on GET partial requests so 422 validation
	// responses replace the open <lariv-form> inline without nesting a modal.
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

// actorMayApprove reports whether actorID is a superuser or the direct manager
// recorded in hr.hr_employees for targetUserID.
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

func floorDays(v float64) float64 {
	return math.Floor(v + 1e-9)
}

func buildLeaveSummaryCards(balances []LeaveBalanceSummary) []fragments.LeaveSummaryCard {
	var totalEarned, totalUsed, paidUsed, lwpUsed, totalAvailable float64
	for _, b := range balances {
		used := floorDays(b.Used)
		totalUsed += used
		if b.IsPaid {
			totalEarned += floorDays(b.Earned)
			paidUsed += used
			totalAvailable += floorDays(b.Balance)
		} else {
			lwpUsed += used
		}
	}
	usedSubtext := "Paid leaves"
	if lwpUsed > 1e-9 {
		usedSubtext = fmt.Sprintf("Paid: %s · LWP: %s", formatDays(paidUsed), formatDays(lwpUsed))
	}
	cards := make([]fragments.LeaveSummaryCard, 0, len(balances)+2)
	cards = append(cards,
		fragments.LeaveSummaryCard{
			Title:   "Total Available",
			Value:   formatDays(totalAvailable),
			Subtext: fmt.Sprintf("Earned: %s", formatDays(totalEarned)),
			Tone:    "success",
		},
		fragments.LeaveSummaryCard{
			Title:   "Total Used",
			Value:   formatDays(totalUsed),
			Subtext: usedSubtext,
			Tone:    "selection",
		},
	)
	for _, b := range balances {
		used := floorDays(b.Used)
		if b.IsPaid {
			cards = append(cards, fragments.LeaveSummaryCard{
				Title:   b.Name,
				Value:   formatDays(floorDays(b.Balance)),
				Subtext: fmt.Sprintf("Used: %s · Earned: %s", formatDays(used), formatDays(floorDays(b.Earned))),
				Tone:    "default",
			})
		} else {
			cards = append(cards, fragments.LeaveSummaryCard{
				Title:   b.Name,
				Value:   formatDays(used),
				Subtext: "Used · Unpaid (Unlimited)",
				Tone:    "default",
			})
		}
	}
	return cards
}

func leavesOverview(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	actorID := actor.UserID
	isSuper := actor.Superuser
	leavesPath := path(app, "leaves", 0)

	vals := requestValues(r)
	tableKey := strings.TrimSpace(vals.Get("table"))
	if tableKey != "" && (r.Method == httplib.MethodQuery || (httplib.IsPartial(r) && !httplib.IsNav(r))) {
		switch tableKey {
		case "pending":
			v, err := buildLeavesListView(ctx, app, pool, actorID, isSuper, "pending", "Pending Applications", "No pending leave applications.", leavesPath, vals)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			v.TableKey = "pending"
			v.CreateHref = path(app, "create", 0)
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Leaves", Main: fragments.LeaveListTable(v)})
			return
		case "approved":
			v, err := buildLeavesListView(ctx, app, pool, actorID, isSuper, "approved", "Leaves Approved", "No approved leaves.", leavesPath, vals)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			v.TableKey = "approved"
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Leaves", Main: fragments.LeaveListTable(v)})
			return
		case "rejected":
			v, err := buildLeavesListView(ctx, app, pool, actorID, isSuper, "rejected", "Leaves Rejected", "No rejected leaves.", leavesPath, vals)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			v.TableKey = "rejected"
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Leaves", Main: fragments.LeaveListTable(v)})
			return
		case "journal":
			if !isSuper {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			v, err := buildLeaveJournalView(ctx, app, pool, r, "Leave Journal", "hr-leave-journal", leavesPath, nil, nil, vals)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			v.TableKey = "journal"
			renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Leaves", Main: fragments.LeaveJournalTable(v)})
			return
		}
	}

	var summaryScope *int64
	if !isSuper {
		summaryScope = &actorID
	}
	balances, err := loadLeaveBalancesScoped(ctx, pool, summaryScope)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	pendingView, err := buildLeavesListView(ctx, app, pool, actorID, isSuper, "pending", "Pending Applications", "No pending leave applications.", leavesPath, url.Values{"table": {"pending"}})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	pendingView.TableKey = "pending"
	pendingView.CreateHref = path(app, "create", 0)

	approvedView, err := buildLeavesListView(ctx, app, pool, actorID, isSuper, "approved", "Leaves Approved", "No approved leaves.", leavesPath, url.Values{"table": {"approved"}})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	approvedView.TableKey = "approved"

	rejectedView, err := buildLeavesListView(ctx, app, pool, actorID, isSuper, "rejected", "Leaves Rejected", "No rejected leaves.", leavesPath, url.Values{"table": {"rejected"}})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	rejectedView.TableKey = "rejected"

	var journalView fragments.LeaveJournalListView
	if isSuper {
		journalView, err = buildLeaveJournalView(ctx, app, pool, r, "Leave Journal", "hr-leave-journal", leavesPath, nil, nil, url.Values{"table": {"journal"}})
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		journalView.TableKey = "journal"
		if journalView.CanMutate {
			journalView.RecalculateAction = path(app, "journal_recalculate", 0)
		}
	}

	notice := ""
	if isSuper && strings.TrimSpace(r.URL.Query().Get("recalculated")) == "1" {
		notice = "Leave journal recalculated."
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Leaves",
		Menu:  "leaves",
		Main: fragments.LeavesOverview(fragments.LeavesOverviewView{
			Title:        "Leaves",
			Notice:       notice,
			SummaryCards: buildLeaveSummaryCards(balances),
			Pending:      pendingView,
			Approved:     approvedView,
			Rejected:     rejectedView,
			ShowJournal:  isSuper,
			Journal:      journalView,
		}),
	})
}

func buildLeavesListView(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	actorID int64,
	isSuper bool,
	mode, title, emptyText, action string,
	vals url.Values,
) (fragments.LeaveListView, error) {
	q := trimQ(vals)

	from := `
		FROM hr_leaves.hr_leave_applications l
		LEFT JOIN users.users u ON u.id = l.applied_by_id
		WHERE 1=1`

	var args []any
	argIdx := 1
	switch mode {
	case "pending":
		from += ` AND l.status = 'pending'`
		if !isSuper {
			from += fmt.Sprintf(` AND l.applied_by_id = $%d`, argIdx)
			args = append(args, actorID)
			argIdx++
		}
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
	search, err := hr.NewListSearch(ctx, pool, leaveSearchModel(), q)
	if err != nil {
		return fragments.LeaveListView{}, err
	}
	cond, args := search.Condition("l", args, func(n int) string {
		return fmt.Sprintf("LOWER(COALESCE(u.name, '')) LIKE $%d", n)
	})
	if cond != "" {
		from += " AND " + cond
	}
	argIdx = len(args) + 1

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		return fragments.LeaveListView{}, err
	}
	pg := newPaging(action, vals, total)
	sql := `SELECT l.id, COALESCE(u.name, 'User #' || l.applied_by_id::text),
		CASE WHEN l.start_date = l.end_date THEN to_char(l.start_date, 'YYYY-MM-DD')
		     ELSE to_char(l.start_date, 'YYYY-MM-DD') || ' – ' || to_char(l.end_date, 'YYYY-MM-DD') END,
		l.leave_type,
		initcap(l.status) AS status` + from +
		fmt.Sprintf(` ORDER BY l.start_date DESC, l.id DESC LIMIT $%d OFFSET $%d`, argIdx, argIdx+1)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return fragments.LeaveListView{}, err
	}
	defer rs.Close()
	var rows []fragments.LeaveRow
	for rs.Next() {
		var id int64
		var uname, d, lt, st string
		if err := rs.Scan(&id, &uname, &d, &lt, &st); err != nil {
			return fragments.LeaveListView{}, err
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
		return fragments.LeaveListView{}, err
	}

	return fragments.LeaveListView{
		Title:      title,
		StorageKey: "hr-leaves-" + mode,
		EmptyText:  emptyText,
		Rows:       rows,
		Query:      q,
		Schema:     search.Schema,
		Error:      search.Error,
		Action:     action,
		Page:       pg.Page,
		Pages:      pg.Pages,
		PageSize:   pg.PageSize,
		PrevHref:   pg.PrevHref,
		NextHref:   pg.NextHref,
	}, nil
}

func userPickerPath(app *core.App, forID string) string {
	if app == nil {
		return ""
	}
	p, err := httplib.Path(app, "users", "select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", forID)
}

func loadUserDisplayLabel(ctx context.Context, pool *pgxpool.Pool, uid int64) string {
	if pool == nil || uid <= 0 {
		return ""
	}
	var label string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(name,''), email, 'User #' || id::text) FROM users.users WHERE id = $1`, uid).Scan(&label); err != nil {
		return fmt.Sprintf("User #%d", uid)
	}
	return label
}

func formatLeaveTypeDescription(lt LeaveType, balances map[string]float64) string {
	if lt.AllowNegativeBalance {
		return "Unlimited"
	}
	return fmt.Sprintf("%s available", formatDays(balances[lt.Code]))
}

func leaveTypeOptionsFromTypes(types []LeaveType, balances map[string]float64) []fragments.LeaveTypeOption {
	out := make([]fragments.LeaveTypeOption, 0, len(types))
	for _, lt := range types {
		out = append(out, fragments.LeaveTypeOption{
			Code:        lt.Code,
			Label:       lt.Name,
			Description: formatLeaveTypeDescription(lt, balances),
		})
	}
	return out
}

// resolveLeaveTargetUser returns the applicant user ID for a create, edit, or
// eligible-types request. Only superusers read applied_by_id via getParam; for
// every other actor, getParam is never called and fallbackUID is returned.
func resolveLeaveTargetUser(isSuper bool, fallbackUID int64, getParam func(string) string) (int64, string, error) {
	if !isSuper {
		return fallbackUID, strconv.FormatInt(fallbackUID, 10), nil
	}
	uidStr := strings.TrimSpace(getParam("applied_by_id"))
	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid <= 0 {
		return 0, uidStr, errors.New("user is required")
	}
	return uid, uidStr, nil
}

func buildLeaveFormView(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	isSuper bool,
	title, action, deleteHref string,
	targetUID int64,
	userIDStr, startStr, endStr, dayPart, ltCode, reason, errMsg string,
) fragments.LeaveFormView {
	types, balances, workingDays, _ := computeEligibleLeaveTypes(ctx, app, pool, targetUID, startStr, endStr, dayPart)
	workingDaysStr := ""
	if targetUID > 0 && strings.TrimSpace(startStr) != "" {
		workingDaysStr = formatDays(workingDays)
	}
	v := fragments.LeaveFormView{
		Title:             title,
		Action:            action,
		DeleteHref:        deleteHref,
		CanSelectUser:     isSuper,
		UserID:            userIDStr,
		UserDisplay:       loadUserDisplayLabel(ctx, pool, targetUID),
		StartDate:         startStr,
		EndDate:           endStr,
		DayPart:           dayPart,
		WorkingDays:       workingDaysStr,
		LeaveType:         ltCode,
		Reason:            reason,
		LeaveTypes:        leaveTypeOptionsFromTypes(types, balances),
		EligibleTypesHref: path(app, "eligible_types", 0),
		Error:             errMsg,
	}
	if isSuper {
		v.UserHref = userPickerPath(app, "applied_by_id")
	}
	return v
}

func eligibleTypes(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	targetUID, _, _ := resolveLeaveTargetUser(isSuper, actorID, r.URL.Query().Get)
	startStr := strings.TrimSpace(r.URL.Query().Get("start_date"))
	endStr := strings.TrimSpace(r.URL.Query().Get("end_date"))
	dayPart := strings.TrimSpace(r.URL.Query().Get("day_part"))

	types, balances, workingDays, err := computeEligibleLeaveTypes(r.Context(), app, pool, targetUID, startStr, endStr, dayPart)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(struct {
		WorkingDays float64                     `json:"working_days"`
		Options     []fragments.LeaveTypeOption `json:"options"`
	}{
		WorkingDays: workingDays,
		Options:     leaveTypeOptionsFromTypes(types, balances),
	})
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	actorID, isSuper := actorInfo(app, r)
	defaultUID := ""
	if actorID > 0 {
		defaultUID = strconv.FormatInt(actorID, 10)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New leave application",
		Modal: true,
		Main: fragments.LeaveForm(buildLeaveFormView(
			r.Context(), app, pool, isSuper,
			"New leave application", path(app, "create_submit", 0), "",
			actorID, defaultUID, "", "", DayPartFull, "", "", "",
		)),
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
	actorID, isSuper := actorInfo(app, r)
	uid, uidStr, uidErr := resolveLeaveTargetUser(isSuper, actorID, r.PostForm.Get)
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
			Main: fragments.LeaveForm(buildLeaveFormView(
				r.Context(), app, pool, isSuper,
				"New leave application", path(app, "create_submit", 0), "",
				uid, uidStr, startStr, endStr, dayPart, ltCode, reason, msg,
			)),
		})
	}

	if uidErr != nil || uid <= 0 {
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
	if msg, verr := validateLeaveEligibility(r.Context(), app, pool, uid, lt, workingDays); verr != nil {
		renderErr(verr.Error())
		return
	} else if msg != "" {
		renderErr(msg)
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

	paidLabel := "Paid"
	if lt, ok := GetLeaveType(ltCode); ok && !lt.IsPaid {
		paidLabel = "Unpaid (LWP)"
	}
	v := fragments.LeaveDetailView{
		Title:           "Leave #" + strconv.FormatInt(id, 10),
		UserName:        uname,
		Date:            d,
		WorkingDays:     formatDays(workingDays),
		DayPart:         dayPart,
		LeaveType:       LeaveTypeName(ltCode),
		PaidLabel:       paidLabel,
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
		Main: fragments.LeaveForm(buildLeaveFormView(
			r.Context(), app, pool, isSuper,
			"Edit leave application", path(app, "edit_submit", id), path(app, "delete", id),
			uid, strconv.FormatInt(uid, 10), sd, ed, dayPart, ltCode, reason, "",
		)),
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
	uid, uidStr, uidErr := resolveLeaveTargetUser(isSuper, existingUID, r.PostForm.Get)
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
			Main: fragments.LeaveForm(buildLeaveFormView(
				r.Context(), app, pool, isSuper,
				"Edit leave application", path(app, "edit_submit", id), path(app, "delete", id),
				uid, uidStr, startStr, endStr, dayPart, ltCode, reason, msg,
			)),
		})
	}

	if uidErr != nil || uid <= 0 {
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
	if msg, verr := validateLeaveEligibility(r.Context(), app, pool, uid, lt, workingDays); verr != nil {
		renderErr(verr.Error())
		return
	} else if msg != "" {
		renderErr(msg)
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
	http.Redirect(w, r, path(app, "leaves", 0), http.StatusSeeOther)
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
	return "leaves"
}

func path(app *core.App, name string, id int64, extra ...string) string {
	args := append([]string{}, extra...)
	if id > 0 {
		args = append([]string{strconv.FormatInt(id, 10)}, args...)
	}
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}

func loadEmployeeForAllocations(ctx context.Context, app *core.App, pool *pgxpool.Pool, empID int64) (hr.Employee, bool, error) {
	if app != nil {
		if getEmp, ok := app.GetItem[hr.GetEmployeeFunc]("hr", "services", "get_employee"); ok && getEmp != nil {
			return getEmp(ctx, empID)
		}
	}
	var e hr.Employee
	err := pool.QueryRow(ctx, `
		SELECT e.id, e.user_id, e.probation_end_date, COALESCE(u.name, ''), u.email
		FROM hr.hr_employees e
		LEFT JOIN users.users u ON u.id = e.user_id
		WHERE e.id = $1`, empID).Scan(&e.ID, &e.UserID, &e.ProbationEndDate, &e.User.Name, &e.User.Email)
	if err != nil {
		return hr.Employee{}, false, nil
	}
	return e, true, nil
}

func actorCanMutateLeaves(app *core.App, r *http.Request) bool {
	actor, ok := hr.CurrentActor(app, r.Context())
	if !ok {
		return false
	}
	return actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role)
}

func formatProbationStatus(probEnd *time.Time, now time.Time, loc *time.Location) string {
	if probEnd == nil {
		return "Not set (privilege leave disallowed)"
	}
	dateStr := probEnd.Format("2006-01-02")
	if IsPrivilegeLeaveEligible(probEnd, now, loc) {
		return fmt.Sprintf("Completed on %s (privilege leave available)", dateStr)
	}
	return fmt.Sprintf("In probation until %s (privilege leave unavailable)", dateStr)
}

func buildAllocationItemViews(globalPrefs map[string]*hr.LeaveCalcPreference, overrides map[string]EmployeeLeaveAllocation) []fragments.LeaveAllocationItemView {
	var items []fragments.LeaveAllocationItemView
	for _, lt := range AllocatableLeaveTypes() {
		gp := globalPrefs[lt.Code]
		var ov *EmployeeLeaveAllocation
		if found, ok := overrides[lt.Code]; ok {
			cp := found
			ov = &cp
		}
		eff := ResolveEffectiveAccrualConfig(lt, gp, ov)

		defaultEnabled := "Enabled"
		if !lt.IsActive {
			defaultEnabled = "Disabled"
		}
		defaultAmount := "0"
		defaultSchedule := lt.ScheduleKind
		defaultMonth := "1"
		defaultDay := lt.ScheduleDay
		defaultConsec := strconv.FormatInt(lt.ConsecutiveRequired, 10)
		if gp != nil {
			defaultAmount = strconv.FormatInt(gp.LeaveAllocated, 10)
			if strings.TrimSpace(gp.ScheduleKind) != "" {
				defaultSchedule = strings.TrimSpace(gp.ScheduleKind)
			}
			if gp.Month != nil {
				defaultMonth = strconv.Itoa(*gp.Month)
			}
			if strings.TrimSpace(gp.DaySpec) != "" {
				defaultDay = strings.TrimSpace(gp.DaySpec)
			}
			defaultConsec = strconv.FormatInt(gp.ConsecutiveRequired, 10)
		}

		item := fragments.LeaveAllocationItemView{
			Code:                lt.Code,
			Name:                lt.Name,
			AccrualMode:         lt.AccrualMode,
			DefaultEnabled:      defaultEnabled,
			DefaultAmount:       defaultAmount,
			DefaultScheduleKind: defaultSchedule,
			DefaultMonth:        defaultMonth,
			DefaultDay:          defaultDay,
			DefaultConsecutive:  defaultConsec,
			EffectiveSummary:    formatEffectiveSummary(eff),
		}
		if ov != nil {
			if ov.Enabled != nil {
				if *ov.Enabled {
					item.Enabled = "true"
				} else {
					item.Enabled = "false"
				}
			}
			if ov.AccrualAmount != nil {
				item.AccrualAmount = formatDays(*ov.AccrualAmount)
			}
			if ov.ScheduleKind != nil {
				item.ScheduleKind = *ov.ScheduleKind
			}
			if ov.ScheduleMonth != nil {
				item.ScheduleMonth = strconv.Itoa(*ov.ScheduleMonth)
			}
			if ov.ScheduleDay != nil {
				item.ScheduleDay = *ov.ScheduleDay
			}
			if ov.ConsecutiveRequired != nil {
				item.ConsecutiveRequired = strconv.FormatInt(*ov.ConsecutiveRequired, 10)
			}
			if ov.MaxBalance != nil {
				item.MaxBalance = formatDays(*ov.MaxBalance)
			}
		}
		items = append(items, item)
	}
	return items
}

func formatEffectiveSummary(eff EffectiveAccrualConfig) string {
	if !eff.Enabled || eff.AccrualAmount <= 0 {
		return "Disabled (0)"
	}
	capStr := ""
	if eff.MaxBalance != nil {
		capStr = fmt.Sprintf(", max %s", formatDays(*eff.MaxBalance))
	}
	if eff.LeaveType.AccrualMode == AccrualAttendanceStreak {
		return fmt.Sprintf("%s per %d consecutive working days%s", formatDays(eff.AccrualAmount), eff.ConsecutiveRequired, capStr)
	}
	if eff.ScheduleKind == hr.ScheduleYearly {
		m := 1
		if eff.ScheduleMonth != nil {
			m = *eff.ScheduleMonth
		}
		return fmt.Sprintf("%s/yr (%s/mo, month %d, day %s)%s", formatDays(eff.AccrualAmount), formatDays(MonthlyAccrualRate(eff)), m, eff.ScheduleDay, capStr)
	}
	return fmt.Sprintf("%s monthly (day %s)%s", formatDays(eff.AccrualAmount), eff.ScheduleDay, capStr)
}

func renderEmployeeAllocationsPage(
	app *core.App,
	w http.ResponseWriter,
	r *http.Request,
	status int,
	emp hr.Employee,
	items []fragments.LeaveAllocationItemView,
	balances []LeaveBalanceSummary,
	errMsg string,
	notice string,
) {
	ctx := r.Context()
	pool, _ := poolOf(app)
	empName := emp.DisplayName()
	if empName == "" {
		empName = fmt.Sprintf("Employee #%d", emp.ID)
	}
	loc := employeeLocation(ctx, app, pool, emp.UserID)
	var balRows []fragments.LeaveBalanceRowView
	for _, b := range balances {
		pay := "Paid"
		if !b.IsPaid {
			pay = "Unpaid (LWP)"
		}
		balRows = append(balRows, fragments.LeaveBalanceRowView{
			Name:    b.Name,
			PayType: pay,
			Earned:  formatDays(b.Earned),
			Used:    formatDays(b.Used),
			Balance: formatDays(b.Balance),
		})
	}
	canMutate := actorCanMutateLeaves(app, r)
	renderPage(app, w, r, status, fragments.Page{
		Title:   empName + " - Leave Allocation",
		Sidebar: hr.EmployeeMenu(app, ctx, emp.ID, emp.DisplayName(), "leave_allocations"),
		Main: fragments.EmployeeLeaveAllocations(fragments.EmployeeLeaveAllocationsView{
			Title:           "Leave Allocation",
			EmployeeName:    empName,
			ProbationStatus: formatProbationStatus(emp.ProbationEndDate, time.Now(), loc),
			Action:          path(app, "employee_allocations_submit", emp.ID),
			RunAction:       path(app, "employee_allocations_run", emp.ID),
			CanMutate:       canMutate,
			Notice:          notice,
			Error:           errMsg,
			Balances:        balRows,
			Items:           items,
		}),
	})
}

func employeeAllocationsForm(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	emp, found, err := loadEmployeeForAllocations(ctx, app, pool, empID)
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
	if !actor.Superuser {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	globalPrefs := loadGlobalLeavePrefsByCode(ctx, pool)
	overrides, err := LoadEmployeeLeaveAllocations(ctx, pool, emp.UserID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	balances, _ := LoadLeaveBalances(ctx, pool, emp.UserID)
	notice := ""
	if strings.TrimSpace(r.URL.Query().Get("ran")) == "1" {
		notice = "Leave accrual evaluation completed."
	} else if strings.TrimSpace(r.URL.Query().Get("saved")) == "1" {
		notice = "Leave allocation overrides saved."
	}
	renderEmployeeAllocationsPage(app, w, r, http.StatusOK, emp, buildAllocationItemViews(globalPrefs, overrides), balances, "", notice)
}

func parseAllocationFormItem(prefix string, userID int64, lt LeaveType, gp *hr.LeaveCalcPreference, form func(string) string) (EmployeeLeaveAllocation, fragments.LeaveAllocationItemView, error) {
	rawEnabled := strings.TrimSpace(form(prefix + "_enabled"))
	rawAmount := strings.TrimSpace(form(prefix + "_accrual_amount"))
	rawKind := strings.TrimSpace(form(prefix + "_schedule_kind"))
	rawMonth := strings.TrimSpace(form(prefix + "_schedule_month"))
	rawDay := strings.TrimSpace(form(prefix + "_schedule_day"))
	rawConsec := strings.TrimSpace(form(prefix + "_consecutive_required"))
	rawMax := strings.TrimSpace(form(prefix + "_max_balance"))

	view := fragments.LeaveAllocationItemView{
		Code:                lt.Code,
		Name:                lt.Name,
		AccrualMode:         lt.AccrualMode,
		Enabled:             rawEnabled,
		AccrualAmount:       rawAmount,
		ScheduleKind:        rawKind,
		ScheduleMonth:       rawMonth,
		ScheduleDay:         rawDay,
		ConsecutiveRequired: rawConsec,
		MaxBalance:          rawMax,
	}
	alloc := EmployeeLeaveAllocation{UserID: userID, LeaveType: lt.Code}
	switch rawEnabled {
	case "":
	case "true":
		b := true
		alloc.Enabled = &b
	case "false":
		b := false
		alloc.Enabled = &b
	default:
		return alloc, view, fmt.Errorf("%s: invalid enabled value", lt.Name)
	}
	if rawAmount != "" {
		v, err := strconv.ParseFloat(rawAmount, 64)
		if err != nil || v < 0 {
			return alloc, view, fmt.Errorf("%s: accrual amount must be a non-negative number", lt.Name)
		}
		alloc.AccrualAmount = &v
	}
	if rawKind != "" {
		if _, err := hr.ParseScheduleKind(rawKind); err != nil {
			return alloc, view, fmt.Errorf("%s: %s", lt.Name, err.Error())
		}
		alloc.ScheduleKind = &rawKind
	}
	if rawMonth != "" {
		m, err := hr.ParseMonth(rawMonth)
		if err != nil {
			return alloc, view, fmt.Errorf("%s: %s", lt.Name, err.Error())
		}
		mi := int(m)
		alloc.ScheduleMonth = &mi
	}
	if rawDay != "" {
		if _, err := hr.ParseDaySpec(rawDay); err != nil {
			return alloc, view, fmt.Errorf("%s: %s", lt.Name, err.Error())
		}
		alloc.ScheduleDay = &rawDay
	}
	if rawConsec != "" {
		c, err := strconv.ParseInt(rawConsec, 10, 64)
		if err != nil || c < 0 {
			return alloc, view, fmt.Errorf("%s: consecutive days must be a non-negative integer", lt.Name)
		}
		alloc.ConsecutiveRequired = &c
	}
	if rawMax != "" {
		mb, err := strconv.ParseFloat(rawMax, 64)
		if err != nil || mb < 0 {
			return alloc, view, fmt.Errorf("%s: max balance must be a non-negative number", lt.Name)
		}
		alloc.MaxBalance = &mb
	}

	// Validate combined effective schedule if any schedule field is overridden.
	if alloc.ScheduleKind != nil || alloc.ScheduleMonth != nil || alloc.ScheduleDay != nil {
		eff := ResolveEffectiveAccrualConfig(lt, gp, &alloc)
		m := 1
		if eff.ScheduleMonth != nil {
			m = *eff.ScheduleMonth
		}
		if _, err := hr.ScheduleFromRow(eff.ScheduleKind, &m, eff.ScheduleDay); err != nil {
			return alloc, view, fmt.Errorf("%s: %s", lt.Name, err.Error())
		}
	}
	return alloc, view, nil
}

func employeeAllocationsSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	emp, found, err := loadEmployeeForAllocations(ctx, app, pool, empID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}

	globalPrefs := loadGlobalLeavePrefsByCode(ctx, pool)
	var parsed []EmployeeLeaveAllocation
	var items []fragments.LeaveAllocationItemView
	var parseErr error
	for _, lt := range AllocatableLeaveTypes() {
		a, v, err := parseAllocationFormItem(lt.Code, emp.UserID, lt, globalPrefs[lt.Code], r.PostForm.Get)
		defaults := buildAllocationItemViews(globalPrefs, map[string]EmployeeLeaveAllocation{lt.Code: a})
		if len(defaults) > 0 {
			for _, d := range defaults {
				if d.Code == lt.Code {
					v.DefaultEnabled = d.DefaultEnabled
					v.DefaultAmount = d.DefaultAmount
					v.DefaultScheduleKind = d.DefaultScheduleKind
					v.DefaultMonth = d.DefaultMonth
					v.DefaultDay = d.DefaultDay
					v.DefaultConsecutive = d.DefaultConsecutive
					v.EffectiveSummary = d.EffectiveSummary
				}
			}
		}
		items = append(items, v)
		if err != nil && parseErr == nil {
			parseErr = err
		}
		parsed = append(parsed, a)
	}
	if parseErr != nil {
		balances, _ := LoadLeaveBalances(ctx, pool, emp.UserID)
		renderEmployeeAllocationsPage(app, w, r, http.StatusUnprocessableEntity, emp, items, balances, parseErr.Error(), "")
		return
	}
	for _, a := range parsed {
		if err := SaveEmployeeLeaveAllocation(ctx, pool, a); err != nil {
			balances, _ := LoadLeaveBalances(ctx, pool, emp.UserID)
			renderEmployeeAllocationsPage(app, w, r, http.StatusUnprocessableEntity, emp, items, balances, err.Error(), "")
			return
		}
	}
	http.Redirect(w, r, path(app, "employee_allocations", emp.ID)+"?saved=1", http.StatusSeeOther)
}

func employeeAllocationsRun(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	emp, found, err := loadEmployeeForAllocations(ctx, app, pool, empID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	if err := EvaluateAccruals(ctx, app, pool, time.Now().UTC()); err != nil {
		globalPrefs := loadGlobalLeavePrefsByCode(ctx, pool)
		overrides, _ := LoadEmployeeLeaveAllocations(ctx, pool, emp.UserID)
		balances, _ := LoadLeaveBalances(ctx, pool, emp.UserID)
		renderEmployeeAllocationsPage(app, w, r, http.StatusInternalServerError, emp, buildAllocationItemViews(globalPrefs, overrides), balances, err.Error(), "")
		return
	}
	http.Redirect(w, r, path(app, "employee_allocations", emp.ID)+"?ran=1", http.StatusSeeOther)
}

func leaveJournalSearchModel() *pgdb.Model {
	return &pgdb.Model{
		Schema:             "hr_leaves",
		Table:              "hr_leave_journal",
		DefaultSearchField: "note",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[int64]{Column: "user_id", Required: true},
			&pgdb.Field[string]{Column: "leave_type", Required: true},
			&pgdb.Field[*int64]{Column: "application_id"},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[float64]{Column: "amount", Required: true},
			&pgdb.Field[string]{Column: "note", Required: true},
		},
	}
}

func formatSignedDays(v float64) string {
	if v > 1e-9 {
		return "+" + formatDays(v)
	}
	if v < -1e-9 {
		return "-" + formatDays(-v)
	}
	return "0"
}

func employeeJournal(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	emp, found, err := loadEmployeeForAllocations(ctx, app, pool, empID)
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
	if !actor.Superuser {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	uid := emp.UserID
	renderLeaveJournal(app, w, r, "Leave Journal", "hr-employee-leave-journal", path(app, "employee_journal", emp.ID), &emp, &uid)
}

func buildLeaveJournalView(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	r *http.Request,
	title, storageKey, action string,
	emp *hr.Employee,
	scopeUserID *int64,
	vals url.Values,
) (fragments.LeaveJournalListView, error) {
	q := trimQ(vals)

	from := `
		FROM hr_leaves.hr_leave_journal j
		LEFT JOIN users.users u ON u.id = j.user_id
		WHERE 1=1`
	var args []any
	if scopeUserID != nil {
		args = append(args, *scopeUserID)
		from += fmt.Sprintf(` AND j.user_id = $%d`, len(args))
	}

	search, err := hr.NewListSearch(ctx, pool, leaveJournalSearchModel(), q)
	if err != nil {
		return fragments.LeaveJournalListView{}, err
	}
	cond, args := search.Condition("j", args, func(n int) string {
		if emp != nil {
			return ""
		}
		return fmt.Sprintf("LOWER(COALESCE(u.name, '')) LIKE $%d", n)
	})
	if cond != "" {
		from += " AND " + cond
	}
	argIdx := len(args) + 1

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		return fragments.LeaveJournalListView{}, err
	}
	pg := newPaging(action, vals, total)
	sql := `SELECT j.id, j.datetime, COALESCE(u.name, 'User #' || j.user_id::text), j.leave_type, j.amount::double precision, COALESCE(j.note, ''), j.application_id` +
		from +
		fmt.Sprintf(` ORDER BY j.datetime DESC, j.id DESC LIMIT $%d OFFSET $%d`, argIdx, argIdx+1)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return fragments.LeaveJournalListView{}, err
	}
	defer rs.Close()

	locUserID := int64(0)
	if emp != nil {
		locUserID = emp.UserID
	}
	loc := employeeLocation(ctx, app, pool, locUserID)
	canMutate := actorCanMutateLeaves(app, r)

	nextAction := action
	if emp == nil {
		if lp := path(app, "leaves", 0); lp != "" {
			nextAction = lp
		}
	}

	var rows []fragments.LeaveJournalRow
	for rs.Next() {
		var id int64
		var dt time.Time
		var uname, lt, note string
		var amt float64
		var appID *int64
		if err := rs.Scan(&id, &dt, &uname, &lt, &amt, &note, &appID); err != nil {
			return fragments.LeaveJournalListView{}, err
		}
		row := fragments.LeaveJournalRow{
			ID:              id,
			DateTime:        dt.In(loc).Format("2006-01-02 15:04"),
			UserName:        uname,
			LeaveType:       LeaveTypeName(lt),
			Amount:          formatSignedDays(amt),
			Note:            note,
			ApplicationText: "-",
		}
		if appID != nil && *appID > 0 {
			row.ApplicationText = "#" + strconv.FormatInt(*appID, 10)
			row.Href = path(app, "detail", *appID)
		}
		if canMutate {
			row.EditHref = webcomponents.AppendQuery(path(app, "journal_edit", id), "next", nextAction)
			row.DeleteHref = webcomponents.AppendQuery(path(app, "journal_delete", id), "next", nextAction)
		}
		rows = append(rows, row)
	}
	if err := rs.Err(); err != nil {
		return fragments.LeaveJournalListView{}, err
	}

	notice := ""
	if strings.TrimSpace(vals.Get("recalculated")) == "1" {
		notice = "Leave journal recalculated."
	}
	recalcAction := ""
	if canMutate {
		if emp != nil {
			recalcAction = path(app, "employee_journal_recalculate", emp.ID)
		} else {
			recalcAction = path(app, "journal_recalculate", 0)
		}
	}

	return fragments.LeaveJournalListView{
		Title:             title,
		StorageKey:        storageKey,
		ShowUser:          emp == nil,
		CanMutate:         canMutate,
		RecalculateAction: recalcAction,
		Notice:            notice,
		Rows:              rows,
		Query:             q,
		Schema:            search.Schema,
		Error:             search.Error,
		Action:            action,
		Page:              pg.Page,
		Pages:             pg.Pages,
		PageSize:          pg.PageSize,
		PrevHref:          pg.PrevHref,
		NextHref:          pg.NextHref,
	}, nil
}

func renderLeaveJournal(
	app *core.App,
	w http.ResponseWriter,
	r *http.Request,
	title, storageKey, action string,
	emp *hr.Employee,
	scopeUserID *int64,
) {
	ctx := r.Context()
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	view, err := buildLeaveJournalView(ctx, app, pool, r, title, storageKey, action, emp, scopeUserID, requestValues(r))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	page := fragments.Page{
		Title: title,
		Main:  fragments.LeaveJournalList(view),
	}
	if emp != nil {
		empName := emp.DisplayName()
		if empName == "" {
			empName = fmt.Sprintf("Employee #%d", emp.ID)
		}
		view.EmployeeName = empName
		page.Title = empName + " - Leave Journal"
		page.Sidebar = hr.EmployeeMenu(app, ctx, emp.ID, emp.DisplayName(), "leave_journal")
		page.Main = fragments.LeaveJournalList(view)
	}
	renderPage(app, w, r, http.StatusOK, page)
}

func safeJournalRedirect(app *core.App, raw string) string {
	s := strings.TrimSpace(raw)
	if (s == "/dashboard/hr/leaves" || strings.HasPrefix(s, "/dashboard/hr/leaves/") || strings.HasPrefix(s, "/dashboard/hr/leaves?")) && !strings.HasPrefix(s, "//") {
		return s
	}
	if app != nil {
		if p := path(app, "leaves", 0); p != "" {
			return p
		}
	}
	return "/dashboard/hr/leaves"
}

func journalLeaveTypeOptions() []fragments.LeaveTypeOption {
	out := make([]fragments.LeaveTypeOption, 0, len(LeaveTypes))
	for _, lt := range LeaveTypes {
		if !lt.IsActive {
			continue
		}
		out = append(out, fragments.LeaveTypeOption{Code: lt.Code, Label: lt.Name})
	}
	return out
}

func parseJournalAmount(raw string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errors.New("amount must be a valid number")
	}
	if v < -9999.99 || v > 9999.99 {
		return 0, errors.New("amount must be between -9999.99 and 9999.99")
	}
	return roundTo2(v), nil
}

type journalEntryRow struct {
	ID        int64
	UserID    int64
	UserName  string
	LeaveType string
	DateTime  time.Time
	Amount    float64
	Note      string
}

func loadJournalEntry(ctx context.Context, pool *pgxpool.Pool, id int64) (journalEntryRow, bool, error) {
	var e journalEntryRow
	err := pool.QueryRow(ctx, `
		SELECT j.id, j.user_id, COALESCE(u.name, 'User #' || j.user_id::text), j.leave_type, j.datetime, j.amount::double precision, COALESCE(j.note, '')
		FROM hr_leaves.hr_leave_journal j
		LEFT JOIN users.users u ON u.id = j.user_id
		WHERE j.id = $1`, id).Scan(&e.ID, &e.UserID, &e.UserName, &e.LeaveType, &e.DateTime, &e.Amount, &e.Note)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return journalEntryRow{}, false, nil
		}
		return journalEntryRow{}, false, err
	}
	return e, true, nil
}

func journalEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	entry, found, err := loadJournalEntry(r.Context(), pool, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	next := safeJournalRedirect(app, r.URL.Query().Get("next"))
	loc := employeeLocation(r.Context(), app, pool, entry.UserID)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit journal entry",
		Modal: true,
		Main: fragments.LeaveJournalEditForm(fragments.LeaveJournalEditView{
			Title:       "Edit journal entry #" + strconv.FormatInt(id, 10),
			Action:      path(app, "journal_edit_submit", id),
			DeleteHref:  webcomponents.AppendQuery(path(app, "journal_delete", id), "next", next),
			Next:        next,
			UserDisplay: entry.UserName,
			DateTime:    entry.DateTime.In(loc).Format("2006-01-02 15:04"),
			LeaveType:   entry.LeaveType,
			Amount:      formatDays(entry.Amount),
			Note:        entry.Note,
			LeaveTypes:  journalLeaveTypeOptions(),
		}),
	})
}

func journalEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	entry, found, err := loadJournalEntry(r.Context(), pool, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	next := safeJournalRedirect(app, r.PostForm.Get("next"))
	ltCode := strings.TrimSpace(r.PostForm.Get("leave_type"))
	amtRaw := strings.TrimSpace(r.PostForm.Get("amount"))
	note := strings.TrimSpace(r.PostForm.Get("note"))
	loc := employeeLocation(r.Context(), app, pool, entry.UserID)

	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit journal entry",
			Main: fragments.LeaveJournalEditForm(fragments.LeaveJournalEditView{
				Title:       "Edit journal entry #" + strconv.FormatInt(id, 10),
				Action:      path(app, "journal_edit_submit", id),
				DeleteHref:  webcomponents.AppendQuery(path(app, "journal_delete", id), "next", next),
				Next:        next,
				UserDisplay: entry.UserName,
				DateTime:    entry.DateTime.In(loc).Format("2006-01-02 15:04"),
				LeaveType:   ltCode,
				Amount:      amtRaw,
				Note:        note,
				LeaveTypes:  journalLeaveTypeOptions(),
				Error:       msg,
			}),
		})
	}

	lt, ok := GetLeaveType(ltCode)
	if !ok || !lt.IsActive {
		renderErr("invalid leave type")
		return
	}
	amt, err := parseJournalAmount(amtRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if _, err := pool.Exec(r.Context(),
		`UPDATE hr_leaves.hr_leave_journal SET leave_type = $2, amount = $3, note = $4 WHERE id = $1`,
		id, lt.Code, amt, note); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func journalDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	entry, found, err := loadJournalEntry(r.Context(), pool, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	next := safeJournalRedirect(app, r.URL.Query().Get("next"))
	msg := fmt.Sprintf("Delete journal entry #%d (%s %s for %s)? This immediately affects their leave balance.",
		entry.ID, LeaveTypeName(entry.LeaveType), formatSignedDays(entry.Amount), entry.UserName)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Delete journal entry",
		Modal: true,
		Main:  fragments.ConfirmAction("Delete journal entry", webcomponents.AppendQuery(path(app, "journal_delete_submit", id), "next", next), msg, "Delete", ""),
	})
}

func journalDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	next := safeJournalRedirect(app, r.URL.Query().Get("next"))
	if _, err := pool.Exec(r.Context(), `DELETE FROM hr_leaves.hr_leave_journal WHERE id = $1`, id); err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Delete journal entry",
			Main:  fragments.ConfirmAction("Delete journal entry", webcomponents.AppendQuery(path(app, "journal_delete_submit", id), "next", next), "Delete this leave journal entry?", "Delete", err.Error()),
		})
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func journalRecalculate(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := RecalculateLeaveJournal(r.Context(), app, pool, nil, time.Now().UTC()); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, path(app, "leaves", 0)+"?recalculated=1", http.StatusSeeOther)
}

func employeeJournalRecalculate(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	emp, found, err := loadEmployeeForAllocations(ctx, app, pool, empID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	uid := emp.UserID
	if err := RecalculateLeaveJournal(ctx, app, pool, &uid, time.Now().UTC()); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, path(app, "employee_journal", emp.ID)+"?recalculated=1", http.StatusSeeOther)
}
