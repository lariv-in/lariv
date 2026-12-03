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
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var customDocColSpecs = []webcomponents.ColumnSpec{
	{Key: "title", Label: "Title"},
	{Key: "datetime", Label: "Date"},
}

func customDocsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "customDocsListPage pool", err)
		return
	}
	m, err := modelByName(app, "custom_source_doc")
	if err != nil {
		internalError(w, "customDocsListPage model", err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), customDocColSpecs)

	whereSQL := "TRUE"
	var args []any
	var filterErr string
	if q != "" {
		clause, qArgs, err := luceneIDClause(r.Context(), pool, m, q, "c.id", 0)
		if err != nil {
			filterErr = err.Error()
		} else {
			whereSQL = clause
			args = qArgs
		}
	}
	var total int
	if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s AS c WHERE %s`, m.TableIdent(), whereSQL), args...).Scan(&total); err != nil {
		internalError(w, "customDocsListPage count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	rows, err := pool.Query(r.Context(), fmt.Sprintf(`
		SELECT c.id, c.title, je.datetime
		FROM finance_accounts.custom_source_docs c
		JOIN finance_accounts.journal_entries je ON je.id = c.journal_entry_id
		WHERE %s ORDER BY c.id DESC LIMIT $%d OFFSET $%d`, whereSQL, len(args)+1, len(args)+2),
		append(args, size, offset)...,
	)
	if err != nil {
		internalError(w, "customDocsListPage query", err)
		return
	}
	defer rows.Close()
	var tableRows []fragments.TableRow
	for rows.Next() {
		var id int64
		var title string
		var dt time.Time
		if err := rows.Scan(&id, &title, &dt); err != nil {
			internalError(w, "customDocsListPage scan", err)
			return
		}
		idStr := formatID(id)
		tableRows = append(tableRows, fragments.TableRow{
			IDText:     idStr,
			Href:       routePath(app, nameCustomDocDetail, "id", idStr),
			EditHref:   routePath(app, nameCustomDocEdit, "id", idStr),
			DeleteHref: routePath(app, nameCustomDocDelete, "id", idStr),
			Title:      title,
			Cells:      []string{title, dt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04")},
		})
	}
	action := routePath(app, nameCustomDocsList)
	prev, next := buildPaginationHrefs(action, page, pages, size, q, "", cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Transactions",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Transactions"}},
		Sidebar: accountingSidebar(app, "custom-source-docs"),
		Main: fragments.ListPage(fragments.ListView{
			Title:       "Transactions",
			StorageKey:  "finance-custom-docs-list",
			Action:      action,
			Query:       q,
			Schema:      luceneSchema(app, "custom_source_doc"),
			CreateHref:  routePath(app, nameCustomDocCreate),
			CreateLabel: "New transaction",
			Error:       filterErr,
			Columns:     cols,
			Enabled:     enabled,
			ColHeaders:  []fragments.Column{{Key: "title", Label: "Title"}, {Key: "datetime", Label: "Date"}},
			Rows:        tableRows,
			Page:        page,
			PageSize:    size,
			Pages:       pages,
			PrevHref:    prev,
			NextHref:    next,
			EmptyText:   "No transactions match.",
		}),
	})
}

func customDocDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "customDocDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var doc CustomSourceDoc
	err = pool.QueryRow(r.Context(),
		`SELECT id, title, content, created_by_id, journal_entry_id, attached_vnode_id FROM finance_accounts.custom_source_docs WHERE id = $1`, id,
	).Scan(&doc.ID, &doc.Title, &doc.Content, &doc.CreatedByID, &doc.JournalEntryID, &doc.AttachedVNodeID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "customDocDetailPage query", err)
		return
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   doc.Title,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Transactions", Href: routePath(app, nameCustomDocsList)}, {Label: doc.Title}},
		Sidebar: accountingSidebar(app, "custom-source-docs"),
		Main: fragments.DetailPage(fragments.DetailView{
			Title: doc.Title,
			Fields: []fragments.DetailField{
				{Label: "Title", Value: doc.Title},
				{Label: "Content", Value: doc.Content},
				{Label: "Journal Entry", Value: fmt.Sprintf("Entry #%d", doc.JournalEntryID), Href: routePath(app, nameJournalEntryDetail, "id", formatID(doc.JournalEntryID))},
			},
			Actions: []fragments.DetailAction{
				{Label: "Edit", Href: routePath(app, nameCustomDocEdit, "id", idStr), Variant: "primary"},
			},
		}),
	})
}

func customDocCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	journalID, journalDisplay := "", ""
	if pool, err := poolFromBus(app); err == nil {
		var jid int64
		var jname string
		if err := pool.QueryRow(r.Context(), `SELECT id, name FROM finance_accounts.journals WHERE name = 'General' LIMIT 1`).Scan(&jid, &jname); err == nil && jid > 0 {
			journalID = formatID(jid)
			journalDisplay = jname
		}
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "New Transaction",
		Sidebar: accountingSidebar(app, "custom-source-docs"),
		Modal:   true,
		Main: fragments.CustomDocForm(fragments.CustomDocFormView{
			Title:          "New Transaction",
			Action:         routePath(app, nameCustomDocCreateSubmit),
			Submit:         "Create",
			Cancel:         routePath(app, nameCustomDocsList),
			Datetime:       financecommon.FormatDatetimeLocal(time.Now(), usersLib.Location(app, r.Context())),
			JournalID:      journalID,
			JournalDisplay: journalDisplay,
			JournalPicker:  routePath(app, nameJournalSelect) + "?for=journal",
			VNodePicker:    "/dashboard/filesystem/pick?for=vnode",
			LinesJSON:      "[]",
			AccountPicker:  routePath(app, nameAccountSelect) + "?leaf=1",
		}),
	})
}

func customDocCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "customDocCreateSubmit pool", err)
		return
	}
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	vals := requestValues(r)
	title := strings.TrimSpace(vals.Get("title"))
	content := vals.Get("content")
	dtStr := strings.TrimSpace(vals.Get("datetime"))
	journalID := parsePositiveInt64(vals.Get("journal_id"))
	vnodeID := parsePositiveInt64(vals.Get("attached_vnode_id"))
	linesRaw := strings.TrimSpace(vals.Get("lines"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Transaction",
			Sidebar: accountingSidebar(app, "custom-source-docs"),
			Main: fragments.CustomDocForm(fragments.CustomDocFormView{
				Title:         "New Transaction",
				Action:        routePath(app, nameCustomDocCreateSubmit),
				Submit:        "Create",
				Cancel:        routePath(app, nameCustomDocsList),
				Error:         msg,
				DocTitle:      title,
				Content:       content,
				Datetime:      dtStr,
				JournalID:     vals.Get("journal_id"),
				JournalPicker: routePath(app, nameJournalSelect) + "?for=journal",
				VNodeID:       vals.Get("attached_vnode_id"),
				VNodePicker:   "/dashboard/filesystem/pick?for=vnode",
				LinesJSON:     linesRaw,
				AccountPicker: routePath(app, nameAccountSelect) + "?leaf=1",
			}),
		})
	}
	if title == "" {
		renderErr("Title is required.")
		return
	}
	dt, err := financecommon.ParseDatetime(dtStr, usersLib.Location(app, r.Context()))
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	if journalID <= 0 {
		renderErr("Journal is required.")
		return
	}
	var lines []JournalLineSpec
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil {
		renderErr("Invalid lines JSON: " + err.Error())
		return
	}
	id, err := withTx(r.Context(), pool, func(tx pgx.Tx) (int64, error) {
		createSD, _ := app.GetItem[CreateSourceDocFunc](busNamespace, "services", "create_source_doc")
		insertJE, _ := app.GetItem[InsertJournalEntryFunc](busNamespace, "services", "insert_journal_entry")
		updateSD, _ := app.GetItem[UpdateSourceDocIDFunc](busNamespace, "services", "update_source_doc_id")
		sdID, err := createSD(r.Context(), tx, CustomSourceDocType, 0)
		if err != nil {
			return 0, err
		}
		jeID, _, err := insertJE(r.Context(), tx, dt, sdID, journalID, lines)
		if err != nil {
			return 0, err
		}
		var vnArg any
		if vnodeID > 0 {
			vnArg = vnodeID
		}
		var docID int64
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO finance_accounts.custom_source_docs (created_at, updated_at, title, content, created_by_id, journal_entry_id, attached_vnode_id)
			VALUES (now(), now(), $1, $2, $3, $4, $5) RETURNING id`,
			title, content, actor.UserID, jeID, vnArg,
		).Scan(&docID); err != nil {
			return 0, err
		}
		if err := updateSD(r.Context(), tx, sdID, docID); err != nil {
			return 0, err
		}
		return docID, nil
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameCustomDocDetail, "id", formatID(id)), http.StatusSeeOther)
}

func customDocEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "customDocEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var doc CustomSourceDoc
	err = pool.QueryRow(r.Context(),
		`SELECT id, title, content, journal_entry_id, attached_vnode_id FROM finance_accounts.custom_source_docs WHERE id = $1`, id,
	).Scan(&doc.ID, &doc.Title, &doc.Content, &doc.JournalEntryID, &doc.AttachedVNodeID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "customDocEditForm query", err)
		return
	}
	idStr := formatID(id)
	var vnStr string
	if doc.AttachedVNodeID != nil {
		vnStr = formatID(*doc.AttachedVNodeID)
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Transaction",
		Sidebar: accountingSidebar(app, "custom-source-docs"),
		Modal:   true,
		Main: fragments.CustomDocForm(fragments.CustomDocFormView{
			Title:         "Edit Transaction",
			Action:        routePath(app, nameCustomDocEditSubmit, "id", idStr),
			Submit:        "Save",
			DeleteHref:    routePath(app, nameCustomDocDelete, "id", idStr),
			DocTitle:      doc.Title,
			Content:       doc.Content,
			VNodeID:       vnStr,
			VNodePicker:   "/dashboard/filesystem/pick?for=vnode",
			JournalPicker: routePath(app, nameJournalSelect) + "?for=journal",
		}),
	})
}

func customDocEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "customDocEditSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	vals := requestValues(r)
	title := strings.TrimSpace(vals.Get("title"))
	content := vals.Get("content")
	vnodeID := parsePositiveInt64(vals.Get("attached_vnode_id"))
	if title == "" {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Transaction",
			Sidebar: accountingSidebar(app, "custom-source-docs"),
			Main: fragments.CustomDocForm(fragments.CustomDocFormView{
				Title:      "Edit Transaction",
				Action:     routePath(app, nameCustomDocEditSubmit, "id", idStr),
				Submit:     "Save",
				DeleteHref: routePath(app, nameCustomDocDelete, "id", idStr),
				Error:      "Title is required.",
				DocTitle:   title,
				Content:    content,
			}),
		})
		return
	}
	var vnArg any
	if vnodeID > 0 {
		vnArg = vnodeID
	}
	tag, err := pool.Exec(r.Context(), `
		UPDATE finance_accounts.custom_source_docs SET updated_at = now(), title = $1, content = $2, attached_vnode_id = $3 WHERE id = $4`,
		title, content, vnArg, id)
	if err != nil {
		internalError(w, "customDocEditSubmit update", err)
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameCustomDocDetail, "id", idStr), http.StatusSeeOther)
}

func customDocDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Transaction",
		Sidebar: accountingSidebar(app, "custom-source-docs"),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Delete Transaction",
			Message: "Delete this transaction?",
			Action:  routePath(app, nameCustomDocDeleteSubmit, "id", idStr),
			Cancel:  routePath(app, nameCustomDocDetail, "id", idStr),
		}),
	})
}

func customDocDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "customDocDeleteSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	_, err = withTx(r.Context(), pool, func(tx pgx.Tx) (struct{}, error) {
		var jeID, sdID int64
		var isMutable bool
		err := tx.QueryRow(r.Context(), `
			SELECT c.journal_entry_id, je.source_doc_id, j.is_mutable
			FROM finance_accounts.custom_source_docs c
			JOIN finance_accounts.journal_entries je ON je.id = c.journal_entry_id
			JOIN finance_accounts.journals j ON j.id = je.journal_id
			WHERE c.id = $1 FOR UPDATE OF c`, id).Scan(&jeID, &sdID, &isMutable)
		if err != nil {
			return struct{}{}, err
		}
		if !isMutable {
			return struct{}{}, errors.New("cannot delete transaction in an immutable journal")
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM finance_accounts.custom_source_docs WHERE id = $1`, id); err != nil {
			return struct{}{}, err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM finance_accounts.journal_entry_items WHERE journal_entry_id = $1`, jeID); err != nil {
			return struct{}{}, err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM finance_accounts.journal_entries WHERE id = $1`, jeID); err != nil {
			return struct{}{}, err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM finance_accounts.source_docs WHERE id = $1`, sdID); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, nil
	})
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Transaction",
			Sidebar: accountingSidebar(app, "custom-source-docs"),
			Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
				Title:   "Delete Transaction",
				Message: "Delete this transaction?",
				Action:  routePath(app, nameCustomDocDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameCustomDocDetail, "id", idStr),
				Error:   err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameCustomDocsList), http.StatusSeeOther)
}

var templateColSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "remarks", Label: "Remarks"},
}

func templatesListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryTemplatesTable(app, w, r, false)
}

func templateSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryTemplatesTable(app, w, r, true)
}

