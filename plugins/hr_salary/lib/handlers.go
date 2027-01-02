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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_salary/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const routeOwner = Namespace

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
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	if page.Menu == "" {
		page.Menu = "salary"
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

func parseEmployeeID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func formatNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatMoney(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func formatTimestamp(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

func actorCanMutate(app *core.App, r *http.Request) bool {
	actor, ok := hr.CurrentActor(app, r.Context())
	if !ok {
		return false
	}
	return actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role)
}

func loadEmployeeMeta(ctx context.Context, pool *pgxpool.Pool, empID int64) (code, name, gender string, found bool, err error) {
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(e.employee_code, ''), COALESCE(u.name, ''), COALESCE(e.gender, '')
		FROM hr.hr_employees e
		LEFT JOIN users.users u ON u.id = e.user_id
		WHERE e.id = $1`, empID).Scan(&code, &name, &gender)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", false, err
	}
	return code, name, gender, true, nil
}

func salaryList(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	action := routePath(app, "list")
	_, total, err := listEmployeeSalaries(ctx, pool, q, 1, 0)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	pg := newPaging(action, vals, total)
	records, _, err := listEmployeeSalaries(ctx, pool, q, pg.PageSize, pg.Offset())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows := make([]fragments.SalaryListRow, 0, len(records))
	for _, rec := range records {
		rowCount := 0
		for _, sec := range rec.SalaryStructure {
			rowCount += len(sec.Rows)
		}
		ev := EvaluateBestEffort(SalaryInput{
			BasicSalary:     rec.BasicSalary,
			Gender:          rec.Gender,
			SalaryStructure: rec.SalaryStructure,
			HourlySalary:    rec.HourlySalary,
			DailySalary:     rec.DailySalary,
		})
		hourlyDisplay := "-"
		if ev.HourlySalarySet && ev.HourlySalaryError == "" {
			hourlyDisplay = formatMoney(ev.HourlySalary)
		}
		dailyDisplay := "-"
		if ev.DailySalarySet && ev.DailySalaryError == "" {
			dailyDisplay = formatMoney(ev.DailySalary)
		}
		name := strings.TrimSpace(rec.EmployeeName)
		if name == "" {
			name = fmt.Sprintf("Employee #%d", rec.EmployeeID)
		}
		rows = append(rows, fragments.SalaryListRow{
			EmployeeID:   rec.EmployeeID,
			EmployeeCode: rec.EmployeeCode,
			EmployeeName: name,
			BasicSalary:  formatMoney(rec.BasicSalary),
			SectionCount: len(rec.SalaryStructure),
			RowCount:     rowCount,
			HourlySalary: hourlyDisplay,
			DailySalary:  dailyDisplay,
			UpdatedAt:    formatTimestamp(rec.UpdatedAt),
			Href:         routePath(app, "employee_salary", strconv.FormatInt(rec.EmployeeID, 10)),
		})
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Salary",
		Menu:  "salary",
		Main: fragments.SalaryList(fragments.SalaryListView{
			Title:    "Salary Structures",
			Action:   action,
			Query:    q,
			Rows:     rows,
			Page:     pg.Page,
			Pages:    pg.Pages,
			PageSize: pg.PageSize,
			PrevHref: pg.PrevHref,
			NextHref: pg.NextHref,
		}),
	})
}

func employeeSalaryDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	empID, ok := parseEmployeeID(r)
	if !ok {
		http.Redirect(w, r, routePath(app, "list"), http.StatusSeeOther)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rec, found, err := getEmployeeSalary(ctx, pool, empID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !found {
		code, name, gender, empFound, empErr := loadEmployeeMeta(ctx, pool, empID)
		if empErr != nil {
			http.Error(w, empErr.Error(), http.StatusInternalServerError)
			return
		}
		if !empFound {
			http.NotFound(w, r)
			return
		}
		rec = EmployeeSalary{
			EmployeeID:      empID,
			EmployeeCode:    code,
			EmployeeName:    name,
			Gender:          gender,
			SalaryStructure: []SalarySection{},
		}
	}
	ev := EvaluateBestEffort(SalaryInput{
		BasicSalary:     rec.BasicSalary,
		Gender:          rec.Gender,
		SalaryStructure: rec.SalaryStructure,
		HourlySalary:    rec.HourlySalary,
		DailySalary:     rec.DailySalary,
	})
	sections := make([]fragments.EvaluatedSectionView, 0, len(ev.Sections))
	for _, sec := range ev.Sections {
		evalRows := make([]fragments.EvaluatedRowView, 0, len(sec.Rows))
		for _, row := range sec.Rows {
			valStr := formatNum(row.Value)
			if row.Currency {
				valStr = formatMoney(row.Value)
			}
			evalRows = append(evalRows, fragments.EvaluatedRowView{
				Name:         row.Name,
				VariableName: row.VariableName,
				Expression:   row.Expression,
				Currency:     row.Currency,
				Value:        valStr,
				Error:        row.Error,
			})
		}
		sections = append(sections, fragments.EvaluatedSectionView{
			SectionName: sec.SectionName,
			Rows:        evalRows,
		})
	}
	genderDisplay := strings.TrimSpace(rec.Gender)
	if genderDisplay == "" {
		genderDisplay = "-"
	}
	displayName := strings.TrimSpace(rec.EmployeeName)
	if displayName == "" {
		displayName = fmt.Sprintf("Employee #%d", empID)
	}
	editHref := ""
	if actorCanMutate(app, r) {
		editHref = routePath(app, "employee_salary_edit", strconv.FormatInt(empID, 10))
	}
	hourlyExpr := strings.TrimSpace(rec.HourlySalary)
	if hourlyExpr == "" {
		hourlyExpr = "-"
	}
	dailyExpr := strings.TrimSpace(rec.DailySalary)
	if dailyExpr == "" {
		dailyExpr = "-"
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Salary: " + displayName,
		Sidebar: hr.EmployeeMenu(app, ctx, empID, displayName, "salary"),
		Main: fragments.EmployeeSalaryDetail(fragments.EmployeeSalaryDetailView{
			Title:        "Salary Structure",
			EmployeeName: displayName,
			EmployeeCode: rec.EmployeeCode,
			Gender:       genderDisplay,
			BasicSalary:  formatMoney(rec.BasicSalary),
			Sections:     sections,
			HourlySet:    ev.HourlySalarySet,
			HourlyExpr:   hourlyExpr,
			HourlyValue:  formatMoney(ev.HourlySalary),
			HourlyError:  ev.HourlySalaryError,
			DailySet:     ev.DailySalarySet,
			DailyExpr:    dailyExpr,
			DailyValue:   formatMoney(ev.DailySalary),
			DailyError:   ev.DailySalaryError,
			EditHref:     editHref,
			UpdatedAt:    formatTimestamp(rec.UpdatedAt),
		}),
	})
}

func employeeSalaryEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	empID, ok := parseEmployeeID(r)
	if !ok {
		http.Redirect(w, r, routePath(app, "list"), http.StatusSeeOther)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rec, found, err := getEmployeeSalary(ctx, pool, empID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !found {
		code, name, gender, empFound, empErr := loadEmployeeMeta(ctx, pool, empID)
		if empErr != nil {
			http.Error(w, empErr.Error(), http.StatusInternalServerError)
			return
		}
		if !empFound {
			http.NotFound(w, r)
			return
		}
		rec = EmployeeSalary{
			EmployeeID:      empID,
			EmployeeCode:    code,
			EmployeeName:    name,
			Gender:          gender,
			SalaryStructure: []SalarySection{},
		}
	}
	raw, _ := MarshalSalaryStructureJSON(rec.SalaryStructure)
	displayName := strings.TrimSpace(rec.EmployeeName)
	if displayName == "" {
		displayName = fmt.Sprintf("Employee #%d", empID)
	}
	genderDisplay := strings.TrimSpace(rec.Gender)
	if genderDisplay == "" {
		genderDisplay = "-"
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   "Edit Salary: " + displayName,
		Sidebar: hr.EmployeeMenu(app, ctx, empID, displayName, "salary"),
		Modal:   false,
		Main: fragments.EmployeeSalaryEditForm(fragments.EmployeeSalaryEditView{
			Title:         "Edit Salary Structure: " + displayName,
			Action:        routePath(app, "employee_salary_edit_submit", strconv.FormatInt(empID, 10)),
			CancelHref:    routePath(app, "employee_salary", strconv.FormatInt(empID, 10)),
			BasicSalary:   formatNum(rec.BasicSalary),
			Gender:        genderDisplay,
			StructureJSON: raw,
			HourlySalary:  rec.HourlySalary,
			DailySalary:   rec.DailySalary,
		}),
	})
}

func employeeSalaryEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	empID, ok := parseEmployeeID(r)
	if !ok {
		http.Redirect(w, r, routePath(app, "list"), http.StatusSeeOther)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, name, gender, empFound, empErr := loadEmployeeMeta(ctx, pool, empID)
	if empErr != nil {
		http.Error(w, empErr.Error(), http.StatusInternalServerError)
		return
	}
	if !empFound {
		http.NotFound(w, r)
		return
	}
	vals := requestValues(r)
	basicRaw := strings.TrimSpace(vals.Get("basic_salary"))
	structRaw := vals.Get("salary_structure")
	hourlyRaw := vals.Get("hourly_salary")
	dailyRaw := vals.Get("daily_salary")

	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = fmt.Sprintf("Employee #%d", empID)
	}
	genderDisplay := strings.TrimSpace(gender)
	if genderDisplay == "" {
		genderDisplay = "-"
	}
	renderErr := func(status int, msg string) {
		renderPage(app, w, r, status, fragments.Page{
			Title:   "Edit Salary: " + displayName,
			Sidebar: hr.EmployeeMenu(app, ctx, empID, displayName, "salary"),
			Main: fragments.EmployeeSalaryEditForm(fragments.EmployeeSalaryEditView{
				Title:         "Edit Salary Structure: " + displayName,
				Action:        routePath(app, "employee_salary_edit_submit", strconv.FormatInt(empID, 10)),
				CancelHref:    routePath(app, "employee_salary", strconv.FormatInt(empID, 10)),
				Error:         msg,
				BasicSalary:   basicRaw,
				Gender:        genderDisplay,
				StructureJSON: structRaw,
				HourlySalary:  hourlyRaw,
				DailySalary:   dailyRaw,
			}),
		})
	}

	var basic float64
	if basicRaw != "" {
		parsed, err := strconv.ParseFloat(basicRaw, 64)
		if err != nil {
			renderErr(http.StatusUnprocessableEntity, "basic_salary must be a valid number")
			return
		}
		basic = parsed
	}
	sections, err := ParseSalaryStructureJSON(structRaw)
	if err != nil {
		renderErr(http.StatusUnprocessableEntity, err.Error())
		return
	}
	if _, err := saveEmployeeSalary(ctx, pool, empID, SalaryInput{
		BasicSalary:     basic,
		Gender:          gender,
		SalaryStructure: sections,
		HourlySalary:    hourlyRaw,
		DailySalary:     dailyRaw,
	}); err != nil {
		var ve *hr.ValidationError
		if errors.As(err, &ve) {
			renderErr(http.StatusUnprocessableEntity, ve.Error())
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, routePath(app, "employee_salary", strconv.FormatInt(empID, 10)), http.StatusSeeOther)
}
