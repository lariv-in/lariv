package lib

import (
	"context"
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
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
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
		idStr := formatID(id)
		row := fragments.TableRow{
			IDText: idStr,
			Href:   routePath(app, nameJournalDetail, "id", idStr),
			Title:  name,
			Cells:  []string{name, sym, yesNo(active), yesNo(mutable)},
		}
		if !picker {
			row.EditHref = routePath(app, nameJournalEdit, "id", idStr)
			row.DeleteHref = routePath(app, nameJournalDelete, "id", idStr)
		}
		tableRows = append(tableRows, row)
	}
	headers := []fragments.Column{
		{Key: "name", Label: "Name"},
		{Key: "currency", Label: "Currency"},
		{Key: "is_active", Label: "Active"},
		{Key: "is_mutable", Label: "Mutable"},
	}
	if picker {
		action := routePath(app, nameJournalSelect)
		prev, next := buildPaginationHrefs(webcomponents.PickerBase(action, vals), page, pages, size, q, "", cols)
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
				PageSize:   size,
				Pages:      pages,
				PrevHref:   prev,
				NextHref:   next,
				EmptyText:  "No journals match.",
			}),
		})
		return
	}
	action := routePath(app, nameJournalsList)
	prev, next := buildPaginationHrefs(action, page, pages, size, q, "", cols)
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
			PageSize:    size,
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
		jeIDStr := formatID(jeID)
		row := fragments.TableRow{
			IDText:   jeIDStr,
			Href:     routePath(app, nameJournalEntryDetail, "id", jeIDStr),
			EditHref: routePath(app, nameJournalEntryEdit, "id", jeIDStr),
			Cells:    []string{jeIDStr, dt.In(usersLib.Location(app, r.Context())).Format(time.RFC3339), sdType, formatID(sdID)},
		}
		if j.IsMutable {
			row.DeleteHref = routePath(app, nameJournalEntryDelete, "id", jeIDStr)
		}
		entryRows = append(entryRows, row)
	}

	idStr := formatID(id)
	selfHref := routePath(app, nameJournalDetail, "id", idStr)
	cols := []webcomponents.ColumnOption{
		{Key: "id", Label: "ID", Enabled: true},
		{Key: "datetime", Label: "Date", Enabled: true},
		{Key: "source_type", Label: "Source Type", Enabled: true},
		{Key: "source_id", Label: "Source ID", Enabled: true},
	}
	prev, next := buildPaginationHrefs(selfHref, page, pages, size, "", "", cols)
	renderPage(app, w, r, fragments.Page{
		Title:   j.Name,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Journals", Href: routePath(app, nameJournalsList)}, {Label: j.Name}},
		Sidebar: namedRecordSidebar(app, "journals", recordTitle("Journal: ", j.Name, id), "Journal Detail", routePath(app, nameJournalDetail, "id", idStr)),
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
				{Label: "Regenerate", Href: routePath(app, nameJournalRegenerate, "id", idStr), Modal: true, Variant: "neutral"},
				{Label: "Copy", Href: routePath(app, nameJournalCopy, "id", idStr), Modal: true, Variant: "neutral"},
				{Label: "Edit", Href: routePath(app, nameJournalEdit, "id", idStr), Modal: true, Variant: "neutral"},
			},
			Extra: fragments.ListPage(fragments.ListView{
				Title:      "Journal Entries",
				StorageKey: "finance-journal-entries-list",
				Action:     selfHref,
				Columns:    cols,
				ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "datetime", Label: "Date"}, {Key: "source_type", Label: "Source Type"}, {Key: "source_id", Label: "Source ID"}},
				Rows:       entryRows,
				Page:       page,
				PageSize:   size,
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
		Sidebar: namedRecordSidebar(app, "journals", recordTitle("Journal: ", j.Name, id), "Journal Detail", routePath(app, nameJournalDetail, "id", formatID(id))),
		Modal:   true,
		Main: fragments.JournalForm(fragments.JournalFormView{
			Title:           "Edit Journal",
			Action:          routePath(app, nameJournalEditSubmit, "id", idStr),
			Submit:          "Save",
			DeleteHref:      routePath(app, nameJournalDelete, "id", idStr),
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
			Sidebar: namedRecordSidebar(app, "journals", recordTitle("Journal: ", name, id), "Journal Detail", routePath(app, nameJournalDetail, "id", idStr)),
			Main: fragments.JournalForm(fragments.JournalFormView{
				Title:          "Edit Journal",
				Action:         routePath(app, nameJournalEditSubmit, "id", idStr),
				Submit:         "Save",
				DeleteHref:     routePath(app, nameJournalDelete, "id", idStr),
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
		Sidebar: namedRecordSidebar(app, "journals", recordTitle("Journal: ", "", id), "Journal Detail", routePath(app, nameJournalDetail, "id", idStr)),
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
			Sidebar: namedRecordSidebar(app, "journals", recordTitle("Journal: ", "", id), "Journal Detail", routePath(app, nameJournalDetail, "id", idStr)),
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

func journalRegenerateConfirm(app *core.App, id int64, errMsg string) fragments.Page {
	idStr := formatID(id)
	return fragments.Page{
		Title:   "Regenerate Journal",
		Sidebar: namedRecordSidebar(app, "journals", recordTitle("Journal: ", "", id), "Journal Detail", routePath(app, nameJournalDetail, "id", idStr)),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Regenerate Journal",
			Message: "Regenerate every entry of this journal from its source documents? Each source document's journal entry items are recomputed and overwrite the current entries, in a single transaction. Manual transactions are left untouched.",
			Action:  routePath(app, nameJournalRegenerateSubmit, "id", idStr),
			Cancel:  routePath(app, nameJournalDetail, "id", idStr),
			Error:   errMsg,
			Submit:  "Regenerate",
			Variant: "primary",
		}),
	}
}

func journalRegenerateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, journalRegenerateConfirm(app, parsePositiveInt64(r.PathValue("id")), ""))
}

func journalRegenerateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalRegenerateSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if _, err := regenerateJournal(r.Context(), app, pool, id); err != nil {
		renderFormError(app, w, r, journalRegenerateConfirm(app, id, err.Error()))
		return
	}
	http.Redirect(w, r, routePath(app, nameJournalDetail, "id", formatID(id)), http.StatusSeeOther)
}

