package lib

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func hrHome(app *core.App, w http.ResponseWriter, r *http.Request) {
	// redirect to the first sidebar link this role can see, else the launchpad
	for _, it := range SidebarItems(app) {
		if !itemShown(app, r.Context(), it) {
			continue
		}
		if href := itemHref(app, r.Context(), it); href != "" {
			seeOther(w, r, href)
			return
		}
	}
	seeOther(w, r, "/dashboard")
}

func peopleHub(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := currentActor(app, ctx)
	vals := requestValues(r)
	tab := first(vals, "tab")
	if tab != "ex_employees" {
		tab = "employees"
	}
	query := first(vals, "q")
	sort := first(vals, "sort")
	page := webcomponents.ParsePage(first(vals, "page"))
	pageSize := webcomponents.ParsePageSize(first(vals, "page_size"))

	pool, err := poolOf(app)
	if err != nil {
		serverError(w, err)
		return
	}

	var model *pgdb.Model
	var table string
	if tab == "ex_employees" {
		model = exEmployeeModel()
		table = "hr.hr_ex_employees"
	} else {
		model = employeeModel()
		table = "hr.hr_employees"
	}

	schema, _ := model.LuceneSchema()
	columns := columnNames(model)

	scope := peopleScope(actor)

	var total int64

	// build query manually with pgdb lucene + scope
	selectList := selectListFor(model, table)
	from := table
	if tab == "employees" {
		from = table +
			" LEFT JOIN users.users u ON u.id = " + table + ".user_id" +
			" LEFT JOIN bank_accounts.bank_accounts ba ON ba.id = " + table + ".bank_account_id" +
			" LEFT JOIN addresses.addresses pa ON pa.id = " + table + ".present_address_id" +
			" LEFT JOIN addresses.addresses pea ON pea.id = " + table + ".permanent_address_id"
	}
	base := "SELECT " + selectList + " FROM " + from + " WHERE " + scope
	var luceneArgs []any
	if query != "" {
		if pred, perr := model.EvaluateLucene(query); perr == nil && pred != nil {
			if sql, args, serr := combineWhere(model, table, from, scope, pred); serr == nil && sql != "" {
				base = sql
				luceneArgs = args
			}
		}
	}
	// total reflects scope + lucene filter (not pagination)
	countSQL := strings.Replace(base, "SELECT "+selectList, "SELECT count(*)", 1)
	_ = pool.QueryRow(ctx, countSQL, luceneArgs...).Scan(&total)

	order := peopleOrderClause(table, sort, columns)
	fullSQL := base + order + " LIMIT " + itoa(pageSize) + " OFFSET " + itoa((page-1)*pageSize)
	rs, err := pool.Query(ctx, fullSQL, luceneArgs...)
	var rowsOut [][]string
	var boolCells []map[string]bool
	var hrefs []string
	var editHrefs []string
	var deleteHrefs []string
	var rowValues []string
	var rowDisplays []string
	canMutate := tab == "employees" && actorAllowed(app, AllowEmployeeMutate, actor)
	loc := usersLib.Location(app, ctx)
	nameCol := -1
	for i, c := range columns {
		if c == "name" {
			nameCol = i
			break
		}
	}
	scheduleNames := map[int64]string{}
	if tab == "employees" {
		if srs, serr := pool.Query(ctx, `SELECT id, name FROM hr_holidays.hr_work_schedules`); serr == nil {
			for srs.Next() {
				var sid int64
				var sname string
				if err := srs.Scan(&sid, &sname); err == nil {
					scheduleNames[sid] = sname
				}
			}
			srs.Close()
		}
	}
	if err == nil {
		defer rs.Close()
		fd := rs.FieldDescriptions()
		_ = fd
		for rs.Next() {
			vals, _ := rs.Values()
			cells, rowBools := peopleRowCells(columns, vals, loc, scheduleNames)
			rowsOut = append(rowsOut, cells)
			boolCells = append(boolCells, rowBools)
			hrefs = append(hrefs, rowHrefFor(tab, app, vals))
			if len(cells) > 0 {
				rowValues = append(rowValues, cells[0])
				disp := cells[0]
				if nameCol >= 0 && nameCol < len(cells) && cells[nameCol] != "" {
					disp = cells[nameCol]
				}
				rowDisplays = append(rowDisplays, disp)
			}
			if canMutate {
				editHrefs = append(editHrefs, rowActionHrefFor(app, nameEmpEdit, vals))
				deleteHrefs = append(deleteHrefs, rowActionHrefFor(app, nameEmpDelete, vals))
			}
		}
	}

	var bulkActions []fragments.BulkActionItem
	if tab == "employees" {
		for _, act := range EmployeeBulkActions(app) {
			if act.Allowed != nil && !act.Allowed(app, ctx) {
				continue
			}
			href := ""
			if act.Href != nil {
				href = act.Href(app, ctx)
			}
			if href == "" {
				continue
			}
			bulkActions = append(bulkActions, fragments.BulkActionItem{
				Label:   act.Label,
				Icon:    act.Icon,
				Mode:    act.Mode,
				Variant: act.Variant,
				Href:    href,
			})
		}
	}

	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
	action := routePath(app, namePeople)
	create := routePath(app, nameEmpCreate)
	if tab == "ex_employees" {
		create = routePath(app, nameExCreate)
	}

	defaultColumns, enabled := peopleDefaultColumns(tab, columns)
	// preserve `columns` if provided
	if raw := first(vals, "columns"); raw != "" {
		enabled = map[string]bool{}
		for c := range strings.SplitSeq(raw, ",") {
			enabled[c] = true
		}
	}
	prev := ""
	next := ""
	if page > 1 {
		prev = pageURL(action, tab, query, sort, page-1, pageSize)
	}
	if page < pages {
		next = pageURL(action, tab, query, sort, page+1, pageSize)
	}

	sortHeaders := make(map[string]fragments.SortHeader, len(columns))
	for _, c := range columns {
		sortHeaders[c] = fragments.SortHeader{
			Label: fragments.TitleCase(c),
			Href:  pageURL(action, tab, query, togglePeopleSort(sort, c), 1, pageSize),
			Dir:   peopleSortDir(sort, c),
		}
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "People", Sidebar: hrSidebar(app, "people"),
		Crumbs: []fragments.Crumb{{Label: "HR"}, {Label: "People"}},
		Main: fragments.DataTable(fragments.DataTableView{
			Title: "People", StorageKey: "hr-people-" + tab, DefaultColumns: defaultColumns, Schema: schema, Query: query, Action: action, Sort: sort, SortHeaders: sortHeaders,
			Columns: columns, Enabled: enabled, Rows: rowsOut, BoolCells: boolCells, Hrefs: hrefs, EditHrefs: editHrefs, DeleteHrefs: deleteHrefs,
			SelectionID: "hr-people-selection", RowValues: rowValues, RowDisplays: rowDisplays, BulkActions: bulkActions,
			Page: page, PageSize: pageSize, Pages: pages, Total: total, PrevHref: prev, NextHref: next, CreateHref: create, Tab: tab,
		}),
	})
}

