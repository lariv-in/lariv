package lib

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_taxes/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var taxColSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "percentage", Label: "Percentage"},
	{Key: "tax_type", Label: "Type"},
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryTaxesTable(app, w, r, false)
}

func multiSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryTaxesTable(app, w, r, true)
}

func queryTaxesTable(app *core.App, w http.ResponseWriter, r *http.Request, picker bool) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "queryTaxesTable pool", err)
		return
	}
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "tax")
	if !ok || m == nil {
		internalError(w, "queryTaxesTable model", errors.New("tax model not found"))
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	multi := vals.Get("multi") == "1"
	sortParam := strings.TrimSpace(vals.Get("sort"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), taxColSpecs)

	whereSQL := "TRUE"
	var args []any
	var filterErr string
	if q != "" {
		pred, err := m.EvaluateLuceneQuery(r.Context(), pool, q)
		if err != nil {
			filterErr = err.Error()
		} else if idField, ok := m.Field("id"); ok {
			subSQL, subArgs, err := m.Select(idField).Where(pred).SQL()
			if err != nil {
				filterErr = err.Error()
			} else {
				whereSQL = fmt.Sprintf("id IN (%s)", subSQL)
				args = subArgs
			}
		}
	}

	var total int
	if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, m.TableIdent(), whereSQL), args...).Scan(&total); err != nil {
		internalError(w, "queryTaxesTable count", err)
		return
	}
	pages := (total + size - 1) / size
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	rows, err := pool.Query(r.Context(),
		fmt.Sprintf(`SELECT id, name, percentage, tax_type::text FROM %s WHERE %s ORDER BY name ASC, id ASC LIMIT $%d OFFSET $%d`, m.TableIdent(), whereSQL, len(args)+1, len(args)+2),
		append(args, size, offset)...,
	)
	if err != nil {
		internalError(w, "queryTaxesTable query", err)
		return
	}
	defer rows.Close()

	var tableRows []fragments.TaxRow
	for rows.Next() {
		var id int64
		var name, kind string
		var pct formula.Decimal
		if err := rows.Scan(&id, &name, &pct, &kind); err != nil {
			internalError(w, "queryTaxesTable scan", err)
			return
		}
		tableRows = append(tableRows, fragments.TaxRow{
			IDText:     formatID(id),
			Href:       routePath(app, nameDetail, "id", formatID(id)),
			Name:       name,
			Percentage: pct.String(),
			TaxType:    kind,
		})
	}
	if err := rows.Err(); err != nil {
		internalError(w, "queryTaxesTable rows", err)
		return
	}

	if picker {
		action := routePath(app, nameSelect)
		prev, next := buildPaginationHrefs(action, page, pages, q, "", cols)
		renderPage(app, w, r, fragments.Page{
			Title: "Select Taxes",
			Main: fragments.PickerPage(fragments.PickerView{
				Title:      "Select Taxes",
				StorageKey: "finance-taxes-picker",
				Action:     action,
				ForID:      forID,
				Multi:      multi,
				Query:      q,
				Schema:     luceneSchema(app),
				CreateHref: routePath(app, nameCreate),
				Error:      filterErr,
				Columns:    cols,
				Enabled:    enabled,
				Rows:       tableRows,
				Page:       page,
				Pages:      pages,
				PrevHref:   prev,
				NextHref:   next,
			}),
		})
		return
	}

	action := routePath(app, nameList)
	prev, next := buildPaginationHrefs(action, page, pages, q, sortParam, cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Taxes",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Taxes"}},
		Sidebar: accountingSidebar(app),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Taxes",
			StorageKey: "finance-taxes-list",
			Action:     action,
			Query:      q,
			Schema:     luceneSchema(app),
			Sort:       sortParam,
			CreateHref: routePath(app, nameCreate),
			Error:      filterErr,
			Columns:    cols,
			Enabled:    enabled,
			Rows:       tableRows,
			Page:       page,
			Pages:      pages,
			PrevHref:   prev,
			NextHref:   next,
		}),
	})
}

