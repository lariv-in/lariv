package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/inventory/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var stockCols = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "qty_type", Label: "Type"},
	{Key: "qty_unit", Label: "Unit"},
	{Key: "on_hand", Label: "On hand"},
}

var inMovementCols = []webcomponents.ColumnSpec{
	{Key: "number", Label: "Number"},
	{Key: "datetime", Label: "Datetime"},
	{Key: "vehicle_out_datetime", Label: "Vehicle out"},
	{Key: "transacting_party", Label: "Transacting party"},
	{Key: "vehicle_type", Label: "Vehicle type"},
	{Key: "vehicle_number", Label: "Vehicle number"},
	{Key: "references", Label: "References"},
	{Key: "driver", Label: "Driver"},
	{Key: "delivery_challan", Label: "Delivery challan"},
	{Key: "created_by", Label: "Created by"},
}

var outMovementCols = []webcomponents.ColumnSpec{
	{Key: "number", Label: "Number"},
	{Key: "datetime", Label: "Datetime"},
	{Key: "vehicle_out_datetime", Label: "Vehicle out"},
	{Key: "transacting_party", Label: "Transacting party"},
	{Key: "vehicle_type", Label: "Vehicle type"},
	{Key: "vehicle_number", Label: "Vehicle number"},
	{Key: "references", Label: "References"},
	{Key: "driver", Label: "Driver"},
	{Key: "created_by", Label: "Created by"},
}

var processMovementCols = []webcomponents.ColumnSpec{
	{Key: "number", Label: "Number"},
	{Key: "datetime", Label: "Datetime"},
	{Key: "transacting_party", Label: "Transacting party"},
	{Key: "references", Label: "References"},
	{Key: "created_by", Label: "Created by"},
}

var lineCols = []webcomponents.ColumnSpec{
	{Key: "kind", Label: "Kind"},
	{Key: "number", Label: "Number"},
	{Key: "datetime", Label: "Datetime"},
	{Key: "effect", Label: "Effect"},
	{Key: "qty", Label: "Qty"},
	{Key: "qty_unit", Label: "Unit"},
	{Key: "qty_type", Label: "Type"},
}

func stocksPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderStocks(app, w, r, false)
}

func stockPickPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderStocks(app, w, r, true)
}