func peopleRowCells(columns []string, vals []any, loc *time.Location, scheduleNames map[int64]string) ([]string, map[string]bool) {
	cells := make([]string, len(vals))
	var rowBools map[string]bool
	for i, v := range vals {
		col := ""
		if i < len(columns) {
			col = columns[i]
		}
		switch col {
		case "verified":
			if b, ok := v.(bool); ok {
				if rowBools == nil {
					rowBools = map[string]bool{}
				}
				rowBools[col] = b
			} else {
				cells[i] = cellString(v, loc)
			}
		case "date_of_birth", "date_of_joining", "probation_end_date":
			if t, ok := v.(time.Time); ok {
				cells[i] = t.Format("2006-01-02")
			} else {
				cells[i] = cellString(v, loc)
			}
		case "base_salary", "net_monthly_salary_before_tax", "hourly_wage":
			cells[i] = trimDecimal(cellString(v, loc))
		case "schedule_id":
			if id, ok := v.(int64); ok {
				if name, found := scheduleNames[id]; found {
					cells[i] = name
				} else {
					cells[i] = strconv.FormatInt(id, 10)
				}
			} else if v == nil {
				cells[i] = "Default"
			} else {
				cells[i] = cellString(v, loc)
			}
		default:
			cells[i] = cellString(v, loc)
		}
	}
	return cells, rowBools
}

func peopleDefaultColumns(tab string, columns []string) (string, map[string]bool) {
	enabled := make(map[string]bool, len(columns))
	if tab == "employees" {
		cols := []string{"employee_code", "name", "email"}
		for _, c := range cols {
			enabled[c] = true
		}
		return strings.Join(cols, ","), enabled
	}
	for _, c := range columns {
		enabled[c] = true
	}
	return "", enabled
}

func peopleScope(actor usersLib.Actor) string {
	if actor.Superuser {
		return "1=1"
	}
	return "user_id = " + strconv.FormatInt(actor.UserID, 10)
}

func combineWhere(model *pgdb.Model, table, from, scope string, pred pgdb.Expr) (string, []any, error) {
	q := model.Select()
	q.Where(pred)
	sql, args, err := q.SQL()
	if err != nil {
		return "", nil, err
	}
	base := "SELECT " + selectListFor(model, table) + " FROM " + from + " WHERE " + scope
	if _, after, ok := strings.Cut(sql, " WHERE "); ok {
		cond := strings.TrimSpace(after)
		base += " AND (" + cond + ")"
	}
	return base, args, nil
}