func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "detailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var t Tax
	var kind string
	err = pool.QueryRow(r.Context(), `SELECT id, name, percentage, tax_type::text FROM finance_taxes.taxes WHERE id = $1`, id).
		Scan(&t.ID, &t.Name, &t.Percentage, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "detailPage query", err)
		return
	}
	t.TaxType = TaxKind(kind)

	rows, err := pool.Query(r.Context(), `
		SELECT journal_id, account_id, formula FROM finance_taxes.tax_journal_entry_item_templates WHERE tax_id = $1 ORDER BY id`, id)
	if err != nil {
		internalError(w, "detailPage templates", err)
		return
	}
	defer rows.Close()
	var jid int64
	var specs []financecommon.TemplateLineSpec
	var acctIDs []int64
	for rows.Next() {
		var j int64
		var l financecommon.TemplateLineSpec
		if err := rows.Scan(&j, &l.AccountID, &l.Formula); err != nil {
			internalError(w, "detailPage scan", err)
			return
		}
		if jid == 0 {
			jid = j
		}
		specs = append(specs, l)
		acctIDs = append(acctIDs, l.AccountID)
	}
	acctLabels := map[int64]string{}
	if fn, ok := app.GetItem[financeaccounts.AccountLabelsFunc]("finance_accounts", "services", "account_labels"); ok && fn != nil {
		if m, err := fn(r.Context(), acctIDs); err == nil {
			acctLabels = m
		}
	}
	journalName := ""
	if jid > 0 {
		if fn, ok := app.GetItem[financeaccounts.JournalLabelsFunc]("finance_accounts", "services", "journal_labels"); ok && fn != nil {
			if m, err := fn(r.Context(), []int64{jid}); err == nil {
				journalName = m[jid]
			}
		}
	}
	var linesText []string
	for _, l := range specs {
		lbl := acctLabels[l.AccountID]
		if lbl == "" {
			lbl = fmt.Sprintf("Account #%d", l.AccountID)
		}
		linesText = append(linesText, fmt.Sprintf("%s: %s", lbl, l.Formula))
	}

	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   t.Name,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Taxes", Href: routePath(app, nameList)}, {Label: t.Name}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:        t.Name,
			Name:         t.Name,
			Percentage:   t.Percentage.String(),
			TaxType:      string(t.TaxType),
			JournalName:  journalName,
			TemplateText: strings.Join(linesText, "\n"),
			EditHref:     routePath(app, nameEdit, "id", idStr),
			DeleteHref:   routePath(app, nameDelete, "id", idStr),
		}),
	})
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Tax",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
		Main: fragments.TaxForm(fragments.FormView{
			Title:         "New Tax",
			Action:        routePath(app, nameCreateSubmit),
			Submit:        "Create",
			Cancel:        routePath(app, nameList),
			TaxType:       string(TaxKindLevied),
			JournalPicker: "/dashboard/finance/journals/select",
			LinesJSON:     "[]",
		}),
	})
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	pctStr := strings.TrimSpace(vals.Get("percentage"))
	kindStr := strings.TrimSpace(vals.Get("tax_type"))
	journalID := parsePositiveInt64(vals.Get("journal_id"))
	linesRaw := strings.TrimSpace(vals.Get("lines"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Tax",
			Sidebar: accountingSidebar(app),
			Main: fragments.TaxForm(fragments.FormView{
				Title:         "New Tax",
				Action:        routePath(app, nameCreateSubmit),
				Submit:        "Create",
				Cancel:        routePath(app, nameList),
				Error:         msg,
				Name:          name,
				Percentage:    pctStr,
				TaxType:       kindStr,
				JournalID:     vals.Get("journal_id"),
				JournalPicker: "/dashboard/finance/journals/select",
				LinesJSON:     linesRaw,
			}),
		})
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	pct, err := formula.ParseDecimal(pctStr)
	if err != nil || pct.Sign() < 0 {
		renderErr("Percentage must be a non-negative decimal.")
		return
	}
	kind, err := ParseTaxKind(kindStr)
	if err != nil {
		renderErr(err.Error())
		return
	}
	lines, err := financecommon.ParseTemplateLines(linesRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if len(lines) > 0 {
		if journalID <= 0 {
			renderErr("Journal is required when template lines are provided.")
			return
		}
		if err := financecommon.ValidateTemplateLines(lines, taxFormulaSchema); err != nil {
			renderErr(err.Error())
			return
		}
		if kind == TaxKindLevied {
			sampleVals := formula.VariableValues{
				"base":       {Kind: formula.TypeDecimal, Value: formula.DecimalFromInt(100), Unit: "None"},
				"percentage": {Kind: formula.TypePercent, Value: pct, Unit: "%"},
			}
			if _, err := financecommon.EvaluateTemplateLines(lines, taxFormulaSchema, sampleVals, true); err != nil {
				renderErr(err.Error())
				return
			}
		}
		acctIDs := make([]int64, 0, len(lines))
		for _, l := range lines {
			acctIDs = append(acctIDs, l.AccountID)
		}
		if err := ensureLeafAccounts(app, r.Context(), acctIDs); err != nil {
			renderErr(err.Error())
			return
		}
	}

	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "createSubmit pool", err)
		return
	}
	tx, err := pool.Begin(r.Context())
	if err != nil {
		internalError(w, "createSubmit tx", err)
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var id int64
	err = tx.QueryRow(r.Context(), `
		INSERT INTO finance_taxes.taxes (created_at, updated_at, name, percentage, tax_type)
		VALUES (now(), now(), $1, $2, $3::finance_taxes.tax_kind) RETURNING id`,
		name, pct.NumericValue(), string(kind),
	).Scan(&id)
	if err != nil {
		renderErr(err.Error())
		return
	}
	for _, l := range lines {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO finance_taxes.tax_journal_entry_item_templates (created_at, updated_at, tax_id, journal_id, account_id, formula)
			VALUES (now(), now(), $1, $2, $3, $4)`, id, journalID, l.AccountID, l.Formula); err != nil {
			renderErr(err.Error())
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		internalError(w, "createSubmit commit", err)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, "id", formatID(id)), http.StatusSeeOther)
}

func editForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "editForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var t Tax
	var kind string
	err = pool.QueryRow(r.Context(), `SELECT id, name, percentage, tax_type::text FROM finance_taxes.taxes WHERE id = $1`, id).
		Scan(&t.ID, &t.Name, &t.Percentage, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "editForm query", err)
		return
	}
	rows, err := pool.Query(r.Context(), `
		SELECT journal_id, account_id, formula FROM finance_taxes.tax_journal_entry_item_templates WHERE tax_id = $1 ORDER BY id`, id)
	if err != nil {
		internalError(w, "editForm templates", err)
		return
	}
	defer rows.Close()
	var jid int64
	var specs []financecommon.TemplateLineSpec
	for rows.Next() {
		var j int64
		var l financecommon.TemplateLineSpec
		if err := rows.Scan(&j, &l.AccountID, &l.Formula); err != nil {
			internalError(w, "editForm scan", err)
			return
		}
		if jid == 0 {
			jid = j
		}
		specs = append(specs, l)
	}
	linesJSON, _ := json.Marshal(specs)
	if len(specs) == 0 {
		linesJSON = []byte("[]")
	}
	jidStr := ""
	if jid > 0 {
		jidStr = formatID(jid)
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Tax",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
		Main: fragments.TaxForm(fragments.FormView{
			Title:         "Edit Tax",
			Action:        routePath(app, nameEditSubmit, "id", idStr),
			Submit:        "Save",
			Cancel:        routePath(app, nameDetail, "id", idStr),
			Name:          t.Name,
			Percentage:    t.Percentage.String(),
			TaxType:       kind,
			JournalID:     jidStr,
			JournalPicker: "/dashboard/finance/journals/select",
			LinesJSON:     string(linesJSON),
		}),
	})
}

func editSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	pctStr := strings.TrimSpace(vals.Get("percentage"))
	kindStr := strings.TrimSpace(vals.Get("tax_type"))
	journalID := parsePositiveInt64(vals.Get("journal_id"))
	linesRaw := strings.TrimSpace(vals.Get("lines"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Tax",
			Sidebar: accountingSidebar(app),
			Main: fragments.TaxForm(fragments.FormView{
				Title:         "Edit Tax",
				Action:        routePath(app, nameEditSubmit, "id", idStr),
				Submit:        "Save",
				Cancel:        routePath(app, nameDetail, "id", idStr),
				Error:         msg,
				Name:          name,
				Percentage:    pctStr,
				TaxType:       kindStr,
				JournalID:     vals.Get("journal_id"),
				JournalPicker: "/dashboard/finance/journals/select",
				LinesJSON:     linesRaw,
			}),
		})
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	pct, err := formula.ParseDecimal(pctStr)
	if err != nil || pct.Sign() < 0 {
		renderErr("Percentage must be a non-negative decimal.")
		return
	}
	kind, err := ParseTaxKind(kindStr)
	if err != nil {
		renderErr(err.Error())
		return
	}
	lines, err := financecommon.ParseTemplateLines(linesRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if len(lines) > 0 {
		if journalID <= 0 {
			renderErr("Journal is required when template lines are provided.")
			return
		}
		if err := financecommon.ValidateTemplateLines(lines, taxFormulaSchema); err != nil {
			renderErr(err.Error())
			return
		}
		if kind == TaxKindLevied {
			sampleVals := formula.VariableValues{
				"base":       {Kind: formula.TypeDecimal, Value: formula.DecimalFromInt(100), Unit: "None"},
				"percentage": {Kind: formula.TypePercent, Value: pct, Unit: "%"},
			}
			if _, err := financecommon.EvaluateTemplateLines(lines, taxFormulaSchema, sampleVals, true); err != nil {
				renderErr(err.Error())
				return
			}
		}
		acctIDs := make([]int64, 0, len(lines))
		for _, l := range lines {
			acctIDs = append(acctIDs, l.AccountID)
		}
		if err := ensureLeafAccounts(app, r.Context(), acctIDs); err != nil {
			renderErr(err.Error())
			return
		}
	}

	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "editSubmit pool", err)
		return
	}
	tx, err := pool.Begin(r.Context())
	if err != nil {
		internalError(w, "editSubmit tx", err)
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	tag, err := tx.Exec(r.Context(), `
		UPDATE finance_taxes.taxes SET updated_at = now(), name = $1, percentage = $2, tax_type = $3::finance_taxes.tax_kind WHERE id = $4`,
		name, pct.NumericValue(), string(kind), id)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM finance_taxes.tax_journal_entry_item_templates WHERE tax_id = $1`, id); err != nil {
		renderErr(err.Error())
		return
	}
	for _, l := range lines {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO finance_taxes.tax_journal_entry_item_templates (created_at, updated_at, tax_id, journal_id, account_id, formula)
			VALUES (now(), now(), $1, $2, $3, $4)`, id, journalID, l.AccountID, l.Formula); err != nil {
			renderErr(err.Error())
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		internalError(w, "editSubmit commit", err)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, "id", idStr), http.StatusSeeOther)
}

func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Tax",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
		Main: fragments.DeleteForm(fragments.DeleteView{
			Title:   "Delete Tax",
			Message: "Delete this tax? Taxes referenced by products, invoices, or purchases cannot be deleted.",
			Action:  routePath(app, nameDeleteSubmit, "id", idStr),
			Cancel:  routePath(app, nameDetail, "id", idStr),
		}),
	})
}

func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "deleteSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	tag, err := pool.Exec(r.Context(), `DELETE FROM finance_taxes.taxes WHERE id = $1`, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Tax",
			Sidebar: accountingSidebar(app),
			Main: fragments.DeleteForm(fragments.DeleteView{
				Title:   "Delete Tax",
				Message: "Delete this tax?",
				Action:  routePath(app, nameDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameDetail, "id", idStr),
				Error:   err.Error(),
			}),
		})
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
}