func renderStocks(app *core.App, w http.ResponseWriter, r *http.Request, picker bool) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "stocks pool", err)
		return
	}
	model, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "stock")
	if !ok || model == nil {
		internalError(w, "stocks model", fmt.Errorf("stock model not found"))
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), stockCols)
	where, args, filterErr := luceneWhere(r.Context(), pool, model, q)
	order := "name ASC, id ASC"
	if vals.Get("sort") == "-name" {
		order = "name DESC, id DESC"
	}
	var total int
	if filterErr == "" {
		if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, model.TableIdent(), where), args...).Scan(&total); err != nil {
			internalError(w, "stocks count", err)
			return
		}
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	var stocks []stockRow
	if filterErr == "" {
		rows, err := pool.Query(r.Context(), fmt.Sprintf(`SELECT id, name, qty_type, qty_unit FROM %s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
			model.TableIdent(), where, order, len(args)+1, len(args)+2), append(args, size, offset)...)
		if err != nil {
			internalError(w, "stocks query", err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var row stockRow
			if err := rows.Scan(&row.ID, &row.Name, &row.QtyType, &row.QtyUnit); err != nil {
				internalError(w, "stocks scan", err)
				return
			}
			stocks = append(stocks, row)
		}
		if err := rows.Err(); err != nil {
			internalError(w, "stocks rows", err)
			return
		}
	}
	onHand, err := onHandFor(r.Context(), pool, stocks)
	if err != nil {
		internalError(w, "stocks on hand", err)
		return
	}
	actor, actorOK := actorFromBus(app, r.Context())
	canMutate := !picker && actorOK && (actor.Superuser || usersLib.Allowed(app, allowMutate, actor.Role))
	tableRows := make([]fragments.StockRow, 0, len(stocks))
	for _, row := range stocks {
		idText := strconv.FormatInt(row.ID, 10)
		sr := fragments.StockRow{
			IDText: idText, Href: routePath(app, nameStock, "id", idText),
			Name: row.Name, QtyType: typeLabel(row.QtyType), RawQtyType: row.QtyType, QtyUnit: row.QtyUnit, OnHand: onHand[row.ID],
		}
		if canMutate {
			sr.EditHref = routePath(app, nameStockEdit, "id", idText)
			sr.DeleteHref = routePath(app, nameStockDelete, "id", idText)
		}
		tableRows = append(tableRows, sr)
	}
	action := routePath(app, nameStocks)
	storage := "inventory-stocks"
	title := "Stocks"
	if picker {
		action = routePath(app, nameStockPick)
		storage = "inventory-stock-picker"
		title = "Select stock"
	}
	prev, next := "", ""
	extra := url.Values{}
	if id := webcomponents.SanitizeForID(vals.Get("for")); id != "" {
		extra.Set("for", id)
	}
	if page > 1 {
		prev = pageHref(action, page-1, size, q, vals.Get("sort"), cols, extra)
	}
	if page < pages {
		next = pageHref(action, page+1, size, q, vals.Get("sort"), cols, extra)
	}
	view := fragments.TableView{
		Title: title, StorageKey: storage, Action: action, Query: q, Schema: schemaOf(model), Sort: vals.Get("sort"),
		CreateHref: webcomponents.AppendQuery(routePath(app, nameStockCreate), "for", webcomponents.SanitizeForID(vals.Get("for"))), Error: filterErr, Columns: cols, Enabled: enabled,
		Stocks: tableRows, Page: page, PageSize: size, Pages: pages, PrevHref: prev, NextHref: next, Picker: picker, ForID: vals.Get("for"),
	}
	pageView := fragments.Page{Title: title, Main: fragments.StockTable(view), Modal: picker && r.Method == http.MethodGet}
	if !picker {
		pageView.Crumbs = moduleCrumbs(app, "Stocks")
		pageView.Sidebar = fragments.Sidebar(moduleSidebar(app, "stocks"))
	}
	renderPage(app, w, r, http.StatusOK, pageView)
}

func stockDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "stock detail pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	stock, ok, err := findStock(r.Context(), pool, id)
	if err != nil {
		internalError(w, "stock detail", err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	onHand, err := onHandFor(r.Context(), pool, []stockRow{stock})
	if err != nil {
		internalError(w, "stock detail on hand", err)
		return
	}
	lines, err := stockMovementLines(r.Context(), pool, app, id)
	if err != nil {
		internalError(w, "stock detail lines", err)
		return
	}
	cols, enabled, _ := webcomponents.ParseColumns("", lineCols)
	idText := strconv.FormatInt(id, 10)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   stock.Name,
		Crumbs:  append(moduleCrumbs(app, ""), fragments.Crumb{Label: "Stocks", Href: routePath(app, nameStocks)}, fragments.Crumb{Label: stock.Name}),
		Sidebar: fragments.Sidebar(detailSidebar(app, "Stock: "+stock.Name, routePath(app, nameStock, "id", idText))),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:  stock.Name,
			Edit:   routePath(app, nameStockEdit, "id", idText),
			Delete: routePath(app, nameStockDelete, "id", idText),
			Fields: []fragments.Field{
				{Label: "Name", Value: stock.Name},
				{Label: "Quantity type", Value: typeLabel(stock.QtyType)},
				{Label: "Quantity unit", Value: stock.QtyUnit},
				{Label: "On hand", Value: onHand[id]},
			},
			Lines: fragments.TableView{StorageKey: "inventory-stock-lines", Action: routePath(app, nameStock, "id", idText), Columns: cols, Enabled: enabled, Lines: lines},
		}),
	})
}

func stockCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New stock", Modal: true,
		Main: fragments.StockForm(stockFormView(fragments.FormView{Title: "New stock", Action: webcomponents.WithFor(routePath(app, nameStockCreateSubmit), r), Name: webcomponents.PrefilledName("", r), QtyType: string(formula.TypeQuantity)})),
	})
}

func stockCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	if strings.TrimSpace(vals.Get("name")) == "" {
		renderFormError(app, w, r, fragments.Page{Title: "New stock", Main: fragments.StockForm(stockFormView(fragments.FormView{
			Title: "New stock", Action: webcomponents.WithFor(routePath(app, nameStockCreateSubmit), r), Error: "name is required",
			QtyType: vals.Get("qty_type"), QtyUnit: vals.Get("qty_unit"),
		}))})
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "stock create pool", err)
		return
	}
	id, err := createStock(r.Context(), pool, vals.Get("name"), vals.Get("qty_type"), vals.Get("qty_unit"))
	if err != nil {
		renderFormError(app, w, r, fragments.Page{Title: "New stock", Main: fragments.StockForm(stockFormView(fragments.FormView{
			Title: "New stock", Action: webcomponents.WithFor(routePath(app, nameStockCreateSubmit), r), Error: err.Error(),
			Name: vals.Get("name"), QtyType: vals.Get("qty_type"), QtyUnit: vals.Get("qty_unit"),
		}))})
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, strconv.FormatInt(id, 10), strings.TrimSpace(vals.Get("name")), routePath(app, nameStock, "id", strconv.FormatInt(id, 10)), map[string]string{
		"qty_type": vals.Get("qty_type"),
		"qty_unit": vals.Get("qty_unit"),
	})
}

func stockEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "stock edit pool", err)
		return
	}
	stock, ok, err := findStock(r.Context(), pool, parsePositiveInt64(r.PathValue("id")))
	if err != nil {
		internalError(w, "stock edit", err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Edit stock", Modal: true, Main: fragments.StockForm(stockFormView(fragments.FormView{
		Title: "Edit stock", Action: routePath(app, nameStockEditSubmit, "id", strconv.FormatInt(stock.ID, 10)),
		DeleteHref: routePath(app, nameStockDelete, "id", strconv.FormatInt(stock.ID, 10)),
		Name: stock.Name, QtyType: stock.QtyType, QtyUnit: stock.QtyUnit,
	}))})
}

func stockEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "stock edit submit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	vals := requestValues(r)
	if err := updateStock(r.Context(), pool, id, vals.Get("name"), vals.Get("qty_type"), vals.Get("qty_unit")); err != nil {
		renderFormError(app, w, r, fragments.Page{Title: "Edit stock", Main: fragments.StockForm(stockFormView(fragments.FormView{
			Title: "Edit stock", Action: routePath(app, nameStockEditSubmit, "id", strconv.FormatInt(id, 10)),
			DeleteHref: routePath(app, nameStockDelete, "id", strconv.FormatInt(id, 10)), Error: err.Error(),
			Name: vals.Get("name"), QtyType: vals.Get("qty_type"), QtyUnit: vals.Get("qty_unit"),
		}))})
		return
	}
	http.Redirect(w, r, routePath(app, nameStock, "id", strconv.FormatInt(id, 10)), http.StatusSeeOther)
}

func stockDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Delete stock", Modal: true, Main: fragments.DeleteForm(fragments.DeleteView{
		Title: "Delete stock", Action: routePath(app, nameStockDeleteSubmit, "id", id),
		Message: "Delete this stock?", Cancel: routePath(app, nameStock, "id", id),
	})})
}

func stockDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "stock delete pool", err)
		return
	}
	id := r.PathValue("id")
	if err := deleteStock(r.Context(), pool, parsePositiveInt64(id)); err != nil {
		renderFormError(app, w, r, fragments.Page{Title: "Delete stock", Main: fragments.DeleteForm(fragments.DeleteView{
			Title: "Delete stock", Action: routePath(app, nameStockDeleteSubmit, "id", id), Message: "Delete this stock?", Error: err.Error(),
		})})
		return
	}
	http.Redirect(w, r, routePath(app, nameStocks), http.StatusSeeOther)
}

func movementsPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, routePath(app, nameMovementsIn), http.StatusSeeOther)
}

func movementsInPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderMovements(app, w, r, kindIn, false)
}

func movementsOutPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderMovements(app, w, r, kindOut, false)
}

func movementsProcessPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderMovements(app, w, r, kindProcess, false)
}

func movementPickPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	kind := kindIn
	if strings.Contains(r.URL.Path, "/process/pick") {
		kind = kindProcess
	}
	renderMovements(app, w, r, kind, true)
}

func movementSelectedColumns(kind string) []webcomponents.SelectedColumn {
	specs := movementColsForKind(kind)
	cols := make([]webcomponents.SelectedColumn, len(specs))
	for i, s := range specs {
		cols[i] = webcomponents.SelectedColumn{Key: s.Key, Label: s.Label, Sortable: true}
	}
	return cols
}

// movementSelectedPage renders one page of the in or process movements selected on the out-movement
// form. Which of the two is told by the path, as for the pickers.
func movementSelectedPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	kind, action, id := kindIn, nameInSelected, "in_sources"
	if strings.Contains(r.URL.Path, "/process/selected") {
		kind, action, id = kindProcess, nameProcessSelected, "process_sources"
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "selected movements pool", err)
		return
	}
	selectedCols := movementSelectedColumns(kind)
	q := webcomponents.ParseSelectedLines(r, selectedCols)
	ids := q.Int64IDs()

	sortParam := ""
	if q.Sort != "" {
		if strings.HasPrefix(q.Sort, "-") {
			sortParam = strings.TrimPrefix(q.Sort, "-") + ":desc"
		} else {
			sortParam = q.Sort + ":asc"
		}
	}
	_, order, _, _ := parseMovementSort(kind, sortParam)
	table := movementTable(kind)

	var total int64
	if len(ids) > 0 {
		if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM `+table+` WHERE id = ANY($1)`, ids).Scan(&total); err != nil {
			internalError(w, "selected movements count", err)
			return
		}
	}
	// Past the last page, show the last one, so a removed row never leaves an empty page behind.
	page := min(q.Page, webcomponents.PageCount(total, q.PageSize))
	var rows []webcomponents.SelectedRow
	if total > 0 {
		selectExpr := `SELECT id, number, datetime, NULL::timestamptz, transacting_party_id, '', '', COALESCE("references", '[]'::jsonb), NULL::bigint, NULL::bigint, created_by_id`
		if kind == kindIn {
			selectExpr = `SELECT id, number, datetime, vehicle_out_datetime, transacting_party_id, coalesce(vehicle_type, ''), coalesce(vehicle_number, ''), COALESCE("references", '[]'::jsonb), driver_id, delivery_challan, created_by_id`
		}
		found, err := pool.Query(r.Context(), fmt.Sprintf(
			`%s FROM %s WHERE id = ANY($1) ORDER BY %s LIMIT $2 OFFSET $3`,
			selectExpr, table, order), ids, q.PageSize, (page-1)*q.PageSize)
		if err != nil {
			internalError(w, "selected movements query", err)
			return
		}
		defer found.Close()
		loc := usersLib.Location(app, r.Context())
		for found.Next() {
			var (
				mid, customerID                 int64
				number, vehType, vehNum         string
				refs                            [][2]string
				datetime                        time.Time
				vehOut, driverID, challanID, cb *int64
				vehOutTime                      *time.Time
			)
			_ = vehOut
			if err := found.Scan(&mid, &number, &datetime, &vehOutTime, &customerID, &vehType, &vehNum, &refs, &driverID, &challanID, &cb); err != nil {
				internalError(w, "selected movements scan", err)
				return
			}
			var cells []string
			if kind == kindProcess {
				createdBy := ""
				if cb != nil && *cb > 0 {
					createdBy = userName(r.Context(), pool, *cb)
				}
				cells = []string{number, formatPDFTime(datetime, loc), customerName(r.Context(), app, customerID), financecommon.FormatReferences(refs), createdBy}
			} else {
				vehOutStr := ""
				if vehOutTime != nil {
					vehOutStr = formatPDFTime(*vehOutTime, loc)
				}
				driver := ""
				if driverID != nil && *driverID > 0 {
					driver = contactName(r.Context(), app, *driverID)
				}
				challan := ""
				if challanID != nil && *challanID > 0 {
					challan = nodeName(r.Context(), app, *challanID)
				}
				createdBy := ""
				if cb != nil && *cb > 0 {
					createdBy = userName(r.Context(), pool, *cb)
				}
				cells = []string{number, formatPDFTime(datetime, loc), vehOutStr, customerName(r.Context(), app, customerID), vehType, vehNum, financecommon.FormatReferences(refs), driver, challan, createdBy}
			}
			rows = append(rows, webcomponents.SelectedRow{
				Key:   strconv.FormatInt(mid, 10),
				Cells: cells,
			})
		}
		if err := found.Err(); err != nil {
			internalError(w, "selected movements rows", err)
			return
		}
	}
	webcomponents.WriteSelectedLines(app, w, r, webcomponents.SelectedLinesView{
		ID:           id,
		Action:       routePath(app, action),
		Columns:      selectedCols,
		ColumnsQuery: q.Columns,
		Rows:         rows,
		Sort:         q.Sort,
		Page:         page,
		PageSize:     q.PageSize,
		Total:        total,
		Empty:        "No " + kindLabelLower(kind) + " movements selected.",
		ReadOnly:     q.ReadOnly,
	})
}