func journalCopyConfirm(app *core.App, id int64, errMsg string) fragments.Page {
	idStr := formatID(id)
	return fragments.Page{
		Title:   "Copy Journal",
		Sidebar: namedRecordSidebar(app, "journals", recordTitle("Journal: ", "", id), "Journal Detail", routePath(app, nameJournalDetail, "id", idStr)),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Copy Journal",
			Message: "Create a new journal with the same name, currency and settings? Entries are not copied.",
			Action:  routePath(app, nameJournalCopySubmit, "id", idStr),
			Cancel:  routePath(app, nameJournalDetail, "id", idStr),
			Error:   errMsg,
			Submit:  "Copy",
			Variant: "primary",
		}),
	}
}

func journalCopyForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, journalCopyConfirm(app, parsePositiveInt64(r.PathValue("id")), ""))
}

func journalCopySubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalCopySubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	newID, _, err := copyJournal(r.Context(), pool, id)
	if err != nil {
		renderFormError(app, w, r, journalCopyConfirm(app, id, err.Error()))
		return
	}
	http.Redirect(w, r, routePath(app, nameJournalDetail, "id", formatID(newID)), http.StatusSeeOther)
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
			Action:        webcomponents.WithFor(routePath(app, nameJournalEntryCreateSubmit, "journal_id", jidStr), r),
			Submit:        "Create",
			Cancel:        routePath(app, nameJournalDetail, "id", jidStr),
			Datetime:      financecommon.FormatDatetimeLocal(time.Now(), usersLib.Location(app, r.Context())),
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
				Action:        webcomponents.WithFor(routePath(app, nameJournalEntryCreateSubmit, "journal_id", jidStr), r),
				Submit:        "Create",
				Cancel:        routePath(app, nameJournalDetail, "id", jidStr),
				Error:         msg,
				Datetime:      dtStr,
				LinesJSON:     linesRaw,
				AccountPicker: routePath(app, nameAccountSelect) + "?leaf=1",
			}),
		})
	}

	dt, err := financecommon.ParseDatetime(dtStr, usersLib.Location(app, r.Context()))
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
	entryIDStr := formatID(entryID)
	webcomponents.FinishFkeyOrRedirect(w, r, entryIDStr, fmt.Sprintf("#%s", entryIDStr), routePath(app, nameJournalEntryDetail, "id", entryIDStr), nil)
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
	var curSym string
	var curMinor int
	err = pool.QueryRow(r.Context(), `
		SELECT je.id, je.datetime, je.journal_id, j.name, j.is_mutable, je.source_doc_id, sd.source_doc_type, sd.source_doc_id, c.symbol, c.minor_unit
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.journals j ON j.id = je.journal_id
		JOIN finance_accounts.currencies c ON c.id = j.currency_id
		JOIN finance_accounts.source_docs sd ON sd.id = je.source_doc_id
		WHERE je.id = $1`, id).Scan(&je.ID, &je.Datetime, &je.JournalID, &jName, &isMutable, &je.SourceDocID, &sdType, &sdDocID, &curSym, &curMinor)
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
		amtStr := amt.String()
		itemRows = append(itemRows, fragments.TableRow{
			IDText: formatID(itemID),
			Href:   routePath(app, nameAccountDetail, "id", formatID(acctID)),
			Cells:  []string{fmt.Sprintf("%d — %s", code, acctName), amtStr},
			CellDecimals: map[int]fragments.DecimalField{
				1: {Value: amtStr, Currency: curSym, MinorUnit: curMinor},
			},
		})
	}

	fields := []fragments.DetailField{
		{Label: "Date & Time", Value: je.Datetime.In(usersLib.Location(app, r.Context())).Format(time.RFC3339)},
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
	cols := []webcomponents.ColumnOption{
		{Key: "account", Label: "Account", Enabled: true},
		{Key: "amount", Label: "Amount", Enabled: true},
	}
	renderPage(app, w, r, fragments.Page{
		Title:   fmt.Sprintf("Journal Entry #%d", id),
		Crumbs:  journalEntryCrumbs(app, je.JournalID, jName, id),
		Sidebar: namedRecordSidebar(app, "journals", fmt.Sprintf("Journal entry #%d", id), "Entry Detail", routePath(app, nameJournalEntryDetail, "id", formatID(id))),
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
		Sidebar: namedRecordSidebar(app, "journals", fmt.Sprintf("Journal entry #%d", id), "Entry Detail", routePath(app, nameJournalEntryDetail, "id", formatID(id))),
		Modal:   true,
		Main: fragments.JournalEntryEditForm(fragments.JournalEntryEditFormView{
			Title:      fmt.Sprintf("Edit Journal Entry #%d", id),
			Subtitle:   fmt.Sprintf("%s (#%d)", jName, jid),
			Action:     routePath(app, nameJournalEntryEditSubmit, "id", idStr),
			DeleteHref: routePath(app, nameJournalEntryDelete, "id", idStr),
			LinesJSON:  linesJSON,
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
			Sidebar: namedRecordSidebar(app, "journals", fmt.Sprintf("Journal entry #%d", id), "Entry Detail", routePath(app, nameJournalEntryDetail, "id", formatID(id))),
			Main: fragments.JournalEntryEditForm(fragments.JournalEntryEditFormView{
				Title:      fmt.Sprintf("Edit Journal Entry #%d", id),
				Subtitle:   fmt.Sprintf("%s (#%d)", jName, jid),
				Action:     routePath(app, nameJournalEntryEditSubmit, "id", idStr),
				DeleteHref: routePath(app, nameJournalEntryDelete, "id", idStr),
				Error:      msg,
				LinesJSON:  linesRaw,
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

func buildSourceDocDeleteFields(ctx context.Context, app *core.App, sdType string, sdDocID int64) []fragments.DetailField {
	var fields []fragments.DetailField
	if h, ok := sourceDocHandlers(app)[sdType]; ok && sdDocID > 0 {
		value := fmt.Sprintf("%s #%d", h.DisplayName, sdDocID)
		if h.LoadLabel != nil {
			if lbl, err := h.LoadLabel(ctx, sdDocID); err == nil && lbl != "" {
				value = fmt.Sprintf("%s (#%d)", lbl, sdDocID)
			}
		}
		href := ""
		if h.DetailHref != nil {
			href = h.DetailHref(app, sdDocID)
		}
		fields = append(fields, fragments.DetailField{
			Label: fmt.Sprintf("Source Doc to Delete (%s)", h.DisplayName),
			Value: value,
			Href:  href,
		})
		if h.DependentDocs != nil {
			if deps, err := h.DependentDocs(ctx, sdDocID); err == nil {
				for _, d := range deps {
					fields = append(fields, fragments.DetailField{
						Label: d.Label,
						Value: d.Value,
						Href:  d.Href,
					})
				}
			}
		}
		return fields
	}
	if sdType != "" {
		value := sdType
		if sdDocID > 0 {
			value = fmt.Sprintf("%s #%d", sdType, sdDocID)
		}
		fields = append(fields, fragments.DetailField{
			Label: "Source Doc to Delete",
			Value: value,
		})
	}
	return fields
}

func journalEntryDeleteFields(ctx context.Context, app *core.App, entryID int64) ([]fragments.DetailField, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return nil, err
	}
	var sdType string
	var sdDocID int64
	err = pool.QueryRow(ctx, `
		SELECT sd.source_doc_type, sd.source_doc_id
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.source_docs sd ON sd.id = je.source_doc_id
		WHERE je.id = $1`, entryID).Scan(&sdType, &sdDocID)
	if err != nil {
		return nil, err
	}
	return buildSourceDocDeleteFields(ctx, app, sdType, sdDocID), nil
}

func journalEntryDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	fields, err := journalEntryDeleteFields(r.Context(), app, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "journalEntryDeleteForm", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Journal Entry",
		Sidebar: namedRecordSidebar(app, "journals", fmt.Sprintf("Journal entry #%d", id), "Entry Detail", routePath(app, nameJournalEntryDetail, "id", idStr)),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Delete Journal Entry",
			Message: "Delete this mutable journal entry?",
			Action:  routePath(app, nameJournalEntryDeleteSubmit, "id", idStr),
			Cancel:  routePath(app, nameJournalEntryDetail, "id", idStr),
			Fields:  fields,
		}),
	})
}

func journalEntryDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	delFn, _ := app.GetItem[DeleteMutableJournalEntryFunc](busNamespace, "services", "delete_mutable_journal_entry")
	if err := delFn(r.Context(), id); err != nil {
		fields, _ := journalEntryDeleteFields(r.Context(), app, id)
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Journal Entry",
			Sidebar: namedRecordSidebar(app, "journals", fmt.Sprintf("Journal entry #%d", id), "Entry Detail", routePath(app, nameJournalEntryDetail, "id", idStr)),
			Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
				Title:   "Delete Journal Entry",
				Message: "Delete this mutable journal entry?",
				Action:  routePath(app, nameJournalEntryDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameJournalEntryDetail, "id", idStr),
				Error:   err.Error(),
				Fields:  fields,
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameJournalsList), http.StatusSeeOther)
}

