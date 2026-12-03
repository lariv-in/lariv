package lib

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var currencyColSpecs = []webcomponents.ColumnSpec{
	{Key: "code", Label: "Code"},
	{Key: "name", Label: "Name"},
	{Key: "symbol", Label: "Symbol"},
	{Key: "minor_unit", Label: "Minor Unit"},
}

func currenciesListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryCurrenciesTable(app, w, r, false)
}

func currencySelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryCurrenciesTable(app, w, r, true)
}

func queryCurrenciesTable(app *core.App, w http.ResponseWriter, r *http.Request, picker bool) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "currencies pool", err)
		return
	}
	m, err := modelByName(app, "currency")
	if err != nil {
		internalError(w, "currencies model", err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), currencyColSpecs)

	whereSQL := "TRUE"
	var args []any
	var filterErr string
	if q != "" {
		clause, qArgs, err := luceneIDClause(r.Context(), pool, m, q, "id", 0)
		if err != nil {
			filterErr = err.Error()
		} else {
			whereSQL = clause
			args = qArgs
		}
	}

	var total int
	if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, m.TableIdent(), whereSQL), args...).Scan(&total); err != nil {
		internalError(w, "currencies count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	rows, err := pool.Query(r.Context(),
		fmt.Sprintf(`SELECT id, code, name, symbol, minor_unit FROM %s WHERE %s ORDER BY code ASC LIMIT $%d OFFSET $%d`, m.TableIdent(), whereSQL, len(args)+1, len(args)+2),
		append(args, size, offset)...,
	)
	if err != nil {
		internalError(w, "currencies query", err)
		return
	}
	defer rows.Close()

	var tableRows []fragments.TableRow
	for rows.Next() {
		var id int64
		var code, minor int32
		var name, symbol string
		if err := rows.Scan(&id, &code, &name, &symbol, &minor); err != nil {
			internalError(w, "currencies scan", err)
			return
		}
		idStr := formatID(id)
		row := fragments.TableRow{
			IDText: idStr,
			Href:   routePath(app, nameCurrencyDetail, "id", idStr),
			Title:  fmt.Sprintf("%s (%s)", name, symbol),
			Cells:  []string{strconv.Itoa(int(code)), name, symbol, strconv.Itoa(int(minor))},
		}
		if !picker {
			row.EditHref = routePath(app, nameCurrencyEdit, "id", idStr)
			row.DeleteHref = routePath(app, nameCurrencyDelete, "id", idStr)
		}
		tableRows = append(tableRows, row)
	}
	headers := []fragments.Column{
		{Key: "code", Label: "Code"},
		{Key: "name", Label: "Name"},
		{Key: "symbol", Label: "Symbol"},
		{Key: "minor_unit", Label: "Minor Unit"},
	}
	if picker {
		action := routePath(app, nameCurrencySelect)
		pageBase := webcomponents.PickerBase(action, vals)
		prev, next := buildPaginationHrefs(pageBase, page, pages, size, q, "", cols)
		renderPage(app, w, r, fragments.Page{
			Title: "Select Currency",
			Modal: true,
			Main: fragments.PickerPage(fragments.PickerView{
				Title:      "Select Currency",
				StorageKey: "finance-currencies-picker",
				Action:     action,
				ForID:      forID,
				Query:      q,
				Schema:     luceneSchema(app, "currency"),
				CreateHref: webcomponents.AppendQuery(routePath(app, nameCurrencyCreate), "for", webcomponents.SanitizeForID(forID)),
				Error:      filterErr,
				Columns:    cols,
				Enabled:    enabled,
				ColHeaders: headers,
				Rows:       tableRows,
				Page:       page,
				PageSize:   size,
				Pages:      pages,
				PrevHref:   prev,
				NextHref:   next,
				EmptyText:  "No currencies match.",
			}),
		})
		return
	}

	action := routePath(app, nameCurrenciesList)
	prev, next := buildPaginationHrefs(action, page, pages, size, q, "", cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Currencies",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Currencies"}},
		Sidebar: accountingSidebar(app, "currencies"),
		Main: fragments.ListPage(fragments.ListView{
			Title:       "Currencies",
			StorageKey:  "finance-currencies-list",
			Action:      action,
			Query:       q,
			Schema:      luceneSchema(app, "currency"),
			CreateHref:  routePath(app, nameCurrencyCreate),
			CreateLabel: "New currency",
			Error:       filterErr,
			Columns:     cols,
			Enabled:     enabled,
			ColHeaders:  headers,
			Rows:        tableRows,
			Page:        page,
			PageSize:    size,
			Pages:       pages,
			PrevHref:    prev,
			NextHref:    next,
			EmptyText:   "No currencies match.",
		}),
	})
}

func currencyDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "currencyDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var c Currency
	err = pool.QueryRow(r.Context(), `SELECT id, code, name, symbol, minor_unit FROM finance_accounts.currencies WHERE id = $1`, id).
		Scan(&c.ID, &c.Code, &c.Name, &c.Symbol, &c.MinorUnit)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "currencyDetailPage query", err)
		return
	}
	idStr := formatID(id)
	listHref := routePath(app, nameCurrenciesList)
	renderPage(app, w, r, fragments.Page{
		Title:   c.Name,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Currencies", Href: listHref}, {Label: c.Name}},
		Sidebar: namedRecordSidebar(app, "currencies", recordTitle("Currency: ", c.Name, id), "Currency Detail", routePath(app, nameCurrencyDetail, "id", idStr)),
		Main: fragments.DetailPage(fragments.DetailView{
			Title: c.Name,
			Fields: []fragments.DetailField{
				{Label: "Code", Value: strconv.Itoa(int(c.Code))},
				{Label: "Name", Value: c.Name},
				{Label: "Symbol", Value: c.Symbol},
				{Label: "Minor Unit", Value: strconv.Itoa(int(c.MinorUnit))},
			},
			Actions: []fragments.DetailAction{
				{Label: "Edit", Href: routePath(app, nameCurrencyEdit, "id", idStr), Modal: true, Variant: "primary"},
			},
		}),
	})
}

func currencyCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Currency",
		Sidebar: accountingSidebar(app, "currencies"),
		Modal:   true,
		Main: fragments.CurrencyForm(fragments.CurrencyFormView{
			Title:     "New Currency",
			Action:    webcomponents.WithFor(routePath(app, nameCurrencyCreateSubmit), r),
			Submit:    "Create",
			Cancel:    routePath(app, nameCurrenciesList),
			Name:      webcomponents.PrefilledName("", r),
			MinorUnit: "2",
		}),
	})
}

func currencyCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "currencyCreateSubmit pool", err)
		return
	}
	vals := requestValues(r)
	codeStr := strings.TrimSpace(vals.Get("code"))
	name := strings.TrimSpace(vals.Get("name"))
	symbol := strings.TrimSpace(vals.Get("symbol"))
	minorStr := strings.TrimSpace(vals.Get("minor_unit"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Currency",
			Sidebar: accountingSidebar(app, "currencies"),
			Main: fragments.CurrencyForm(fragments.CurrencyFormView{
				Title:     "New Currency",
				Action:    webcomponents.WithFor(routePath(app, nameCurrencyCreateSubmit), r),
				Submit:    "Create",
				Cancel:    routePath(app, nameCurrenciesList),
				Error:     msg,
				Code:      codeStr,
				Name:      name,
				Symbol:    symbol,
				MinorUnit: minorStr,
			}),
		})
	}
	code, err := strconv.Atoi(codeStr)
	if err != nil || code <= 0 {
		renderErr("Code must be a positive integer.")
		return
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	minor, err := strconv.Atoi(minorStr)
	if err != nil || minor < 0 || minor > 6 {
		renderErr("Minor unit must be between 0 and 6.")
		return
	}
	var id int64
	err = pool.QueryRow(r.Context(), `
		INSERT INTO finance_accounts.currencies (created_at, updated_at, code, name, symbol, minor_unit)
		VALUES (now(), now(), $1, $2, $3, $4) RETURNING id`, code, name, symbol, minor).Scan(&id)
	if err != nil {
		renderErr(friendlyDBError(err))
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, formatID(id), name, routePath(app, nameCurrencyDetail, "id", formatID(id)), nil)
}

func currencyEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "currencyEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var c Currency
	err = pool.QueryRow(r.Context(), `SELECT id, code, name, symbol, minor_unit FROM finance_accounts.currencies WHERE id = $1`, id).
		Scan(&c.ID, &c.Code, &c.Name, &c.Symbol, &c.MinorUnit)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "currencyEditForm query", err)
		return
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Currency",
		Sidebar: namedRecordSidebar(app, "currencies", recordTitle("Currency: ", c.Name, id), "Currency Detail", routePath(app, nameCurrencyDetail, "id", formatID(id))),
		Modal:   true,
		Main: fragments.CurrencyForm(fragments.CurrencyFormView{
			Title:      "Edit Currency",
			Action:     routePath(app, nameCurrencyEditSubmit, "id", idStr),
			Submit:     "Save",
			DeleteHref: routePath(app, nameCurrencyDelete, "id", idStr),
			Code:       strconv.Itoa(int(c.Code)),
			Name:       c.Name,
			Symbol:     c.Symbol,
			MinorUnit:  strconv.Itoa(int(c.MinorUnit)),
		}),
	})
}

func currencyEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "currencyEditSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	vals := requestValues(r)
	codeStr := strings.TrimSpace(vals.Get("code"))
	name := strings.TrimSpace(vals.Get("name"))
	symbol := strings.TrimSpace(vals.Get("symbol"))
	minorStr := strings.TrimSpace(vals.Get("minor_unit"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Currency",
			Sidebar: namedRecordSidebar(app, "currencies", recordTitle("Currency: ", name, id), "Currency Detail", routePath(app, nameCurrencyDetail, "id", idStr)),
			Main: fragments.CurrencyForm(fragments.CurrencyFormView{
				Title:      "Edit Currency",
				Action:     routePath(app, nameCurrencyEditSubmit, "id", idStr),
				Submit:     "Save",
				DeleteHref: routePath(app, nameCurrencyDelete, "id", idStr),
				Error:      msg,
				Code:       codeStr,
				Name:       name,
				Symbol:     symbol,
				MinorUnit:  minorStr,
			}),
		})
	}
	code, err := strconv.Atoi(codeStr)
	if err != nil || code <= 0 {
		renderErr("Code must be a positive integer.")
		return
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	minor, err := strconv.Atoi(minorStr)
	if err != nil || minor < 0 || minor > 6 {
		renderErr("Minor unit must be between 0 and 6.")
		return
	}
	tag, err := pool.Exec(r.Context(), `
		UPDATE finance_accounts.currencies SET updated_at = now(), code = $1, name = $2, symbol = $3, minor_unit = $4 WHERE id = $5`,
		code, name, symbol, minor, id)
	if err != nil {
		renderErr(friendlyDBError(err))
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameCurrencyDetail, "id", idStr), http.StatusSeeOther)
}

func currencyDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Currency",
		Sidebar: namedRecordSidebar(app, "currencies", recordTitle("Currency: ", "", id), "Currency Detail", routePath(app, nameCurrencyDetail, "id", idStr)),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Delete Currency",
			Message: "Delete this currency? Currencies in use by journals or preferences cannot be deleted.",
			Action:  routePath(app, nameCurrencyDeleteSubmit, "id", idStr),
			Cancel:  routePath(app, nameCurrencyDetail, "id", idStr),
		}),
	})
}

func currencyDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "currencyDeleteSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	tag, err := pool.Exec(r.Context(), `DELETE FROM finance_accounts.currencies WHERE id = $1`, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Currency",
			Sidebar: namedRecordSidebar(app, "currencies", recordTitle("Currency: ", "", id), "Currency Detail", routePath(app, nameCurrencyDetail, "id", idStr)),
			Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
				Title:   "Delete Currency",
				Message: "Delete this currency?",
				Action:  routePath(app, nameCurrencyDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameCurrencyDetail, "id", idStr),
				Error:   err.Error(),
			}),
		})
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameCurrenciesList), http.StatusSeeOther)
}