func kindLabelLower(kind string) string {
	return strings.ToLower(kindLabel(kind))
}

func movementColsForKind(kind string) []webcomponents.ColumnSpec {
	switch kind {
	case kindOut:
		return outMovementCols
	case kindProcess:
		return processMovementCols
	default:
		return inMovementCols
	}
}

func movementListRoute(kind string) string {
	switch kind {
	case kindOut:
		return nameMovementsOut
	case kindProcess:
		return nameMovementsProcess
	default:
		return nameMovementsIn
	}
}

func movementListTitle(kind string) string {
	switch kind {
	case kindOut:
		return "Stock Out"
	case kindProcess:
		return "Stock Process"
	default:
		return "Stock In"
	}
}

func movementSidebarKey(kind string) string {
	switch kind {
	case kindOut:
		return "movements_out"
	case kindProcess:
		return "movements_process"
	default:
		return "movements_in"
	}
}

func movementSortColumns(kind string) map[string]string {
	cols := map[string]string{
		"number":            "number",
		"datetime":          "datetime",
		"transacting_party": "transacting_party_id",
		"references":        `coalesce("references"::text, '[]')`,
		"created_by":        "coalesce(created_by_id, 0)",
	}
	if kind != kindProcess {
		cols["vehicle_out_datetime"] = "vehicle_out_datetime"
		cols["vehicle_type"] = "coalesce(vehicle_type, '')"
		cols["vehicle_number"] = "coalesce(vehicle_number, '')"
		cols["driver"] = "coalesce(driver_id, 0)"
	}
	if kind == kindIn {
		cols["delivery_challan"] = "coalesce(delivery_challan, 0)"
	}
	return cols
}

func parseMovementSort(kind, raw string) (key, order, dir, param string) {
	allowed := movementSortColumns(kind)
	key, dir = "datetime", "desc"
	if k, d, ok := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), ":"); ok {
		if _, exists := allowed[k]; exists {
			key = k
			if d == "asc" || d == "desc" {
				dir = d
			} else {
				dir = "asc"
			}
		}
	}
	sqlDir := strings.ToUpper(dir)
	order = fmt.Sprintf("%s %s, id %s", allowed[key], sqlDir, sqlDir)
	return key, order, dir, key + ":" + dir
}

func buildMovementSortHeaders(basePath string, query url.Values, cols []webcomponents.ColumnOption, activeKey, activeDir string) map[string]fragments.SortHeader {
	headers := make(map[string]fragments.SortHeader, len(cols))
	for _, col := range cols {
		dir := ""
		nextDir := "asc"
		if activeKey == col.Key {
			dir = activeDir
			if activeDir == "asc" {
				nextDir = "desc"
			}
		}
		q := url.Values{}
		for k, vs := range query {
			if k == "sort" || k == "page" {
				continue
			}
			for _, v := range vs {
				q.Add(k, v)
			}
		}
		q.Set("sort", col.Key+":"+nextDir)
		href := basePath
		if enc := q.Encode(); enc != "" {
			href += "?" + enc
		}
		headers[col.Key] = fragments.SortHeader{Label: col.Label, Dir: dir, Href: href}
	}
	return headers
}