var journalEntryColSpecs = []webcomponents.ColumnSpec{
	{Key: "id", Label: "ID"},
	{Key: "datetime", Label: "Date"},
	{Key: "journal", Label: "Journal"},
}

var sourceDocColSpecs = []webcomponents.ColumnSpec{
	{Key: "id", Label: "ID"},
	{Key: "type", Label: "Type"},
	{Key: "doc_id", Label: "Doc ID"},
}

func journalEntrySelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "journalEntrySelectPage pool", err)
		return
	}
	m, err := modelByName(app, "journal_entry")
	if err != nil {
		internalError(w, "journalEntrySelectPage model", err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	journalID := parsePositiveInt64(vals.Get("journal_id"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), journalEntryColSpecs)

	whereSQL := "TRUE"
	var args []any
	var filterErr string
	if q != "" {
		clause, qArgs, err := luceneIDClause(r.Context(), pool, m, q, "je.id", 0)
		if err != nil {
			filterErr = err.Error()
		} else {
			whereSQL = clause
			args = qArgs
		}
	}
	if journalID > 0 {
		args = append(args, journalID)
		whereSQL = fmt.Sprintf("(%s) AND je.journal_id = $%d", whereSQL, len(args))
	}

	var total int
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM finance_accounts.journal_entries je WHERE `+whereSQL, args...).Scan(&total); err != nil {
		internalError(w, "journalEntrySelectPage count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	page = min(page, pages)
	offset := (page - 1) * size
	rows, err := pool.Query(r.Context(), fmt.Sprintf(`
		SELECT je.id, je.datetime, j.name
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.journals j ON j.id = je.journal_id
		WHERE %s
		ORDER BY je.id DESC LIMIT $%d OFFSET $%d`, whereSQL, len(args)+1, len(args)+2), append(args, size, offset)...)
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
			Cells:  []string{formatID(id), dt.In(usersLib.Location(app, r.Context())).Format(time.RFC3339), jName},
		})
	}
	if err := rows.Err(); err != nil {
		internalError(w, "journalEntrySelectPage rows", err)
		return
	}
	action := routePath(app, nameJournalEntrySelect)
	prev, next := buildPaginationHrefs(webcomponents.PickerBase(action, vals), page, pages, size, q, "", cols)
	// An entry is created inside a journal, so the create button only exists once the picker is scoped to one.
	createHref := ""
	if journalID > 0 {
		createHref = webcomponents.AppendQuery(routePath(app, nameJournalEntryCreate, "journal_id", formatID(journalID)), "for", webcomponents.SanitizeForID(forID))
	}
	renderPage(app, w, r, fragments.Page{
		Title: "Select Journal Entry",
		Modal: true,
		Main: fragments.PickerPage(fragments.PickerView{
			Title:      "Select Journal Entry",
			StorageKey: "finance-journal-entries-picker",
			Action:     action,
			ForID:      forID,
			Query:      q,
			Schema:     luceneSchema(app, "journal_entry"),
			CreateHref: createHref,
			Error:      filterErr,
			Columns:    cols,
			Enabled:    enabled,
			ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "datetime", Label: "Date"}, {Key: "journal", Label: "Journal"}},
			Rows:       tableRows,
			Page:       page,
			PageSize:   size,
			Pages:      pages,
			PrevHref:   prev,
			NextHref:   next,
			EmptyText:  "No journal entries match.",
		}),
	})
}

func sourceDocSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "sourceDocSelectPage pool", err)
		return
	}
	m, err := modelByName(app, "source_doc")
	if err != nil {
		internalError(w, "sourceDocSelectPage model", err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), sourceDocColSpecs)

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
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM finance_accounts.source_docs WHERE `+whereSQL, args...).Scan(&total); err != nil {
		internalError(w, "sourceDocSelectPage count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	page = min(page, pages)
	offset := (page - 1) * size
	rows, err := pool.Query(r.Context(), fmt.Sprintf(
		`SELECT id, source_doc_type, source_doc_id FROM finance_accounts.source_docs WHERE %s ORDER BY id DESC LIMIT $%d OFFSET $%d`,
		whereSQL, len(args)+1, len(args)+2), append(args, size, offset)...)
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
	if err := rows.Err(); err != nil {
		internalError(w, "sourceDocSelectPage rows", err)
		return
	}
	action := routePath(app, nameSourceDocSelect)
	prev, next := buildPaginationHrefs(webcomponents.PickerBase(action, vals), page, pages, size, q, "", cols)
	// Source documents are written by the module that owns each document type, never by hand,
	// so this picker has no create button.
	renderPage(app, w, r, fragments.Page{
		Title: "Select Source Document",
		Modal: true,
		Main: fragments.PickerPage(fragments.PickerView{
			Title:      "Select Source Document",
			StorageKey: "finance-source-docs-picker",
			Action:     action,
			ForID:      forID,
			Query:      q,
			Schema:     luceneSchema(app, "source_doc"),
			Error:      filterErr,
			Columns:    cols,
			Enabled:    enabled,
			ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "type", Label: "Type"}, {Key: "doc_id", Label: "Doc ID"}},
			Rows:       tableRows,
			Page:       page,
			PageSize:   size,
			Pages:      pages,
			PrevHref:   prev,
			NextHref:   next,
			EmptyText:  "No source documents match.",
		}),
	})
}