func queryTemplatesTable(app *core.App, w http.ResponseWriter, r *http.Request, picker bool) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "templates pool", err)
		return
	}
	m, err := modelByName(app, "custom_source_doc_template")
	if err != nil {
		internalError(w, "templates model", err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), templateColSpecs)
	whereSQL := "TRUE"
	var args []any
	var filterErr string
	if q != "" {
		clause, qArgs, err := luceneIDClause(r.Context(), pool, m, q, "c.id", 0)
		if err != nil {
			filterErr = err.Error()
		} else {
			whereSQL = clause
			args = qArgs
		}
	}
	var total int
	if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s AS c WHERE %s`, m.TableIdent(), whereSQL), args...).Scan(&total); err != nil {
		internalError(w, "templates count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	rows, err := pool.Query(r.Context(),
		fmt.Sprintf(`SELECT id, name, COALESCE(remarks, '') FROM %s AS c WHERE %s ORDER BY id DESC LIMIT $%d OFFSET $%d`, m.TableIdent(), whereSQL, len(args)+1, len(args)+2),
		append(args, size, offset)...,
	)
	if err != nil {
		internalError(w, "templates query", err)
		return
	}
	defer rows.Close()
	var tableRows []fragments.TableRow
	for rows.Next() {
		var id int64
		var name, remarks string
		if err := rows.Scan(&id, &name, &remarks); err != nil {
			internalError(w, "templates scan", err)
			return
		}
		idStr := formatID(id)
		row := fragments.TableRow{
			IDText: idStr,
			Href:   routePath(app, nameTemplateDetail, "id", idStr),
			Title:  name,
			Cells:  []string{name, remarks},
		}
		if !picker {
			row.EditHref = routePath(app, nameTemplateEdit, "id", idStr)
			row.DeleteHref = routePath(app, nameTemplateDelete, "id", idStr)
		}
		tableRows = append(tableRows, row)
	}
	headers := []fragments.Column{{Key: "name", Label: "Name"}, {Key: "remarks", Label: "Remarks"}}
	if picker {
		action := routePath(app, nameTemplateSelect)
		prev, next := buildPaginationHrefs(webcomponents.PickerBase(action, vals), page, pages, size, q, "", cols)
		renderPage(app, w, r, fragments.Page{
			Title: "Select Transaction Template",
			Main: fragments.PickerPage(fragments.PickerView{
				Title:      "Select Transaction Template",
				StorageKey: "finance-templates-picker",
				Action:     action,
				ForID:      forID,
				Query:      q,
				Schema:     luceneSchema(app, "custom_source_doc_template"),
				CreateHref: webcomponents.AppendQuery(routePath(app, nameTemplateCreate), "for", webcomponents.SanitizeForID(forID)),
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
				EmptyText:  "No templates match.",
			}),
		})
		return
	}
	action := routePath(app, nameTemplatesList)
	prev, next := buildPaginationHrefs(action, page, pages, size, q, "", cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Transaction Templates",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Transaction Templates"}},
		Sidebar: accountingSidebar(app, "transaction-templates"),
		Main: fragments.ListPage(fragments.ListView{
			Title:       "Transaction Templates",
			StorageKey:  "finance-templates-list",
			Action:      action,
			Query:       q,
			Schema:      luceneSchema(app, "custom_source_doc_template"),
			CreateHref:  routePath(app, nameTemplateCreate),
			CreateLabel: "New template",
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
			EmptyText:   "No templates match.",
		}),
	})
}

func templateDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "templateDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var name, remarks, vars string
	err = pool.QueryRow(r.Context(), `SELECT name, COALESCE(remarks, ''), variables FROM finance_accounts.custom_source_doc_templates WHERE id = $1`, id).
		Scan(&name, &remarks, &vars)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "templateDetailPage query", err)
		return
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   name,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Transaction Templates", Href: routePath(app, nameTemplatesList)}, {Label: name}},
		Sidebar: namedRecordSidebar(app, "transaction-templates", recordTitle("Template: ", name, id), "Template Detail", routePath(app, nameTemplateDetail, "id", idStr)),
		Main: fragments.DetailPage(fragments.DetailView{
			Title: name,
			Fields: []fragments.DetailField{
				{Label: "Name", Value: name},
				{Label: "Remarks", Value: remarks},
				{Label: "Variables", Value: vars},
			},
			Actions: []fragments.DetailAction{
				{Label: "Edit", Href: routePath(app, nameTemplateEdit, "id", idStr), Modal: true, Variant: "primary"},
			},
		}),
	})
}

func templateCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Transaction Template",
		Sidebar: accountingSidebar(app, "transaction-templates"),
		Modal:   true,
		Main: fragments.TemplateForm(fragments.TemplateFormView{
			Title:         "New Transaction Template",
			Action:        webcomponents.WithFor(routePath(app, nameTemplateCreateSubmit), r),
			Submit:        "Create",
			Cancel:        routePath(app, nameTemplatesList),
			VariablesJSON: "{}",
			LinesJSON:     "[]",
			VNodePicker:   "/dashboard/filesystem/pick?for=vnode",
			AccountPicker: routePath(app, nameAccountSelect) + "?leaf=1",
		}),
	})
}

func templateCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "templateCreateSubmit pool", err)
		return
	}
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	remarks := strings.TrimSpace(vals.Get("remarks"))
	varsRaw := strings.TrimSpace(vals.Get("variables"))
	linesRaw := strings.TrimSpace(vals.Get("lines"))
	vnodeID := parsePositiveInt64(vals.Get("attached_vnode_id"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Transaction Template",
			Sidebar: accountingSidebar(app, "transaction-templates"),
			Main: fragments.TemplateForm(fragments.TemplateFormView{
				Title:         "New Transaction Template",
				Action:        webcomponents.WithFor(routePath(app, nameTemplateCreateSubmit), r),
				Submit:        "Create",
				Cancel:        routePath(app, nameTemplatesList),
				Error:         msg,
				Name:          name,
				Remarks:       remarks,
				VariablesJSON: varsRaw,
				LinesJSON:     linesRaw,
				VNodeID:       vals.Get("attached_vnode_id"),
				VNodePicker:   "/dashboard/filesystem/pick?for=vnode",
				AccountPicker: routePath(app, nameAccountSelect) + "?leaf=1",
			}),
		})
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	schema, err := formula.ParseSchema(varsRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	lines, err := financecommon.ParseTemplateLines(linesRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if err := financecommon.ValidateTemplateLines(lines, schema); err != nil {
		renderErr(err.Error())
		return
	}

	id, err := withTx(r.Context(), pool, func(tx pgx.Tx) (int64, error) {
		accountIDs := make([]int64, 0, len(lines))
		for _, l := range lines {
			accountIDs = append(accountIDs, l.AccountID)
		}
		if err := ensureLeafAccountsTx(r.Context(), tx, accountIDs); err != nil {
			return 0, err
		}
		var vnArg any
		if vnodeID > 0 {
			vnArg = vnodeID
		}
		var remArg any
		if remarks != "" {
			remArg = remarks
		}
		schemaJSON, _ := formula.SchemaToJSON(schema)
		var tid int64
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO finance_accounts.custom_source_doc_templates (created_at, updated_at, name, remarks, variables, attached_vnode_id)
			VALUES (now(), now(), $1, $2, $3, $4) RETURNING id`, name, remArg, schemaJSON, vnArg).Scan(&tid); err != nil {
			return 0, err
		}
		for _, l := range lines {
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO finance_accounts.custom_source_doc_journal_entry_item_templates (created_at, updated_at, custom_source_doc_template_id, account_id, formula)
				VALUES (now(), now(), $1, $2, $3)`, tid, l.AccountID, l.Formula); err != nil {
				return 0, err
			}
		}
		return tid, nil
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, formatID(id), name, routePath(app, nameTemplateDetail, "id", formatID(id)), nil)
}

func templateEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "templateEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var name, remarks, vars string
	var vnID *int64
	err = pool.QueryRow(r.Context(), `
		SELECT name, COALESCE(remarks, ''), variables, attached_vnode_id FROM finance_accounts.custom_source_doc_templates WHERE id = $1`, id,
	).Scan(&name, &remarks, &vars, &vnID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "templateEditForm query", err)
		return
	}
	rows, err := pool.Query(r.Context(), `
		SELECT account_id, formula FROM finance_accounts.custom_source_doc_journal_entry_item_templates
		WHERE custom_source_doc_template_id = $1 ORDER BY id`, id)
	if err != nil {
		internalError(w, "templateEditForm lines", err)
		return
	}
	defer rows.Close()
	var lines []financecommon.TemplateLineSpec
	for rows.Next() {
		var l financecommon.TemplateLineSpec
		if err := rows.Scan(&l.AccountID, &l.Formula); err != nil {
			internalError(w, "templateEditForm line scan", err)
			return
		}
		lines = append(lines, l)
	}
	linesBytes, _ := json.Marshal(lines)
	if len(lines) == 0 {
		linesBytes = []byte("[]")
	}
	var vnStr string
	if vnID != nil {
		vnStr = formatID(*vnID)
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Transaction Template",
		Sidebar: namedRecordSidebar(app, "transaction-templates", recordTitle("Template: ", name, id), "Template Detail", routePath(app, nameTemplateDetail, "id", idStr)),
		Modal:   true,
		Main: fragments.TemplateForm(fragments.TemplateFormView{
			Title:         "Edit Transaction Template",
			Action:        routePath(app, nameTemplateEditSubmit, "id", idStr),
			Submit:        "Save",
			DeleteHref:    routePath(app, nameTemplateDelete, "id", idStr),
			Name:          name,
			Remarks:       remarks,
			VariablesJSON: vars,
			LinesJSON:     string(linesBytes),
			VNodeID:       vnStr,
			VNodePicker:   "/dashboard/filesystem/pick?for=vnode",
			AccountPicker: routePath(app, nameAccountSelect) + "?leaf=1",
		}),
	})
}

func templateEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "templateEditSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	remarks := strings.TrimSpace(vals.Get("remarks"))
	varsRaw := strings.TrimSpace(vals.Get("variables"))
	linesRaw := strings.TrimSpace(vals.Get("lines"))
	vnodeID := parsePositiveInt64(vals.Get("attached_vnode_id"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Transaction Template",
			Sidebar: namedRecordSidebar(app, "transaction-templates", recordTitle("Template: ", name, id), "Template Detail", routePath(app, nameTemplateDetail, "id", idStr)),
			Main: fragments.TemplateForm(fragments.TemplateFormView{
				Title:         "Edit Transaction Template",
				Action:        routePath(app, nameTemplateEditSubmit, "id", idStr),
				Submit:        "Save",
				DeleteHref:    routePath(app, nameTemplateDelete, "id", idStr),
				Error:         msg,
				Name:          name,
				Remarks:       remarks,
				VariablesJSON: varsRaw,
				LinesJSON:     linesRaw,
				VNodeID:       vals.Get("attached_vnode_id"),
				VNodePicker:   "/dashboard/filesystem/pick?for=vnode",
				AccountPicker: routePath(app, nameAccountSelect) + "?leaf=1",
			}),
		})
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	schema, err := formula.ParseSchema(varsRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	lines, err := financecommon.ParseTemplateLines(linesRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if err := financecommon.ValidateTemplateLines(lines, schema); err != nil {
		renderErr(err.Error())
		return
	}

	_, err = withTx(r.Context(), pool, func(tx pgx.Tx) (struct{}, error) {
		accountIDs := make([]int64, 0, len(lines))
		for _, l := range lines {
			accountIDs = append(accountIDs, l.AccountID)
		}
		if err := ensureLeafAccountsTx(r.Context(), tx, accountIDs); err != nil {
			return struct{}{}, err
		}
		var vnArg any
		if vnodeID > 0 {
			vnArg = vnodeID
		}
		var remArg any
		if remarks != "" {
			remArg = remarks
		}
		schemaJSON, _ := formula.SchemaToJSON(schema)
		tag, err := tx.Exec(r.Context(), `
			UPDATE finance_accounts.custom_source_doc_templates
			SET updated_at = now(), name = $1, remarks = $2, variables = $3, attached_vnode_id = $4
			WHERE id = $5`, name, remArg, schemaJSON, vnArg, id)
		if err != nil {
			return struct{}{}, err
		}
		if tag.RowsAffected() == 0 {
			return struct{}{}, errors.New("template not found")
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM finance_accounts.custom_source_doc_journal_entry_item_templates WHERE custom_source_doc_template_id = $1`, id); err != nil {
			return struct{}{}, err
		}
		for _, l := range lines {
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO finance_accounts.custom_source_doc_journal_entry_item_templates (created_at, updated_at, custom_source_doc_template_id, account_id, formula)
				VALUES (now(), now(), $1, $2, $3)`, id, l.AccountID, l.Formula); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameTemplateDetail, "id", idStr), http.StatusSeeOther)
}

func templateDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Transaction Template",
		Sidebar: namedRecordSidebar(app, "transaction-templates", recordTitle("Template: ", "", id), "Template Detail", routePath(app, nameTemplateDetail, "id", idStr)),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Delete Transaction Template",
			Message: "Delete this transaction template?",
			Action:  routePath(app, nameTemplateDeleteSubmit, "id", idStr),
			Cancel:  routePath(app, nameTemplateDetail, "id", idStr),
		}),
	})
}

func templateDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "templateDeleteSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	tag, err := pool.Exec(r.Context(), `DELETE FROM finance_accounts.custom_source_doc_templates WHERE id = $1`, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Transaction Template",
			Sidebar: namedRecordSidebar(app, "transaction-templates", recordTitle("Template: ", "", id), "Template Detail", routePath(app, nameTemplateDetail, "id", idStr)),
			Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
				Title:   "Delete Transaction Template",
				Message: "Delete this transaction template?",
				Action:  routePath(app, nameTemplateDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameTemplateDetail, "id", idStr),
				Error:   err.Error(),
			}),
		})
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameTemplatesList), http.StatusSeeOther)
}