func renderMovements(app *core.App, w http.ResponseWriter, r *http.Request, kind string, picker bool) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "movements pool", err)
		return
	}
	model, ok := modelByKind(app, kind)
	if !ok || model == nil {
		internalError(w, "movements model", fmt.Errorf("movement model %q not found", kind))
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), movementColsForKind(kind))
	sortKey, order, sortDir, sortParam := parseMovementSort(kind, vals.Get("sort"))
	where, args, filterErr := luceneWhere(r.Context(), pool, model, q)

	table := movementTable(kind)
	var total int
	if filterErr == "" {
		if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, table, where), args...).Scan(&total); err != nil {
			internalError(w, "movements count", err)
			return
		}
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	type row struct {
		id              int64
		number          string
		datetime        time.Time
		vehicleOut      *time.Time
		customerID      int64
		vehicleType     string
		vehicleNumber   string
		references      [][2]string
		driverID        *int64
		deliveryChallan *int64
		createdByID     *int64
	}
	var found []row
	if filterErr == "" {
		selectExpr := `SELECT id, number, datetime, NULL::timestamptz, transacting_party_id, '', '', COALESCE("references", '[]'::jsonb), NULL::bigint, NULL::bigint, created_by_id`
		if kind == kindOut {
			selectExpr = `SELECT id, number, datetime, vehicle_out_datetime, transacting_party_id, coalesce(vehicle_type, ''), coalesce(vehicle_number, ''), COALESCE("references", '[]'::jsonb), driver_id, NULL::bigint, created_by_id`
		} else if kind == kindIn {
			selectExpr = `SELECT id, number, datetime, vehicle_out_datetime, transacting_party_id, coalesce(vehicle_type, ''), coalesce(vehicle_number, ''), COALESCE("references", '[]'::jsonb), driver_id, delivery_challan, created_by_id`
		}
		rows, err := pool.Query(r.Context(), fmt.Sprintf(`%s FROM %s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
			selectExpr, table, where, order, len(args)+1, len(args)+2), append(args, size, offset)...)
		if err != nil {
			internalError(w, "movements query", err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var item row
			if err := rows.Scan(&item.id, &item.number, &item.datetime, &item.vehicleOut, &item.customerID, &item.vehicleType, &item.vehicleNumber, &item.references, &item.driverID, &item.deliveryChallan, &item.createdByID); err != nil {
				internalError(w, "movements scan", err)
				return
			}
			found = append(found, item)
		}
	}
	action := routePath(app, movementListRoute(kind))
	storage := "inventory-movements-" + kind
	title := movementListTitle(kind)
	create := routePath(app, nameMovementCreate, "kind", kind)
	if picker {
		if kind == kindProcess {
			action = routePath(app, nameProcessPick)
			storage = "inventory-movement-process-picker"
			title = "Select process movements"
		} else {
			action = routePath(app, nameInPick)
			storage = "inventory-movement-in-picker"
			title = "Select in movements"
		}
		create = webcomponents.AppendQuery(create, "for", webcomponents.SanitizeForID(vals.Get("for")))
	}
	loc := usersLib.Location(app, r.Context())
	actor, actorOK := actorFromBus(app, r.Context())
	canMutate := !picker && actorOK && (actor.Superuser || usersLib.Allowed(app, allowMutate, actor.Role))
	tableRows := make([]fragments.MovementRow, 0, len(found))
	for _, item := range found {
		idText := strconv.FormatInt(item.id, 10)
		vehOut := ""
		if item.vehicleOut != nil {
			vehOut = formatPDFTime(*item.vehicleOut, loc)
		}
		driver := ""
		if item.driverID != nil && *item.driverID > 0 {
			driver = contactName(r.Context(), app, *item.driverID)
		}
		challan := ""
		if item.deliveryChallan != nil && *item.deliveryChallan > 0 {
			challan = nodeName(r.Context(), app, *item.deliveryChallan)
		}
		createdBy := ""
		if item.createdByID != nil && *item.createdByID > 0 {
			createdBy = userName(r.Context(), pool, *item.createdByID)
		}
		mr := fragments.MovementRow{
			IDText:             idText,
			Href:               routePath(app, nameMovement, "kind", kind, "id", idText),
			Number:             item.number,
			Datetime:           formatPDFTime(item.datetime, loc),
			VehicleOutDatetime: vehOut,
			TransactingParty:   customerName(r.Context(), app, item.customerID),
			VehicleType:        item.vehicleType,
			VehicleNumber:      item.vehicleNumber,
			References:         financecommon.FormatReferences(item.references),
			Driver:             driver,
			DeliveryChallan:    challan,
			CreatedBy:          createdBy,
		}
		if canMutate {
			mr.EditHref = routePath(app, nameMovementEdit, "kind", kind, "id", idText)
			mr.DeleteHref = routePath(app, nameMovementDelete, "kind", kind, "id", idText)
		}
		tableRows = append(tableRows, mr)
	}
	prev, next := "", ""
	extra := url.Values{}
	if vals.Get("for") != "" {
		extra.Set("for", vals.Get("for"))
	}
	if vals.Get("multi") == "1" {
		extra.Set("multi", "1")
	}
	if page > 1 {
		prev = pageHref(action, page-1, size, q, sortParam, cols, extra)
	}
	if page < pages {
		next = pageHref(action, page+1, size, q, sortParam, cols, extra)
	}
	view := fragments.TableView{
		Title:       title,
		StorageKey:  storage,
		Action:      action,
		Query:       q,
		Schema:      schemaOf(model),
		Sort:        sortParam,
		SortHeaders: buildMovementSortHeaders(action, vals, cols, sortKey, sortDir),
		CreateHref:  create,
		Error:       filterErr,
		Columns:     cols,
		Enabled:     enabled,
		Movements:   tableRows,
		Page:        page,
		PageSize:    size,
		Pages:       pages,
		PrevHref:    prev,
		NextHref:    next,
		Picker:      picker,
		Multi:       vals.Get("multi") == "1" || picker,
		ForID:       vals.Get("for"),
	}
	pageView := fragments.Page{Title: title, Main: fragments.MovementTable(view), Modal: picker && r.Method == http.MethodGet}
	if !picker {
		pageView.Crumbs = moduleCrumbs(app, title)
		pageView.Sidebar = fragments.Sidebar(moduleSidebar(app, movementSidebarKey(kind)))
	}
	renderPage(app, w, r, http.StatusOK, pageView)
}

func movementDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "movement detail pool", err)
		return
	}
	kind, ok := parseKind(r.PathValue("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	header, found, err := loadMovement(r.Context(), pool, kind, id)
	if err != nil {
		internalError(w, "movement detail", err)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	idText := strconv.FormatInt(id, 10)
	fields := movementFields(r.Context(), app, pool, header)
	pdf := ""
	if kindHasPDF(kind) {
		pdf = routePath(app, nameMovementPDF, "kind", kind, "id", idText)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   header.Number,
		Crumbs:  append(moduleCrumbs(app, ""), fragments.Crumb{Label: movementListTitle(kind), Href: routePath(app, movementListRoute(kind))}, fragments.Crumb{Label: header.Number}),
		Sidebar: fragments.Sidebar(detailSidebar(app, "Movement: "+header.Number, routePath(app, nameMovement, "kind", kind, "id", idText))),
		Main: fragments.DetailPage(fragments.DetailView{
			Title: header.Number, PDF: pdf,
			Edit:   routePath(app, nameMovementEdit, "kind", kind, "id", idText),
			Delete: routePath(app, nameMovementDelete, "kind", kind, "id", idText),
			Fields: fields,
		}),
	})
}

func defaultInventoryReferences(ctx context.Context, app *core.App) string {
	pool, err := poolFromBus(app)
	if err != nil {
		return "[]"
	}
	var refs [][2]string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(default_references, '[]'::jsonb) FROM inventory.inventory_preferences WHERE id = 1`).Scan(&refs); err != nil {
		return "[]"
	}
	return financecommon.MarshalReferencesJSON(refs)
}

func movementCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	kind, ok := parseKind(r.PathValue("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New " + kindLabel(kind) + " movement", Modal: true,
		Main: fragments.MovementForm(movementFormView(app, fragments.FormView{
			Title: "New " + kindLabel(kind) + " movement", Kind: kind,
			Action: webcomponents.WithFor(createAction(app, kind), r), Datetime: formatDatetimeLocal(time.Now(), usersLib.Location(app, r.Context())),
			ReferencesJSON: defaultInventoryReferences(r.Context(), app),
			LinesJSON: defaultMovementLinesJSON(), InputsJSON: defaultMovementLinesJSON(), OutputsJSON: defaultMovementLinesJSON(),
		})),
	})
}

func movementCreateIn(app *core.App, w http.ResponseWriter, r *http.Request) {
	submitParty(app, w, r, kindIn, 0, createIn)
}

func movementCreateOut(app *core.App, w http.ResponseWriter, r *http.Request) {
	submitParty(app, w, r, kindOut, 0, createOut)
}

func movementCreateProcess(app *core.App, w http.ResponseWriter, r *http.Request) {
	submitProcess(app, w, r, 0)
}

func movementEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "movement edit pool", err)
		return
	}
	kind, ok := parseKind(r.PathValue("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	header, found, err := loadMovement(r.Context(), pool, kind, id)
	if err != nil || !found {
		if err != nil {
			internalError(w, "movement edit", err)
			return
		}
		http.NotFound(w, r)
		return
	}
	form := movementFormFromHeader(r.Context(), app, pool, header)
	form.Title = "Edit " + kindLabel(kind) + " movement"
	form.Action = editAction(app, kind, id)
	form.DeleteHref = routePath(app, nameMovementDelete, "kind", kind, "id", strconv.FormatInt(id, 10))
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: form.Title, Modal: true, Main: fragments.MovementForm(form)})
}

func movementEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	kind, ok := parseKind(r.PathValue("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch kind {
	case kindIn:
		movementEditIn(app, w, r)
	case kindOut:
		movementEditOut(app, w, r)
	case kindProcess:
		movementEditProcess(app, w, r)
	default:
		http.NotFound(w, r)
	}
}

func movementEditIn(app *core.App, w http.ResponseWriter, r *http.Request) {
	submitParty(app, w, r, kindIn, parsePositiveInt64(r.PathValue("id")), nil)
}

func movementEditOut(app *core.App, w http.ResponseWriter, r *http.Request) {
	submitParty(app, w, r, kindOut, parsePositiveInt64(r.PathValue("id")), nil)
}

func movementEditProcess(app *core.App, w http.ResponseWriter, r *http.Request) {
	submitProcess(app, w, r, parsePositiveInt64(r.PathValue("id")))
}

func movementDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	id := r.PathValue("id")
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Delete movement", Modal: true, Main: fragments.DeleteForm(fragments.DeleteView{
		Title: "Delete movement", Action: routePath(app, nameMovementDeleteSub, "kind", kind, "id", id),
		Message: "Delete this movement?", Cancel: routePath(app, nameMovement, "kind", kind, "id", id),
	})})
}

func movementDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "movement delete pool", err)
		return
	}
	kind, ok := parseKind(r.PathValue("kind"))
	id := parsePositiveInt64(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	var delErr error
	switch kind {
	case kindIn:
		delErr = deleteIn(r.Context(), pool, id)
	case kindOut:
		delErr = deleteOut(r.Context(), pool, id)
	default:
		delErr = deleteProcess(r.Context(), pool, id)
	}
	if delErr != nil {
		renderFormError(app, w, r, fragments.Page{Title: "Delete movement", Main: fragments.DeleteForm(fragments.DeleteView{
			Title: "Delete movement", Action: routePath(app, nameMovementDeleteSub, "kind", kind, "id", r.PathValue("id")),
			Message: "Delete this movement?", Error: delErr.Error(),
		})})
		return
	}
	http.Redirect(w, r, routePath(app, movementListRoute(kind)), http.StatusSeeOther)
}

func movementPDFPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "pdf pool", err)
		return
	}
	kind, ok := parseKind(r.PathValue("kind"))
	if !ok || !kindHasPDF(kind) {
		http.NotFound(w, r)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	header, found, err := loadMovement(r.Context(), pool, kind, id)
	if err != nil {
		internalError(w, "pdf movement", err)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	view, err := buildMovementPDF(r.Context(), app, pool, header, preferences{}, "")
	if err != nil {
		internalError(w, "pdf render", err)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: view.Title, Modal: true,
		Crumbs: append(moduleCrumbs(app, ""), fragments.Crumb{Label: header.Number, Href: routePath(app, nameMovement, "kind", kind, "id", strconv.FormatInt(id, 10))}, fragments.Crumb{Label: "PDF"}),
		Main:   fragments.PDFPage(fragments.PDFView{Title: view.Title, Filename: view.Filename, Source: view.Source, Assets: view.Assets}),
	})
}

func preferencesPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "preferences pool", err)
		return
	}
	prefs, err := loadPreferences(r.Context(), pool)
	if err != nil {
		internalError(w, "preferences load", err)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Inventory preferences", Crumbs: moduleCrumbs(app, "Preferences"), Sidebar: fragments.Sidebar(moduleSidebar(app, "preferences")),
		Main: fragments.PreferencesForm(preferencesForm(r.Context(), app, prefs, "")),
	})
}

func preferencesSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	if preview := requestValues(r).Get("preview"); preview != "" {
		preferencesPreview(app, w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "preferences save pool", err)
		return
	}
	vals := requestValues(r)
	prefs, refErr := preferencesFromValuesErr(vals)
	if refErr != nil {
		form := preferencesForm(r.Context(), app, prefs, refErr.Error())
		form.DefaultReferencesJSON = vals.Get("default_references")
		renderFormError(app, w, r, fragments.Page{Title: "Inventory preferences", Main: fragments.PreferencesForm(form)})
		return
	}
	if err := savePreferences(r.Context(), pool, prefs); err != nil {
		renderFormError(app, w, r, fragments.Page{Title: "Inventory preferences", Main: fragments.PreferencesForm(preferencesForm(r.Context(), app, prefs, err.Error()))})
		return
	}
	http.Redirect(w, r, routePath(app, namePrefs), http.StatusSeeOther)
}

func preferencesPreview(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	kind := vals.Get("preview")
	if kind == "" {
		kind = kindIn
	}
	if !kindHasPDF(kind) {
		renderFormError(app, w, r, fragments.Page{Title: "Preview", Main: fragments.PreferencesForm(preferencesForm(r.Context(), app, preferencesFromValues(vals), "preview is only available for in and out movements"))})
		return
	}
	prefs := preferencesFromValues(vals)
	doc := sampleDoc(kind, prefs)
	applyPrefs(&doc, prefs)
	source, assets, err := renderTypst(r.Context(), app, templateFor(prefs, kind, ""), doc)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{Title: "Preview", Main: fragments.PreferencesForm(preferencesForm(r.Context(), app, prefs, err.Error()))})
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{Title: "Preview", Main: fragments.PDFPage(fragments.PDFView{
		Title: "Preview", Filename: "stock-movement-preview.pdf", Source: source, Assets: assets,
	})})
}

type partySaver func(context.Context, *pgxpool.Pool, partyInput) (int64, error)

func submitParty(app *core.App, w http.ResponseWriter, r *http.Request, kind string, id int64, create partySaver) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "movement save pool", err)
		return
	}
	input, form, err := partyFromRequest(r, app, kind)
	if err != nil {
		showMovementError(app, w, r, kind, id, form, err)
		return
	}
	var saved int64
	if id == 0 {
		saved, err = create(r.Context(), pool, input)
	} else if kind == kindIn {
		err = updateIn(r.Context(), pool, id, input)
		saved = id
	} else {
		err = updateOut(r.Context(), pool, id, input)
		saved = id
	}
	if err != nil {
		showMovementError(app, w, r, kind, id, form, err)
		return
	}
	finishMovement(app, w, r, pool, kind, saved)
}

func submitProcess(app *core.App, w http.ResponseWriter, r *http.Request, id int64) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "process save pool", err)
		return
	}
	input, form, err := processFromRequest(r, app)
	if err != nil {
		showMovementError(app, w, r, kindProcess, id, form, err)
		return
	}
	saved := id
	if id == 0 {
		saved, err = createProcess(r.Context(), pool, input)
	} else {
		err = updateProcess(r.Context(), pool, id, input)
	}
	if err != nil {
		showMovementError(app, w, r, kindProcess, id, form, err)
		return
	}
	finishMovement(app, w, r, pool, kindProcess, saved)
}

// finishMovement ends a save. A form opened from a picker hands the movement back to the picker's
// widget, and any other form lands on the movement's page.
func finishMovement(app *core.App, w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, kind string, id int64) {
	idText := strconv.FormatInt(id, 10)
	display := "#" + idText
	if header, found, err := loadMovement(r.Context(), pool, kind, id); err == nil && found && header.Number != "" {
		display = header.Number
	}
	webcomponents.FinishFkeyOrRedirect(w, r, idText, display, routePath(app, nameMovement, "kind", kind, "id", idText), nil)
}

func showMovementError(app *core.App, w http.ResponseWriter, r *http.Request, kind string, id int64, form fragments.FormView, err error) {
	form.Error = err.Error()
	form.Kind = kind
	if id == 0 {
		form.Title = "New " + kindLabel(kind) + " movement"
		form.Action = webcomponents.WithFor(createAction(app, kind), r)
	} else {
		form.Title = "Edit " + kindLabel(kind) + " movement"
		form.Action = editAction(app, kind, id)
		form.DeleteHref = routePath(app, nameMovementDelete, "kind", kind, "id", strconv.FormatInt(id, 10))
	}
	renderFormError(app, w, r, fragments.Page{Title: form.Title, Main: fragments.MovementForm(movementFormView(app, form))})
}

func partyFromRequest(r *http.Request, app *core.App, kind string) (partyInput, fragments.FormView, error) {
	vals := requestValues(r)
	actor, _ := actorFromBus(app, r.Context())
	loc := usersLib.Location(app, r.Context())
	dt, err := parseDatetime(vals.Get("datetime"), loc)
	form := fragments.FormView{
		Kind: kind, Number: vals.Get("number"), Datetime: vals.Get("datetime"), VehicleOut: vals.Get("vehicle_out_datetime"),
		TransactingPartyID: vals.Get("transacting_party_id"), VehicleType: vals.Get("vehicle_type"), VehicleNumber: vals.Get("vehicle_number"),
		ReferencesJSON: vals.Get("references"), DriverID: vals.Get("driver_id"), ChallanID: vals.Get("delivery_challan"),
		LinesJSON: vals.Get("lines"),
	}
	if err != nil {
		return partyInput{}, form, err
	}
	refs, err := financecommon.ParseReferencesJSON(vals.Get("references"))
	if err != nil {
		return partyInput{}, form, fmt.Errorf("references must be valid JSON")
	}
	customerID := parsePositiveInt64(vals.Get("transacting_party_id"))
	if err := requireCustomer(r.Context(), app, customerID); err != nil {
		return partyInput{}, form, err
	}
	vehicleOut, err := optionalTime(vals.Get("vehicle_out_datetime"), loc)
	if err != nil {
		return partyInput{}, form, err
	}
	lines, err := parseMovementLinesJSON(vals.Get("lines"))
	if err != nil {
		return partyInput{}, form, err
	}
	var driverID *int64
	if id := parsePositiveInt64(vals.Get("driver_id")); id > 0 {
		if err := requireContact(r.Context(), app, id); err != nil {
			return partyInput{}, form, err
		}
		driverID = &id
	}
	var challan *int64
	if kind == kindIn {
		if id := parsePositiveInt64(vals.Get("delivery_challan")); id > 0 {
			if err := requireFile(r.Context(), app, id); err != nil {
				return partyInput{}, form, err
			}
			challan = &id
		}
	}
	input := partyInput{
		CreatedByID: actor.UserID, Number: vals.Get("number"), Datetime: dt, VehicleOutDatetime: vehicleOut,
		TransactingPartyID: customerID, VehicleType: vals.Get("vehicle_type"), VehicleNumber: vals.Get("vehicle_number"),
		References: refs, DriverID: driverID, DeliveryChallan: challan, Lines: lines,
		InIDs: parseIDList(vals["in_ids"]), ProcessIDs: parseIDList(vals["process_ids"]),
	}
	return input, form, nil
}

