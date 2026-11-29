package lib

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var journalColSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "currency", Label: "Currency"},
	{Key: "is_active", Label: "Active"},
	{Key: "is_mutable", Label: "Mutable"},
}

func yesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

func journalsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryJournalsTable(app, w, r, false)
}

func journalSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryJournalsTable(app, w, r, true)
}

func queryJournalsTable(app *core.App, w http.ResponseWriter, r *http.Request, picker bool) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journals pool", err)
		return
	}
	m, err := modelByName(app, "journal")
	if err != nil {
		internalError(w, "journals model", err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), journalColSpecs)

	whereSQL := "TRUE"
	var args []any
	var filterErr string
	if q != "" {
		clause, qArgs, err := luceneIDClause(r.Context(), pool, m, q, "j.id", 0)
		if err != nil {
			filterErr = err.Error()
		} else {
			whereSQL = clause
			args = qArgs
		}
	}

	var total int
	if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s AS j WHERE %s`, m.TableIdent(), whereSQL), args...).Scan(&total); err != nil {
		internalError(w, "journals count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	rows, err := pool.Query(r.Context(), fmt.Sprintf(`
		SELECT j.id, j.name, c.symbol, j.is_active, j.is_mutable
		FROM finance_accounts.journals j
		JOIN finance_accounts.currencies c ON c.id = j.currency_id
		WHERE %s
		ORDER BY j.id ASC LIMIT $%d OFFSET $%d`, whereSQL, len(args)+1, len(args)+2),
		append(args, size, offset)...,
	)
	if err != nil {
		internalError(w, "journals query", err)
		return
	}
	defer rows.Close()

	var tableRows []fragments.TableRow
	for rows.Next() {
		var id int64
		var name, sym string
		var active, mutable bool
		if err := rows.Scan(&id, &name, &sym, &active, &mutable); err != nil {
			internalError(w, "journals scan", err)
			return
		}
		tableRows = append(tableRows, fragments.TableRow{
			IDText: formatID(id),
			Href:   routePath(app, nameJournalDetail, "id", formatID(id)),
			Title:  name,
			Cells:  []string{name, sym, yesNo(active), yesNo(mutable)},
		})
	}
	headers := []fragments.Column{
		{Key: "name", Label: "Name"},
		{Key: "currency", Label: "Currency"},
		{Key: "is_active", Label: "Active"},
		{Key: "is_mutable", Label: "Mutable"},
	}
	if picker {
		action := routePath(app, nameJournalSelect)
		prev, next := buildPaginationHrefs(action, page, pages, q, "", cols)
		renderPage(app, w, r, fragments.Page{
			Title: "Select Journal",
			Modal: true,
			Main: fragments.PickerPage(fragments.PickerView{
				Title:      "Select Journal",
				StorageKey: "finance-journals-picker",
				Action:     action,
				ForID:      forID,
				Query:      q,
				Schema:     luceneSchema(app, "journal"),
				CreateHref: webcomponents.AppendQuery(routePath(app, nameJournalCreate), "for", webcomponents.SanitizeForID(forID)),
				Error:      filterErr,
				Columns:    cols,
				Enabled:    enabled,
				ColHeaders: headers,
				Rows:       tableRows,
				Page:       page,
				Pages:      pages,
				PrevHref:   prev,
				NextHref:   next,
				EmptyText:  "No journals match.",
			}),
		})
		return
	}
	action := routePath(app, nameJournalsList)
	prev, next := buildPaginationHrefs(action, page, pages, q, "", cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Journals",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Journals"}},
		Sidebar: accountingSidebar(app, "journals"),
		Main: fragments.ListPage(fragments.ListView{
			Title:       "Journals",
			StorageKey:  "finance-journals-list",
			Action:      action,
			Query:       q,
			Schema:      luceneSchema(app, "journal"),
			CreateHref:  routePath(app, nameJournalCreate),
			CreateLabel: "New journal",
			Error:       filterErr,
			Columns:     cols,
			Enabled:     enabled,
			ColHeaders:  headers,
			Rows:        tableRows,
			Page:        page,
			Pages:       pages,
			PrevHref:    prev,
			NextHref:    next,
			EmptyText:   "No journals match.",
		}),
	})
}

func journalDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var j Journal
	var curName, curSym string
	err = pool.QueryRow(r.Context(), `
		SELECT j.id, j.name, j.is_active, j.is_mutable, j.currency_id, c.name, c.symbol
		FROM finance_accounts.journals j
		JOIN finance_accounts.currencies c ON c.id = j.currency_id
		WHERE j.id = $1`, id,
	).Scan(&j.ID, &j.Name, &j.IsActive, &j.IsMutable, &j.CurrencyID, &curName, &curSym)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "journalDetailPage query", err)
		return
	}

	vals := requestValues(r)
	page, size := parsePage(vals)
	offset := (page - 1) * size
	var total int
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM finance_accounts.journal_entries WHERE journal_id = $1`, id).Scan(&total); err != nil {
		internalError(w, "journalDetailPage count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	rows, err := pool.Query(r.Context(), `
		SELECT je.id, je.datetime, sd.source_doc_type, sd.source_doc_id
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.source_docs sd ON sd.id = je.source_doc_id
		WHERE je.journal_id = $1
		ORDER BY je.datetime DESC, je.id DESC
		LIMIT $2 OFFSET $3`, id, size, offset)
	if err != nil {
		internalError(w, "journalDetailPage entries", err)
		return
	}
	defer rows.Close()

	var entryRows []fragments.TableRow
	for rows.Next() {
		var jeID, sdID int64
		var dt time.Time
		var sdType string
		if err := rows.Scan(&jeID, &dt, &sdType, &sdID); err != nil {
			internalError(w, "journalDetailPage scan", err)
			return
		}
		entryRows = append(entryRows, fragments.TableRow{
			IDText: formatID(jeID),
			Href:   routePath(app, nameJournalEntryDetail, "id", formatID(jeID)),
			Cells:  []string{formatID(jeID), dt.Format(time.RFC3339), sdType, formatID(sdID)},
		})
	}

	idStr := formatID(id)
	selfHref := routePath(app, nameJournalDetail, "id", idStr)
	cols := []webcomponents.ColumnOption{
		{Key: "id", Label: "ID", Enabled: true},
		{Key: "datetime", Label: "Date", Enabled: true},
		{Key: "source_type", Label: "Source Type", Enabled: true},
		{Key: "source_id", Label: "Source ID", Enabled: true},
	}
	prev, next := buildPaginationHrefs(selfHref, page, pages, "", "", cols)
	renderPage(app, w, r, fragments.Page{
		Title:   j.Name,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Journals", Href: routePath(app, nameJournalsList)}, {Label: j.Name}},
		Sidebar: accountingSidebar(app, "journals"),
		Main: fragments.DetailPage(fragments.DetailView{
			Title: j.Name,
			Fields: []fragments.DetailField{
				{Label: "Name", Value: j.Name},
				{Label: "Currency", Value: fmt.Sprintf("%s (%s)", curName, curSym), Href: routePath(app, nameCurrencyDetail, "id", formatID(j.CurrencyID))},
				{Label: "Active", Value: fmt.Sprintf("%t", j.IsActive)},
				{Label: "Mutable", Value: fmt.Sprintf("%t", j.IsMutable)},
			},
			Actions: []fragments.DetailAction{
				{Label: "New Entry", Href: routePath(app, nameJournalEntryCreate, "journal_id", idStr), Modal: true, Variant: "primary"},
				{Label: "Edit", Href: routePath(app, nameJournalEdit, "id", idStr), Modal: true, Variant: "neutral"},
				{Label: "Delete", Href: routePath(app, nameJournalDelete, "id", idStr), Modal: true, Variant: "danger"},
			},
			Extra: fragments.ListPage(fragments.ListView{
				Title:      "Journal Entries",
				StorageKey: "finance-journal-entries-list",
				Action:     selfHref,
				Columns:    cols,
				ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "datetime", Label: "Date"}, {Key: "source_type", Label: "Source Type"}, {Key: "source_id", Label: "Source ID"}},
				Rows:       entryRows,
				Page:       page,
				Pages:      pages,
				PrevHref:   prev,
				NextHref:   next,
				EmptyText:  "No journal entries in this journal.",
			}),
		}),
	})
}

func journalCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Journal",
		Sidebar: accountingSidebar(app, "journals"),
		Modal:   true,
		Main: fragments.JournalForm(fragments.JournalFormView{
			Title:          "New Journal",
			Action:         webcomponents.WithFor(routePath(app, nameJournalCreateSubmit), r),
			Submit:         "Create",
			Cancel:         routePath(app, nameJournalsList),
			Name:           webcomponents.PrefilledName("", r),
			IsActive:       true,
			CurrencyPicker: routePath(app, nameCurrencySelect) + "?for=currency",
		}),
	})
}

func journalCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalCreateSubmit pool", err)
		return
	}
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	curID := parsePositiveInt64(vals.Get("currency_id"))
	isActive := checkboxChecked(vals, "is_active")
	isMutable := checkboxChecked(vals, "is_mutable")

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Journal",
			Sidebar: accountingSidebar(app, "journals"),
			Main: fragments.JournalForm(fragments.JournalFormView{
				Title:          "New Journal",
				Action:         webcomponents.WithFor(routePath(app, nameJournalCreateSubmit), r),
				Submit:         "Create",
				Cancel:         routePath(app, nameJournalsList),
				Error:          msg,
				Name:           name,
				IsActive:       isActive,
				IsMutable:      isMutable,
				CurrencyID:     vals.Get("currency_id"),
				CurrencyPicker: routePath(app, nameCurrencySelect) + "?for=currency",
			}),
		})
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	if curID <= 0 {
		renderErr("Currency is required.")
		return
	}
	var id int64
	err = pool.QueryRow(r.Context(), `
		INSERT INTO finance_accounts.journals (created_at, updated_at, name, is_active, is_mutable, currency_id)
		VALUES (now(), now(), $1, $2, $3, $4) RETURNING id`, name, isActive, isMutable, curID).Scan(&id)
	if err != nil {
		renderErr(err.Error())
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, formatID(id), name, routePath(app, nameJournalDetail, "id", formatID(id)), nil)
}

func journalEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var j Journal
	var curName string
	err = pool.QueryRow(r.Context(), `
		SELECT j.id, j.name, j.is_active, j.is_mutable, j.currency_id, c.name
		FROM finance_accounts.journals j JOIN finance_accounts.currencies c ON c.id = j.currency_id
		WHERE j.id = $1`, id).Scan(&j.ID, &j.Name, &j.IsActive, &j.IsMutable, &j.CurrencyID, &curName)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "journalEditForm query", err)
		return
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Journal",
		Sidebar: accountingSidebar(app, "journals"),
		Modal:   true,
		Main: fragments.JournalForm(fragments.JournalFormView{
			Title:           "Edit Journal",
			Action:          routePath(app, nameJournalEditSubmit, "id", idStr),
			Submit:          "Save",
			Cancel:          routePath(app, nameJournalDetail, "id", idStr),
			Name:            j.Name,
			IsActive:        j.IsActive,
			IsMutable:       j.IsMutable,
			CurrencyID:      formatID(j.CurrencyID),
			CurrencyDisplay: curName,
			CurrencyPicker:  routePath(app, nameCurrencySelect) + "?for=currency",
		}),
	})
}

func journalEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalEditSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	curID := parsePositiveInt64(vals.Get("currency_id"))
	isActive := checkboxChecked(vals, "is_active")
	isMutable := checkboxChecked(vals, "is_mutable")

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Journal",
			Sidebar: accountingSidebar(app, "journals"),
			Main: fragments.JournalForm(fragments.JournalFormView{
				Title:          "Edit Journal",
				Action:         routePath(app, nameJournalEditSubmit, "id", idStr),
				Submit:         "Save",
				Cancel:         routePath(app, nameJournalDetail, "id", idStr),
				Error:          msg,
				Name:           name,
				IsActive:       isActive,
				IsMutable:      isMutable,
				CurrencyID:     vals.Get("currency_id"),
				CurrencyPicker: routePath(app, nameCurrencySelect) + "?for=currency",
			}),
		})
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	if curID <= 0 {
		renderErr("Currency is required.")
		return
	}
	tag, err := pool.Exec(r.Context(), `
		UPDATE finance_accounts.journals SET updated_at = now(), name = $1, is_active = $2, is_mutable = $3, currency_id = $4 WHERE id = $5`,
		name, isActive, isMutable, curID, id)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameJournalDetail, "id", idStr), http.StatusSeeOther)
}

func journalDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Journal",
		Sidebar: accountingSidebar(app, "journals"),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Delete Journal",
			Message: "Delete this journal? Journals with entries or templates cannot be deleted.",
			Action:  routePath(app, nameJournalDeleteSubmit, "id", idStr),
			Cancel:  routePath(app, nameJournalDetail, "id", idStr),
		}),
	})
}

func journalDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalDeleteSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	tag, err := pool.Exec(r.Context(), `DELETE FROM finance_accounts.journals WHERE id = $1`, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Journal",
			Sidebar: accountingSidebar(app, "journals"),
			Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
				Title:   "Delete Journal",
				Message: "Delete this journal?",
				Action:  routePath(app, nameJournalDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameJournalDetail, "id", idStr),
				Error:   err.Error(),
			}),
		})
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameJournalsList), http.StatusSeeOther)
}

func journalEntryCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	jid := parsePositiveInt64(r.PathValue("journal_id"))
	jidStr := formatID(jid)
	renderPage(app, w, r, fragments.Page{
		Title:   "New Journal Entry",
		Sidebar: accountingSidebar(app, "journals"),
		Modal:   true,
		Main: fragments.JournalEntryForm(fragments.JournalEntryFormView{
			Title:         "New Journal Entry",
			Action:        routePath(app, nameJournalEntryCreateSubmit, "journal_id", jidStr),
			Submit:        "Create",
			Cancel:        routePath(app, nameJournalDetail, "id", jidStr),
			Datetime:      financecommon.FormatDatetimeLocal(time.Now()),
			LinesJSON:     "[]",
			AccountPicker: routePath(app, nameAccountSelect) + "?leaf=1",
		}),
	})
}

func journalEntryCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalEntryCreateSubmit pool", err)
		return
	}
	jid := parsePositiveInt64(r.PathValue("journal_id"))
	jidStr := formatID(jid)
	vals := requestValues(r)
	dtStr := strings.TrimSpace(vals.Get("datetime"))
	linesRaw := strings.TrimSpace(vals.Get("lines"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Journal Entry",
			Sidebar: accountingSidebar(app, "journals"),
			Main: fragments.JournalEntryForm(fragments.JournalEntryFormView{
				Title:         "New Journal Entry",
				Action:        routePath(app, nameJournalEntryCreateSubmit, "journal_id", jidStr),
				Submit:        "Create",
				Cancel:        routePath(app, nameJournalDetail, "id", jidStr),
				Error:         msg,
				Datetime:      dtStr,
				LinesJSON:     linesRaw,
				AccountPicker: routePath(app, nameAccountSelect) + "?leaf=1",
			}),
		})
	}

	dt, err := financecommon.ParseDatetime(dtStr)
	if err != nil {
		renderErr("Date & Time must be valid RFC3339 (e.g. 2026-11-27T10:00:00Z).")
		return
	}
	var lines []JournalLineSpec
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil {
		renderErr("Invalid lines JSON: " + err.Error())
		return
	}
	if len(lines) == 0 {
		renderErr("At least one journal line is required.")
		return
	}

	entryID, err := withTx(r.Context(), pool, func(tx pgx.Tx) (int64, error) {
		var isMutable bool
		if err := tx.QueryRow(r.Context(), `SELECT is_mutable FROM finance_accounts.journals WHERE id = $1`, jid).Scan(&isMutable); err != nil {
			return 0, errors.New("journal not found")
		}
		if !isMutable {
			return 0, errors.New("manual entries can only be created in mutable journals")
		}
		createSD, _ := app.GetItem[CreateSourceDocFunc](busNamespace, "services", "create_source_doc")
		insertJE, _ := app.GetItem[InsertJournalEntryFunc](busNamespace, "services", "insert_journal_entry")
		sdID, err := createSD(r.Context(), tx, "p_finance_accounts.ManualEntry", 0)
		if err != nil {
			return 0, err
		}
		jeID, _, err := insertJE(r.Context(), tx, dt, sdID, jid, lines)
		if err != nil {
			return 0, err
		}
		updateSD, _ := app.GetItem[UpdateSourceDocIDFunc](busNamespace, "services", "update_source_doc_id")
		if err := updateSD(r.Context(), tx, sdID, jeID); err != nil {
			return 0, err
		}
		return jeID, nil
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameJournalEntryDetail, "id", formatID(entryID)), http.StatusSeeOther)
}

func journalEntryDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalEntryDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var je JournalEntry
	var jName, sdType string
	var sdDocID int64
	var isMutable bool
	err = pool.QueryRow(r.Context(), `
		SELECT je.id, je.datetime, je.journal_id, j.name, j.is_mutable, je.source_doc_id, sd.source_doc_type, sd.source_doc_id
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.journals j ON j.id = je.journal_id
		JOIN finance_accounts.source_docs sd ON sd.id = je.source_doc_id
		WHERE je.id = $1`, id).Scan(&je.ID, &je.Datetime, &je.JournalID, &jName, &isMutable, &je.SourceDocID, &sdType, &sdDocID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "journalEntryDetailPage query", err)
		return
	}

	rows, err := pool.Query(r.Context(), `
		SELECT jei.id, a.id, a.code, a.name, jei.amount
		FROM finance_accounts.journal_entry_items jei
		JOIN finance_accounts.accounts a ON a.id = jei.account_id
		WHERE jei.journal_entry_id = $1
		ORDER BY jei.id ASC`, id)
	if err != nil {
		internalError(w, "journalEntryDetailPage items", err)
		return
	}
	defer rows.Close()

	var itemRows []fragments.TableRow
	for rows.Next() {
		var itemID, acctID int64
		var code int32
		var acctName string
		var amt formula.Decimal
		if err := rows.Scan(&itemID, &acctID, &code, &acctName, &amt); err != nil {
			internalError(w, "journalEntryDetailPage scan", err)
			return
		}
		itemRows = append(itemRows, fragments.TableRow{
			IDText: formatID(itemID),
			Href:   routePath(app, nameAccountDetail, "id", formatID(acctID)),
			Cells:  []string{fmt.Sprintf("%d — %s", code, acctName), amt.String()},
		})
	}

	fields := []fragments.DetailField{
		{Label: "Date & Time", Value: je.Datetime.Format(time.RFC3339)},
		{Label: "Journal", Value: jName, Href: routePath(app, nameJournalDetail, "id", formatID(je.JournalID))},
		{Label: "Source Document Type", Value: sdType},
	}
	if h, ok := sourceDocHandlers(app)[sdType]; ok && h.DetailHref != nil && sdDocID > 0 {
		fields = append(fields, fragments.DetailField{
			Label: h.DisplayName,
			Value: fmt.Sprintf("%s #%d", h.DisplayName, sdDocID),
			Href:  h.DetailHref(app, sdDocID),
		})
	}
	actions := []fragments.DetailAction{
		{
			Label:   "Edit",
			Href:    routePath(app, nameJournalEntryEdit, "id", formatID(id)),
			Modal:   true,
			Variant: "neutral",
		},
	}
	if isMutable {
		actions = append(actions, fragments.DetailAction{
			Label:   "Delete",
			Href:    routePath(app, nameJournalEntryDelete, "id", formatID(id)),
			Modal:   true,
			Variant: "danger",
		})
	}
	cols := []webcomponents.ColumnOption{
		{Key: "account", Label: "Account", Enabled: true},
		{Key: "amount", Label: "Amount", Enabled: true},
	}
	renderPage(app, w, r, fragments.Page{
		Title: fmt.Sprintf("Journal Entry #%d", id),
		Crumbs: []fragments.Crumb{
			{Label: "Accounting", Href: routePath(app, nameAccountsList)},
			{Label: jName, Href: routePath(app, nameJournalDetail, "id", formatID(je.JournalID))},
			{Label: fmt.Sprintf("Entry #%d", id)},
		},
		Sidebar: accountingSidebar(app, "journals"),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:   fmt.Sprintf("Journal Entry #%d", id),
			Fields:  fields,
			Actions: actions,
			Extra: fragments.ListPage(fragments.ListView{
				Title:      "Lines",
				StorageKey: "finance-journal-entry-items",
				Action:     routePath(app, nameJournalEntryDetail, "id", formatID(id)),
				Columns:    cols,
				ColHeaders: []fragments.Column{{Key: "account", Label: "Account"}, {Key: "amount", Label: "Amount"}},
				Rows:       itemRows,
				Page:       1,
				Pages:      1,
				EmptyText:  "No lines.",
			}),
		}),
	})
}

func journalEntryEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalEntryEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var jid int64
	var jName string
	err = pool.QueryRow(r.Context(), `
		SELECT je.journal_id, j.name
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.journals j ON j.id = je.journal_id
		WHERE je.id = $1`, id).Scan(&jid, &jName)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "journalEntryEditForm query", err)
		return
	}
	rows, err := pool.Query(r.Context(), `
		SELECT jei.account_id, jei.amount
		FROM finance_accounts.journal_entry_items jei
		WHERE jei.journal_entry_id = $1
		ORDER BY jei.id ASC`, id)
	if err != nil {
		internalError(w, "journalEntryEditForm items", err)
		return
	}
	defer rows.Close()
	var items []financecommon.JournalLineItem
	for rows.Next() {
		var it financecommon.JournalLineItem
		if err := rows.Scan(&it.AccountID, &it.Amount); err != nil {
			internalError(w, "journalEntryEditForm scan", err)
			return
		}
		items = append(items, it)
	}
	_, linesJSON, _ := financecommon.BuildJournalLinesJSON(r.Context(), pool, jid, items)
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   fmt.Sprintf("Edit Journal Entry #%d", id),
		Sidebar: accountingSidebar(app, "journals"),
		Modal:   true,
		Main: fragments.JournalEntryEditForm(fragments.JournalEntryEditFormView{
			Title:     fmt.Sprintf("Edit Journal Entry #%d", id),
			Subtitle:  fmt.Sprintf("%s (#%d)", jName, jid),
			Action:    routePath(app, nameJournalEntryEditSubmit, "id", idStr),
			Cancel:    routePath(app, nameJournalEntryDetail, "id", idStr),
			LinesJSON: linesJSON,
		}),
	})
}

func journalEntryEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalEntryEditSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	vals := requestValues(r)
	linesRaw := strings.TrimSpace(vals.Get("lines"))
	if linesRaw == "" {
		linesRaw = "[]"
	}
	var jid int64
	var jName string
	_ = pool.QueryRow(r.Context(), `
		SELECT je.journal_id, j.name
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.journals j ON j.id = je.journal_id
		WHERE je.id = $1`, id).Scan(&jid, &jName)

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   fmt.Sprintf("Edit Journal Entry #%d", id),
			Sidebar: accountingSidebar(app, "journals"),
			Main: fragments.JournalEntryEditForm(fragments.JournalEntryEditFormView{
				Title:     fmt.Sprintf("Edit Journal Entry #%d", id),
				Subtitle:  fmt.Sprintf("%s (#%d)", jName, jid),
				Action:    routePath(app, nameJournalEntryEditSubmit, "id", idStr),
				Cancel:    routePath(app, nameJournalEntryDetail, "id", idStr),
				Error:     msg,
				LinesJSON: linesRaw,
			}),
		})
	}
	var lines []JournalLineSpec
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil {
		renderErr("Invalid lines JSON: " + err.Error())
		return
	}
	if err := updateJournalEntryItems(r.Context(), pool, id, lines); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameJournalEntryDetail, "id", idStr), http.StatusSeeOther)
}

func journalEntryDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Journal Entry",
		Sidebar: accountingSidebar(app, "journals"),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Delete Journal Entry",
			Message: "Delete this mutable journal entry?",
			Action:  routePath(app, nameJournalEntryDeleteSubmit, "id", idStr),
			Cancel:  routePath(app, nameJournalEntryDetail, "id", idStr),
		}),
	})
}

func journalEntryDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	delFn, _ := app.GetItem[DeleteMutableJournalEntryFunc](busNamespace, "services", "delete_mutable_journal_entry")
	if err := delFn(r.Context(), id); err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Journal Entry",
			Sidebar: accountingSidebar(app, "journals"),
			Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
				Title:   "Delete Journal Entry",
				Message: "Delete this mutable journal entry?",
				Action:  routePath(app, nameJournalEntryDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameJournalEntryDetail, "id", idStr),
				Error:   err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameJournalsList), http.StatusSeeOther)
}

func journalEntrySelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalEntrySelectPage pool", err)
		return
	}
	vals := requestValues(r)
	forID := strings.TrimSpace(vals.Get("for"))
	page, size := parsePage(vals)
	offset := (page - 1) * size
	var total int
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM finance_accounts.journal_entries`).Scan(&total); err != nil {
		internalError(w, "journalEntrySelectPage count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	rows, err := pool.Query(r.Context(), `
		SELECT je.id, je.datetime, j.name
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.journals j ON j.id = je.journal_id
		ORDER BY je.id DESC LIMIT $1 OFFSET $2`, size, offset)
	if err != nil {
		internalError(w, "journalEntrySelectPage query", err)
		return
	}
	defer rows.Close()
	var tableRows []fragments.TableRow
	for rows.Next() {
		var id int64
		var dt time.Time
		var jName string
		if err := rows.Scan(&id, &dt, &jName); err != nil {
			internalError(w, "journalEntrySelectPage scan", err)
			return
		}
		tableRows = append(tableRows, fragments.TableRow{
			IDText: formatID(id),
			Title:  fmt.Sprintf("#%d (%s)", id, jName),
			Cells:  []string{formatID(id), dt.Format(time.RFC3339), jName},
		})
	}
	cols := []webcomponents.ColumnOption{{Key: "id", Label: "ID", Enabled: true}, {Key: "datetime", Label: "Date", Enabled: true}, {Key: "journal", Label: "Journal", Enabled: true}}
	action := routePath(app, nameJournalEntrySelect)
	prev, next := buildPaginationHrefs(action, page, pages, "", "", cols)
	renderPage(app, w, r, fragments.Page{
		Title: "Select Journal Entry",
		Main: fragments.PickerPage(fragments.PickerView{
			Title:      "Select Journal Entry",
			StorageKey: "finance-journal-entries-picker",
			Action:     action,
			ForID:      forID,
			Columns:    cols,
			ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "datetime", Label: "Date"}, {Key: "journal", Label: "Journal"}},
			Rows:       tableRows,
			Page:       page,
			Pages:      pages,
			PrevHref:   prev,
			NextHref:   next,
			EmptyText:  "No journal entries found.",
		}),
	})
}

func sourceDocSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "sourceDocSelectPage pool", err)
		return
	}
	vals := requestValues(r)
	forID := strings.TrimSpace(vals.Get("for"))
	page, size := parsePage(vals)
	offset := (page - 1) * size
	var total int
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM finance_accounts.source_docs`).Scan(&total); err != nil {
		internalError(w, "sourceDocSelectPage count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	rows, err := pool.Query(r.Context(), `SELECT id, source_doc_type, source_doc_id FROM finance_accounts.source_docs ORDER BY id DESC LIMIT $1 OFFSET $2`, size, offset)
	if err != nil {
		internalError(w, "sourceDocSelectPage query", err)
		return
	}
	defer rows.Close()
	var tableRows []fragments.TableRow
	for rows.Next() {
		var id, docID int64
		var docType string
		if err := rows.Scan(&id, &docType, &docID); err != nil {
			internalError(w, "sourceDocSelectPage scan", err)
			return
		}
		tableRows = append(tableRows, fragments.TableRow{
			IDText: formatID(id),
			Title:  fmt.Sprintf("%s #%d", docType, docID),
			Cells:  []string{formatID(id), docType, formatID(docID)},
		})
	}
	cols := []webcomponents.ColumnOption{{Key: "id", Label: "ID", Enabled: true}, {Key: "type", Label: "Type", Enabled: true}, {Key: "doc_id", Label: "Doc ID", Enabled: true}}
	action := routePath(app, nameSourceDocSelect)
	prev, next := buildPaginationHrefs(action, page, pages, "", "", cols)
	renderPage(app, w, r, fragments.Page{
		Title: "Select Source Document",
		Main: fragments.PickerPage(fragments.PickerView{
			Title:      "Select Source Document",
			StorageKey: "finance-source-docs-picker",
			Action:     action,
			ForID:      forID,
			Columns:    cols,
			ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "type", Label: "Type"}, {Key: "doc_id", Label: "Doc ID"}},
			Rows:       tableRows,
			Page:       page,
			Pages:      pages,
			PrevHref:   prev,
			NextHref:   next,
			EmptyText:  "No source documents found.",
		}),
	})
}