func selectListFor(m *pgdb.Model, table string) string {
	var parts []string
	for _, f := range m.Fields {
		if f == nil || f.IsComputed() {
			continue
		}
		col := f.Name()
		if expr := f.SQLExpression(); expr != "" {
			parts = append(parts, expr)
			continue
		}
		parts = append(parts, table+"."+col)
	}
	return strings.Join(parts, ", ")
}

func columnNames(m *pgdb.Model) []string {
	var cols []string
	for _, f := range m.Fields {
		if f == nil || f.IsComputed() {
			continue
		}
		cols = append(cols, f.Name())
	}
	return cols
}

func cellString(v any, loc *time.Location) string {
	if v == nil {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case time.Time:
		return t.In(loc).Format("2006-01-02 15:04")
	default:
		return fmt.Sprint(v)
	}
}

func rowHrefFor(tab string, app *core.App, vals []any) string {
	if tab == "ex_employees" {
		return rowActionHrefFor(app, nameExDetail, vals)
	}
	return rowActionHrefFor(app, nameEmpDetail, vals)
}

func rowActionHrefFor(app *core.App, routeName string, vals []any) string {
	if len(vals) < 1 {
		return ""
	}
	id, _ := vals[0].(int64)
	if id == 0 {
		if f, ok := vals[0].(int32); ok {
			id = int64(f)
		}
	}
	return routePath(app, routeName, strconv.FormatInt(id, 10))
}

func pageURL(action, tab, q, sort string, page, pageSize int) string {
	sizeParam := ""
	if pageSize != webcomponents.ParsePageSize("") {
		sizeParam = "&page_size=" + itoa(pageSize)
	}
	return action + "?tab=" + url.QueryEscape(tab) + "&q=" + url.QueryEscape(q) + "&sort=" + url.QueryEscape(sort) + "&page=" + itoa(page) + sizeParam
}

func normalizePeopleSort(sort string) string {
	switch sort {
	case "name_desc":
		return "-name"
	case "id_asc":
		return "id"
	default:
		return sort
	}
}

func parsePeopleSort(sort string, columns []string) (string, string) {
	norm := normalizePeopleSort(strings.TrimSpace(sort))
	if norm == "" {
		return "id", "desc"
	}
	dir := "asc"
	col := norm
	if strings.HasPrefix(norm, "-") {
		dir = "desc"
		col = strings.TrimPrefix(norm, "-")
	}
	if !slices.Contains(columns, col) {
		return "id", "desc"
	}
	return col, dir
}

func peopleOrderClause(table, sort string, columns []string) string {
	col, dir := parsePeopleSort(sort, columns)
	dirSQL := "ASC"
	if dir == "desc" {
		dirSQL = "DESC"
	}
	if col == "id" {
		return fmt.Sprintf(" ORDER BY %s.id %s", table, dirSQL)
	}
	if table == "hr.hr_employees" {
		switch col {
		case "name":
			return fmt.Sprintf(" ORDER BY u.name %s, %s.id DESC", dirSQL, table)
		case "mobile":
			return fmt.Sprintf(" ORDER BY u.phone %s, %s.id DESC", dirSQL, table)
		case "email":
			return fmt.Sprintf(" ORDER BY u.email %s, %s.id DESC", dirSQL, table)
		case "account_holder_name":
			return fmt.Sprintf(" ORDER BY ba.name %s, %s.id DESC", dirSQL, table)
		case "account_number":
			return fmt.Sprintf(" ORDER BY ba.account_number %s, %s.id DESC", dirSQL, table)
		case "account_ifsc_code":
			return fmt.Sprintf(" ORDER BY ba.ifsc_code %s, %s.id DESC", dirSQL, table)
		case "present_address":
			return fmt.Sprintf(" ORDER BY pa.line_1 %s, %s.id DESC", dirSQL, table)
		case "present_pin_code":
			return fmt.Sprintf(" ORDER BY pa.pincode %s, %s.id DESC", dirSQL, table)
		case "permanent_address":
			return fmt.Sprintf(" ORDER BY pea.line_1 %s, %s.id DESC", dirSQL, table)
		case "permanent_pin_code":
			return fmt.Sprintf(" ORDER BY pea.pincode %s, %s.id DESC", dirSQL, table)
		}
	}
	return fmt.Sprintf(" ORDER BY %s.%s %s, %s.id DESC", table, col, dirSQL, table)
}

func togglePeopleSort(current, col string) string {
	if normalizePeopleSort(current) == col {
		return "-" + col
	}
	return col
}

func peopleSortDir(current, col string) string {
	switch normalizePeopleSort(current) {
	case col:
		return "asc"
	case "-" + col:
		return "desc"
	default:
		return ""
	}
}

func itoa(n int) string                { return strconv.Itoa(n) }
func hrPeopleSchema(tab string) string { return "" }