func processFromRequest(r *http.Request, app *core.App) (processInput, fragments.FormView, error) {
	vals := requestValues(r)
	actor, _ := actorFromBus(app, r.Context())
	form := fragments.FormView{
		Kind: kindProcess, Number: vals.Get("number"), Datetime: vals.Get("datetime"), TransactingPartyID: vals.Get("transacting_party_id"),
		ReferencesJSON: vals.Get("references"), InputsJSON: vals.Get("inputs"), OutputsJSON: vals.Get("outputs"),
	}
	loc := usersLib.Location(app, r.Context())
	dt, err := parseDatetime(vals.Get("datetime"), loc)
	if err != nil {
		return processInput{}, form, err
	}
	refs, err := financecommon.ParseReferencesJSON(vals.Get("references"))
	if err != nil {
		return processInput{}, form, fmt.Errorf("references must be valid JSON")
	}
	customerID := parsePositiveInt64(vals.Get("transacting_party_id"))
	if err := requireCustomer(r.Context(), app, customerID); err != nil {
		return processInput{}, form, err
	}
	inputs, err := parseMovementLinesJSON(vals.Get("inputs"))
	if err != nil {
		return processInput{}, form, fmt.Errorf("inputs: %w", err)
	}
	outputs, err := parseMovementLinesJSON(vals.Get("outputs"))
	if err != nil {
		return processInput{}, form, fmt.Errorf("outputs: %w", err)
	}
	return processInput{CreatedByID: actor.UserID, Number: vals.Get("number"), Datetime: dt, TransactingPartyID: customerID, References: refs, Inputs: inputs, Outputs: outputs}, form, nil
}

func requireCustomer(ctx context.Context, app *core.App, id int64) error {
	if id <= 0 {
		return fmt.Errorf("transacting party is required")
	}
	fn, ok := app.GetItem[customer.RequireExistingTransactingPartyFunc]("transacting_party", "services", "require_existing")
	if !ok || fn == nil {
		return fmt.Errorf("transacting_party.services.require_existing not available")
	}
	_, err := fn(ctx, id)
	return err
}

func requireContact(ctx context.Context, app *core.App, id int64) error {
	fn, ok := app.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact")
	if !ok || fn == nil {
		return fmt.Errorf("contacts.services.get_contact not available")
	}
	if _, err := fn(ctx, id); err != nil {
		return fmt.Errorf("driver not found")
	}
	return nil
}

func requireFile(ctx context.Context, app *core.App, id int64) error {
	fn, ok := app.GetItem[filesystem.GetNodeFunc]("filesystem", "services", "get_node")
	if !ok || fn == nil {
		return fmt.Errorf("filesystem.services.get_node not available")
	}
	info, found, err := fn(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("delivery challan file not found")
	}
	if info.IsDirectory {
		return fmt.Errorf("delivery challan must be a file")
	}
	return nil
}

func customerName(ctx context.Context, app *core.App, id int64) string {
	if id <= 0 {
		return ""
	}
	fn, ok := app.GetItem[customer.TransactingPartyDisplayNameFunc]("transacting_party", "services", "display_name")
	if !ok || fn == nil {
		return fmt.Sprintf("#%d", id)
	}
	if name := fn(ctx, id); name != "" {
		return name
	}
	return fmt.Sprintf("#%d", id)
}

