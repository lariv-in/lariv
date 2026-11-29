package lib

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr/lib/fragments"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func hrHome(app *core.App, w http.ResponseWriter, r *http.Request) {
	// redirect to first visible sidebar link, else dashboard
	for _, it := range SidebarItems(app) {
		if it.URL != "" {
			seeOther(w, r, it.URL)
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
	page, _ := strconv.Atoi(first(vals, "page"))
	if page < 1 {
		page = 1
	}
	pageSize := 25
	if ps, err := strconv.Atoi(first(vals, "page_size")); err == nil && ps > 0 {
		pageSize = ps
	}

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

	scope := "1=1"
	if !actor.Superuser && !Allowed(app, AllowHrPeopleView, actor.Role) {
		scope = "user_id = " + strconv.FormatInt(actor.UserID, 10)
	}

	var total int64

	// build query manually with pgdb lucene + scope
	selectList := selectListFor(model, table)
	base := "SELECT " + selectList + " FROM " + table + " WHERE " + scope
	var luceneArgs []any
	if query != "" {
		if pred, perr := model.EvaluateLucene(query); perr == nil && pred != nil {
			if sql, args, serr := combineWhere(model, table, scope, pred); serr == nil && sql != "" {
				base = sql
				luceneArgs = args
			}
		}
	}
	// total reflects scope + lucene filter (not pagination)
	countSQL := strings.Replace(base, "SELECT "+selectList, "SELECT count(*)", 1)
	_ = pool.QueryRow(ctx, countSQL, luceneArgs...).Scan(&total)

	order := " ORDER BY id DESC"
	switch sort {
	case "name", "name_desc":
		order = " ORDER BY name ASC"
		if sort == "name_desc" {
			order = " ORDER BY name DESC"
		}
	case "id_asc":
		order = " ORDER BY id ASC"
	}
	fullSQL := base + order + " LIMIT " + itoa(pageSize) + " OFFSET " + itoa((page-1)*pageSize)
	rs, err := pool.Query(ctx, fullSQL, luceneArgs...)
	var rowsOut [][]string
	var hrefs []string
	if err == nil {
		defer rs.Close()
		fd := rs.FieldDescriptions()
		_ = fd
		for rs.Next() {
			vals, _ := rs.Values()
			cells := make([]string, len(vals))
			for i, v := range vals {
				cells[i] = cellString(v)
			}
			rowsOut = append(rowsOut, cells)
			hrefs = append(hrefs, rowHrefFor(tab, app, vals))
		}
	}

	pages := int((total + int64(pageSize) - 1) / int64(pageSize))
	if pages < 1 {
		pages = 1
	}
	action := routePath(app, namePeople)
	create := routePath(app, nameEmpCreate)
	if tab == "ex_employees" {
		create = routePath(app, nameExCreate)
	}

	enabled := map[string]bool{}
	for _, c := range columns {
		enabled[c] = true
	}
	// preserve `columns` if provided
	if raw := first(vals, "columns"); raw != "" {
		enabled = map[string]bool{}
		for _, c := range strings.Split(raw, ",") {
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

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "People", Sidebar: hrSidebar(app, "people"),
		Crumbs: []fragments.Crumb{{Label: "HR"}, {Label: "People"}},
		Main: fragments.DataTable(fragments.DataTableView{
			Title: "People", StorageKey: "hr-people-" + tab, Schema: schema, Query: query, Action: action, Sort: sort,
			Columns: columns, Enabled: enabled, Rows: rowsOut, Hrefs: hrefs,
			Page: page, Pages: pages, Total: total, PrevHref: prev, NextHref: next, CreateHref: create, Tab: tab,
		}),
	})
}

func combineWhere(model *pgdb.Model, table, scope string, pred pgdb.Expr) (string, []any, error) {
	q := model.Select()
	q.Where(pred)
	sql, args, err := q.SQL()
	if err != nil {
		return "", nil, err
	}
	base := "SELECT " + selectListFor(model, table) + " FROM " + table + " WHERE " + scope
	if i := strings.Index(sql, " WHERE "); i >= 0 {
		cond := strings.TrimSpace(sql[i+len(" WHERE "):])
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

func cellString(v any) string {
	if v == nil {
		return ""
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
		return t.Format("2006-01-02 15:04")
	default:
		return fmt.Sprint(v)
	}
}

func rowHrefFor(tab string, app *core.App, vals []any) string {
	if len(vals) < 1 {
		return ""
	}
	id, _ := vals[0].(int64)
	if id == 0 {
		if f, ok := vals[0].(int32); ok {
			id = int64(f)
		}
	}
	if tab == "ex_employees" {
		return routePath(app, nameExDetail, strconv.FormatInt(id, 10))
	}
	return routePath(app, nameEmpDetail, strconv.FormatInt(id, 10))
}

func pageURL(action, tab, q, sort string, page, pageSize int) string {
	return action + "?tab=" + url.QueryEscape(tab) + "&q=" + url.QueryEscape(q) + "&sort=" + url.QueryEscape(sort) + "&page=" + itoa(page) + "&page_size=" + itoa(pageSize)
}

func itoa(n int) string                { return strconv.Itoa(n) }
func hrPeopleSchema(tab string) string { return "" }