func customerHref(ctx context.Context, app *core.App, id int64) string {
	fn, ok := app.GetItem[customer.TransactingPartyDetailHrefFunc]("transacting_party", "services", "detail_href")
	get, getOK := app.GetItem[customer.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
	if !ok || fn == nil || !getOK || get == nil || id <= 0 {
		return ""
	}
	rec, err := get(ctx, id)
	if err != nil {
		return ""
	}
	return fn(rec.TransactingParty)
}

type movementHeader struct {
	ID                 int64
	Kind               string
	Number             string
	Datetime           time.Time
	VehicleOutDatetime *time.Time
	TransactingPartyID int64
	VehicleType        *string
	VehicleNumber      *string
	References         [][2]string
	DriverID           *int64
	DeliveryChallan    *int64
	CreatedByID        *int64
}

func loadMovement(ctx context.Context, pool *pgxpool.Pool, kind string, id int64) (movementHeader, bool, error) {
	header := movementHeader{Kind: kind}
	var err error
	switch kind {
	case kindProcess:
		err = pool.QueryRow(ctx, `SELECT id, number, datetime, transacting_party_id, COALESCE("references", '[]'::jsonb), created_by_id FROM inventory.inventory_stock_movements_process WHERE id = $1`, id).
			Scan(&header.ID, &header.Number, &header.Datetime, &header.TransactingPartyID, &header.References, &header.CreatedByID)
	case kindOut:
		err = pool.QueryRow(ctx, `SELECT id, number, datetime, vehicle_out_datetime, transacting_party_id, vehicle_type, vehicle_number, COALESCE("references", '[]'::jsonb), driver_id, created_by_id FROM inventory.inventory_stock_movements_out WHERE id = $1`, id).
			Scan(&header.ID, &header.Number, &header.Datetime, &header.VehicleOutDatetime, &header.TransactingPartyID, &header.VehicleType, &header.VehicleNumber, &header.References, &header.DriverID, &header.CreatedByID)
	default:
		err = pool.QueryRow(ctx, `SELECT id, number, datetime, vehicle_out_datetime, transacting_party_id, vehicle_type, vehicle_number, COALESCE("references", '[]'::jsonb), driver_id, delivery_challan, created_by_id FROM inventory.inventory_stock_movements_in WHERE id = $1`, id).
			Scan(&header.ID, &header.Number, &header.Datetime, &header.VehicleOutDatetime, &header.TransactingPartyID, &header.VehicleType, &header.VehicleNumber, &header.References, &header.DriverID, &header.DeliveryChallan, &header.CreatedByID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return movementHeader{}, false, nil
	}
	if err != nil {
		return movementHeader{}, false, err
	}
	return header, true, nil
}

func movementFields(ctx context.Context, app *core.App, pool *pgxpool.Pool, header movementHeader) []fragments.Field {
	loc := usersLib.Location(app, ctx)
	fields := []fragments.Field{
		{Label: "Number", Value: header.Number},
		{Label: "Kind", Value: kindLabel(header.Kind)},
		{Label: "Datetime", Value: formatPDFTime(header.Datetime, loc)},
		{Label: "Transacting party", Value: customerName(ctx, app, header.TransactingPartyID), Href: customerHref(ctx, app, header.TransactingPartyID)},
	}
	if header.Kind != kindProcess {
		if header.VehicleOutDatetime != nil {
			fields = append(fields, fragments.Field{Label: "Vehicle out", Value: formatPDFTime(*header.VehicleOutDatetime, loc)})
		}
		fields = append(fields,
			fragments.Field{Label: "Vehicle type", Value: deref(header.VehicleType)},
			fragments.Field{Label: "Vehicle number", Value: deref(header.VehicleNumber)},
		)
		if header.DriverID != nil {
			fields = append(fields, fragments.Field{Label: "Driver", Value: contactName(ctx, app, *header.DriverID), Href: externalPath(app, "contacts", "detail", "id", strconv.FormatInt(*header.DriverID, 10))})
		}
	}
	for _, ref := range financecommon.NormalizeReferences(header.References) {
		fields = append(fields, fragments.Field{Label: ref[0], Value: ref[1]})
	}
	if header.DeliveryChallan != nil {
		fields = append(fields, fragments.Field{Label: "Delivery challan", Value: nodeName(ctx, app, *header.DeliveryChallan), Href: externalPath(app, "filesystem", "node", "id", strconv.FormatInt(*header.DeliveryChallan, 10))})
	}
	if header.CreatedByID != nil {
		fields = append(fields, fragments.Field{Label: "Created by", Value: userName(ctx, pool, *header.CreatedByID), Href: externalPath(app, "users", "user", "id", strconv.FormatInt(*header.CreatedByID, 10))})
	}
	return fields
}

func contactName(ctx context.Context, app *core.App, id int64) string {
	fn, ok := app.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact")
	if !ok || fn == nil {
		return fmt.Sprintf("#%d", id)
	}
	contact, err := fn(ctx, id)
	if err != nil || contact.Name == "" {
		return fmt.Sprintf("#%d", id)
	}
	return contact.Name
}

func nodeName(ctx context.Context, app *core.App, id int64) string {
	fn, ok := app.GetItem[filesystem.GetNodeFunc]("filesystem", "services", "get_node")
	if !ok || fn == nil {
		return fmt.Sprintf("#%d", id)
	}
	info, found, err := fn(ctx, id)
	if err != nil || !found {
		return fmt.Sprintf("#%d", id)
	}
	return info.Name
}

func userName(ctx context.Context, pool *pgxpool.Pool, id int64) string {
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM users.users WHERE id = $1`, id).Scan(&name); err != nil || name == "" {
		return fmt.Sprintf("#%d", id)
	}
	return name
}

func stockMovementLines(ctx context.Context, pool *pgxpool.Pool, app *core.App, stockID int64) ([]fragments.LineRow, error) {
	rows, err := pool.Query(ctx, `
		SELECT kind, id, number, datetime, qty, qty_unit, qty_type, effect FROM (
			SELECT 'in' AS kind, m.id, m.number, m.datetime, l.qty, l.qty_unit, l.qty_type, 'In' AS effect
			FROM inventory.inventory_stock_movement_in_lines l JOIN inventory.inventory_stock_movements_in m ON m.id = l.movement_id
			WHERE l.stock_id = $1
			UNION ALL
			SELECT 'out', m.id, m.number, m.datetime, l.qty, l.qty_unit, l.qty_type, 'Out'
			FROM inventory.inventory_stock_movement_out_lines l JOIN inventory.inventory_stock_movements_out m ON m.id = l.movement_id
			WHERE l.stock_id = $1
			UNION ALL
			SELECT 'process', m.id, m.number, m.datetime, l.qty, l.qty_unit, l.qty_type, l.side
			FROM inventory.inventory_stock_movement_process_lines l JOIN inventory.inventory_stock_movements_process m ON m.id = l.movement_id
			WHERE l.stock_id = $1
		) t ORDER BY datetime DESC, id DESC`, stockID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []fragments.LineRow
	for rows.Next() {
		var kind, number, unit, ty, effect string
		var id int64
		var dt time.Time
		var qty formula.Decimal
		if err := rows.Scan(&kind, &id, &number, &dt, &qty, &unit, &ty, &effect); err != nil {
			return nil, err
		}
		lines = append(lines, fragments.LineRow{
			Href: routePath(app, nameMovement, "kind", kind, "id", strconv.FormatInt(id, 10)),
			Kind: kindLabel(kind), Number: number, Datetime: formatPDFTime(dt, usersLib.Location(app, ctx)), Qty: qty.String(), Unit: unit, QtyType: typeLabel(ty), Effect: effect,
		})
	}
	return lines, rows.Err()
}

func buildMovementPDF(ctx context.Context, app *core.App, pool *pgxpool.Pool, header movementHeader, override preferences, tmplOverride string) (pdfView, error) {
	prefs, err := loadPreferences(ctx, pool)
	if err != nil {
		return pdfView{}, err
	}
	if override.CompanyName != "" || override.MovementInTemplate != "" || override.MovementOutTemplate != "" {
		prefs = override
	}
	lines, err := movementLinesForPDF(ctx, pool, header.Kind, header.ID)
	if err != nil {
		return pdfView{}, err
	}
	doc := pdfDoc{
		Number: header.Number, Datetime: formatPDFTime(header.Datetime, usersLib.Location(app, ctx)), MovementType: kindLabel(header.Kind),
		Customer: customerParty(ctx, app, header.TransactingPartyID), Driver: driverParty(ctx, app, header.DriverID),
		VehicleType: deref(header.VehicleType), VehicleNumber: deref(header.VehicleNumber),
		References: financecommon.NormalizeReferences(header.References), Lines: lines,
	}
	applyPrefs(&doc, prefs)
	source, assets, err := renderTypst(ctx, app, templateFor(prefs, header.Kind, tmplOverride), doc)
	if err != nil {
		return pdfView{}, err
	}
	return pdfView{Title: header.Number + " PDF", Filename: pdfFilename(header.Number), Source: source, Assets: assets}, nil
}

func movementFormFromHeader(ctx context.Context, app *core.App, pool *pgxpool.Pool, header movementHeader) fragments.FormView {
	loc := usersLib.Location(app, ctx)
	lines := loadFormLines(ctx, pool, header.Kind, header.ID, "")
	names, _ := stockNames(ctx, pool, lineStockIDs(lines))
	form := fragments.FormView{
		Kind: header.Kind, Number: header.Number, Datetime: formatDatetimeLocal(header.Datetime, loc),
		TransactingPartyID: strconv.FormatInt(header.TransactingPartyID, 10), TransactingPartyDisplay: customerName(ctx, app, header.TransactingPartyID),
		VehicleType: deref(header.VehicleType), VehicleNumber: deref(header.VehicleNumber), ReferencesJSON: financecommon.MarshalReferencesJSON(header.References),
		DriverID: idString(header.DriverID), ChallanID: idString(header.DeliveryChallan),
		LinesJSON: defaultMovementLinesJSON(), InputsJSON: defaultMovementLinesJSON(), OutputsJSON: defaultMovementLinesJSON(),
	}
	if header.VehicleOutDatetime != nil {
		form.VehicleOut = formatDatetimeLocal(*header.VehicleOutDatetime, loc)
	}
	if header.DriverID != nil {
		form.DriverDisplay = contactName(ctx, app, *header.DriverID)
	}
	if header.DeliveryChallan != nil {
		form.ChallanDisplay = nodeName(ctx, app, *header.DeliveryChallan)
	}
	if header.Kind == kindProcess {
		inputs := loadFormLines(ctx, pool, header.Kind, header.ID, sideInput)
		outputs := loadFormLines(ctx, pool, header.Kind, header.ID, sideOutput)
		inNames, _ := stockNames(ctx, pool, lineStockIDs(inputs))
		outNames, _ := stockNames(ctx, pool, lineStockIDs(outputs))
		form.InputsJSON = linesFormJSON(inputs, inNames)
		form.OutputsJSON = linesFormJSON(outputs, outNames)
	} else {
		form.LinesJSON = linesFormJSON(lines, names)
	}
	if header.Kind == kindOut {
		form.InItems = sourceItems(ctx, pool, header.ID, true)
		form.ProcessItems = sourceItems(ctx, pool, header.ID, false)
	}
	return form
}

func loadFormLines(ctx context.Context, pool *pgxpool.Pool, kind string, id int64, side string) []formLine {
	table := "inventory.inventory_stock_movement_in_lines"
	if kind == kindOut {
		table = "inventory.inventory_stock_movement_out_lines"
	}
	if kind == kindProcess {
		table = "inventory.inventory_stock_movement_process_lines"
	}
	query := `SELECT id, stock_id, qty, qty_unit, qty_type FROM ` + table + ` WHERE movement_id = $1`
	args := []any{id}
	if side != "" {
		query += ` AND side = $2`
		args = append(args, side)
	}
	query += ` ORDER BY id`
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var lines []formLine
	for rows.Next() {
		var line formLine
		if err := rows.Scan(&line.ID, &line.StockID, &line.Qty, &line.QtyUnit, &line.QtyType); err != nil {
			return lines
		}
		lines = append(lines, line)
	}
	return lines
}

func lineStockIDs(lines []formLine) []int64 {
	ids := make([]int64, 0, len(lines))
	for _, line := range lines {
		ids = append(ids, line.StockID)
	}
	return ids
}

func sourceItems(ctx context.Context, pool *pgxpool.Pool, outID int64, ins bool) string {
	query := `SELECT i.id, i.number FROM inventory.inventory_stock_movement_out_ins s JOIN inventory.inventory_stock_movements_in i ON i.id = s.in_id WHERE s.out_id = $1`
	if !ins {
		query = `SELECT p.id, p.number FROM inventory.inventory_stock_movement_out_processes s JOIN inventory.inventory_stock_movements_process p ON p.id = s.process_id WHERE s.out_id = $1`
	}
	rows, err := pool.Query(ctx, query, outID)
	if err != nil {
		return "[]"
	}
	defer rows.Close()
	type item struct {
		Key   string `json:"Key"`
		Value string `json:"Value"`
	}
	var items []item
	for rows.Next() {
		var id int64
		var number string
		if err := rows.Scan(&id, &number); err != nil {
			break
		}
		items = append(items, item{Key: strconv.FormatInt(id, 10), Value: number})
	}
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func preferencesFromValues(vals map[string][]string) preferences {
	p, _ := preferencesFromValuesErr(vals)
	return p
}

func preferencesFromValuesErr(vals map[string][]string) (preferences, error) {
	get := func(k string) string {
		if len(vals[k]) == 0 {
			return ""
		}
		return vals[k][0]
	}
	p := preferences{
		MovementNumberFormat: get("movement_number_format"), CompanyName: get("company_name"), CompanyAddress: get("company_address"),
		CompanyPhone: pgdb.PhoneNumber(get("company_phone")), CompanyEmail: get("company_email"), CompanyGSTIN: get("company_gstin"),
		Terms: get("terms_and_conditions"), MovementInTemplate: get("movement_in_template"), MovementOutTemplate: get("movement_out_template"),
	}
	if id := parsePositiveInt64(get("logo_vnode_id")); id > 0 {
		p.LogoVNodeID = &id
	}
	if id := parsePositiveInt64(get("signature_vnode_id")); id > 0 {
		p.SignatureVNodeID = &id
	}
	refs, err := financecommon.ParseReferencesJSON(get("default_references"))
	if err != nil {
		return p, fmt.Errorf("default_references must be valid JSON")
	}
	p.DefaultReferences = refs
	return p, nil
}

func preferencesForm(ctx context.Context, app *core.App, prefs preferences, errText string) fragments.FormView {
	var logoDisplay, signatureDisplay string
	if prefs.LogoVNodeID != nil && *prefs.LogoVNodeID > 0 {
		logoDisplay = nodeName(ctx, app, *prefs.LogoVNodeID)
	}
	if prefs.SignatureVNodeID != nil && *prefs.SignatureVNodeID > 0 {
		signatureDisplay = nodeName(ctx, app, *prefs.SignatureVNodeID)
	}
	fileHref := externalPath(app, "filesystem", "file_select")
	return fragments.FormView{
		Title: "Inventory preferences", Action: routePath(app, namePrefsSubmit), Error: errText,
		NumberFormat: prefs.MovementNumberFormat, CompanyName: prefs.CompanyName, CompanyAddress: prefs.CompanyAddress,
		CompanyPhone: string(prefs.CompanyPhone), CompanyEmail: prefs.CompanyEmail, CompanyGSTIN: prefs.CompanyGSTIN, Terms: prefs.Terms,
		LogoID: idString(prefs.LogoVNodeID), LogoDisplay: logoDisplay, LogoHref: webcomponents.AppendQuery(fileHref, "for", "logo"),
		SignatureID: idString(prefs.SignatureVNodeID), SignatureDisplay: signatureDisplay, SignatureHref: webcomponents.AppendQuery(fileHref, "for", "signature"),
		InTemplate: prefs.MovementInTemplate, OutTemplate: prefs.MovementOutTemplate,
		DefaultReferencesJSON: financecommon.MarshalReferencesJSON(prefs.DefaultReferences),
	}
}

func stockFormView(form fragments.FormView) fragments.FormView {
	form.LengthUnits = formula.UnitsForType(formula.TypeLength)
	form.WeightUnits = formula.UnitsForType(formula.TypeWeight)
	return form
}

func movementFormView(app *core.App, form fragments.FormView) fragments.FormView {
	form.TransactingPartyHref = webcomponents.AppendQuery(externalPath(app, "transacting_party", "select"), "for", "transacting_party")
	form.DriverHref = webcomponents.AppendQuery(externalPath(app, "contacts", "select"), "for", "driver")
	form.ChallanHref = webcomponents.AppendQuery(externalPath(app, "filesystem", "file_select"), "for", "challan")
	form.StockHref = routePath(app, nameStockPick)
	form.InHref = webcomponents.AppendQuery(routePath(app, nameInPick)+"?multi=1", "for", "in_sources")
	form.ProcessHref = webcomponents.AppendQuery(routePath(app, nameProcessPick)+"?multi=1", "for", "process_sources")
	form.InCreateHref = routePath(app, nameMovementCreate, "kind", kindIn)
	form.ProcessCreateHref = routePath(app, nameMovementCreate, "kind", kindProcess)
	form.InSelectedHref = routePath(app, nameInSelected)
	form.ProcessSelectedHref = routePath(app, nameProcessSelected)
	if form.ReferencesJSON == "" {
		form.ReferencesJSON = "[]"
	}
	if form.LinesJSON == "" {
		form.LinesJSON = defaultMovementLinesJSON()
	}
	if form.InputsJSON == "" {
		form.InputsJSON = defaultMovementLinesJSON()
	}
	if form.OutputsJSON == "" {
		form.OutputsJSON = defaultMovementLinesJSON()
	}
	if form.InItems == "" {
		form.InItems = "[]"
	}
	if form.ProcessItems == "" {
		form.ProcessItems = "[]"
	}
	return form
}

func createAction(app *core.App, kind string) string {
	switch kind {
	case kindOut:
		return routePath(app, nameCreateOut)
	case kindProcess:
		return routePath(app, nameCreateProcess)
	default:
		return routePath(app, nameCreateIn)
	}
}

func editAction(app *core.App, kind string, id int64) string {
	return routePath(app, nameEditSubmit, "kind", kind, "id", strconv.FormatInt(id, 10))
}

func movementTable(kind string) string {
	switch kind {
	case kindOut:
		return "inventory.inventory_stock_movements_out"
	case kindProcess:
		return "inventory.inventory_stock_movements_process"
	default:
		return "inventory.inventory_stock_movements_in"
	}
}

// luceneWhere compiles a Lucene filter string into an "id IN (...)" subquery so
// list endpoints keep explicit SELECT column lists and joins.
func luceneWhere(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, q string) (string, []any, string) {
	if strings.TrimSpace(q) == "" {
		return "TRUE", nil, ""
	}
	pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
	if err != nil {
		return "TRUE", nil, err.Error()
	}
	idField, ok := model.Field("id")
	if !ok {
		return "TRUE", nil, "id field missing"
	}
	subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
	if err != nil {
		return "TRUE", nil, err.Error()
	}
	return fmt.Sprintf("id IN (%s)", subSQL), subArgs, ""
}

func schemaOf(model *pgdb.Model) string {
	schema, err := model.LuceneSchema()
	if err != nil {
		return ""
	}
	return schema
}

func moduleCrumbs(app *core.App, current string) []fragments.Crumb {
	crumbs := []fragments.Crumb{{Label: "Inventory", Href: routePath(app, nameStocks)}}
	if current != "" && current != "Stocks" {
		crumbs = append(crumbs, fragments.Crumb{Label: current})
	}
	if current == "Stocks" {
		crumbs[0].Href = ""
		crumbs[0].Label = "Inventory"
	}
	return crumbs
}

func moduleSidebar(app *core.App, active string) fragments.SidebarView {
	return fragments.SidebarView{Sections: []fragments.SidebarSection{{
		Title: "Inventory",
		Items: []fragments.SidebarItem{
			{Title: "Stocks", Href: routePath(app, nameStocks), Active: active == "stocks"},
			{
				Title: "Stock Movements",
				Open:  active == "movements_in" || active == "movements_out" || active == "movements_process",
				Children: []fragments.SidebarItem{
					{Title: "Stock In", Href: routePath(app, nameMovementsIn), Active: active == "movements_in"},
					{Title: "Stock Out", Href: routePath(app, nameMovementsOut), Active: active == "movements_out"},
					{Title: "Stock Process", Href: routePath(app, nameMovementsProcess), Active: active == "movements_process"},
				},
			},
			{Title: "Preferences", Href: routePath(app, namePrefs), Active: active == "preferences"},
		},
	}}}
}

func detailSidebar(app *core.App, title, href string) fragments.SidebarView {
	current := fragments.SidebarView{Sections: []fragments.SidebarSection{{
		Title: title,
		Items: []fragments.SidebarItem{{Title: "Detail", Href: href, Active: true}},
	}}}
	parent := moduleSidebar(app, "")
	current.Sections = append(current.Sections, parent.Sections...)
	return current
}
