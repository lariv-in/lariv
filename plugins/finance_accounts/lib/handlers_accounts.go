package lib

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var accountColSpecs = []webcomponents.ColumnSpec{
	{Key: "code", Label: "Code"},
	{Key: "name", Label: "Name"},
	{Key: "balance_type", Label: "Balance Type"},
	{Key: "is_group", Label: "Group"},
}

func accountsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountsListPage pool", err)
		return
	}
	m, err := modelByName(app, "account")
	if err != nil {
		internalError(w, "accountsListPage model", err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sortParam := strings.TrimSpace(vals.Get("sort"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), accountColSpecs)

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
	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, m.TableIdent(), whereSQL)
	if err := pool.QueryRow(r.Context(), countSQL, args...).Scan(&total); err != nil {
		internalError(w, "accountsListPage count", err)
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
	limitArg := len(args) + 1
	offsetArg := len(args) + 2
	listSQL := fmt.Sprintf(
		`SELECT id, code, name, balance_type::text, is_group FROM %s WHERE %s ORDER BY code ASC, id ASC LIMIT $%d OFFSET $%d`,
		m.TableIdent(), whereSQL, limitArg, offsetArg,
	)
	rows, err := pool.Query(r.Context(), listSQL, append(args, size, offset)...)
	if err != nil {
		internalError(w, "accountsListPage query", err)
		return
	}
	defer rows.Close()

	var tableRows []fragments.TableRow
	for rows.Next() {
		var id int64
		var code int32
		var name, btype string
		var isGroup bool
		if err := rows.Scan(&id, &code, &name, &btype, &isGroup); err != nil {
			internalError(w, "accountsListPage scan", err)
			return
		}
		grp := "No"
		if isGroup {
			grp = "Yes"
		}
		tableRows = append(tableRows, fragments.TableRow{
			IDText: formatID(id),
			Href:   routePath(app, nameAccountDetail, "id", formatID(id)),
			Title:  fmt.Sprintf("%d — %s", code, name),
			Cells:  []string{strconv.Itoa(int(code)), name, btype, grp},
		})
	}
	if err := rows.Err(); err != nil {
		internalError(w, "accountsListPage rows", err)
		return
	}

	listHref := routePath(app, nameAccountsList)
	prev, next := buildPaginationHrefs(listHref, page, pages, q, sortParam, cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Accounts",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: listHref}, {Label: "Accounts"}},
		Sidebar: accountingSidebar(app, "accounts"),
		Main: fragments.ListPage(fragments.ListView{
			Title:       "Chart of Accounts",
			StorageKey:  "finance-accounts-list",
			Action:      listHref,
			Query:       q,
			Schema:      luceneSchema(app, "account"),
			Sort:        sortParam,
			CreateHref:  routePath(app, nameAccountCreate),
			CreateLabel: "New account",
			Error:       filterErr,
			Columns:     cols,
			Enabled:     enabled,
			ColHeaders: []fragments.Column{
				{Key: "code", Label: "Code"},
				{Key: "name", Label: "Name"},
				{Key: "balance_type", Label: "Balance Type"},
				{Key: "is_group", Label: "Group"},
			},
			Rows:      tableRows,
			Page:      page,
			Pages:     pages,
			PrevHref:  prev,
			NextHref:  next,
			EmptyText: "No accounts match.",
		}),
	})
}

func accountSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountSelectPage pool", err)
		return
	}
	m, err := modelByName(app, "account")
	if err != nil {
		internalError(w, "accountSelectPage model", err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	excludeID := parsePositiveInt64(vals.Get("exclude"))
	onlyGroup := vals.Get("group") == "1"
	onlyLeaf := vals.Get("leaf") == "1"
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), accountColSpecs)

	clauses := []string{"TRUE"}
	var args []any
	var filterErr string
	if onlyGroup {
		clauses = append(clauses, "is_group = true")
	} else if onlyLeaf {
		clauses = append(clauses, "is_group = false")
	}
	if excludeID > 0 {
		// Exclude node and all its descendants directly in SQL before pagination.
		args = append(args, excludeID)
		clauses = append(clauses, fmt.Sprintf(`id NOT IN (
			WITH RECURSIVE sub AS (
				SELECT id FROM finance_accounts.accounts WHERE id = $%d
				UNION ALL
				SELECT a.id FROM finance_accounts.accounts a JOIN sub s ON a.parent_id = s.id
			) SELECT id FROM sub
		)`, len(args)))
	}
	if q != "" {
		clause, qArgs, err := luceneIDClause(r.Context(), pool, m, q, "id", len(args))
		if err != nil {
			filterErr = err.Error()
		} else {
			clauses = append(clauses, clause)
			args = append(args, qArgs...)
		}
	}
	whereSQL := strings.Join(clauses, " AND ")

	var total int
	if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, m.TableIdent(), whereSQL), args...).Scan(&total); err != nil {
		internalError(w, "accountSelectPage count", err)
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
	listSQL := fmt.Sprintf(
		`SELECT id, code, name, balance_type::text, is_group FROM %s WHERE %s ORDER BY code ASC, id ASC LIMIT $%d OFFSET $%d`,
		m.TableIdent(), whereSQL, len(args)+1, len(args)+2,
	)
	rows, err := pool.Query(r.Context(), listSQL, append(args, size, offset)...)
	if err != nil {
		internalError(w, "accountSelectPage query", err)
		return
	}
	defer rows.Close()

	var tableRows []fragments.TableRow
	for rows.Next() {
		var id int64
		var code int32
		var name, btype string
		var isGroup bool
		if err := rows.Scan(&id, &code, &name, &btype, &isGroup); err != nil {
			internalError(w, "accountSelectPage scan", err)
			return
		}
		grp := "No"
		if isGroup {
			grp = "Yes"
		}
		tableRows = append(tableRows, fragments.TableRow{
			IDText: formatID(id),
			Title:  fmt.Sprintf("%d — %s", code, name),
			Cells:  []string{strconv.Itoa(int(code)), name, btype, grp},
		})
	}
	if err := rows.Err(); err != nil {
		internalError(w, "accountSelectPage rows", err)
		return
	}

	action := routePath(app, nameAccountSelect)
	prev, next := buildPaginationHrefs(action, page, pages, q, "", cols)
	renderPage(app, w, r, fragments.Page{
		Title: "Select account",
		Main: fragments.PickerPage(fragments.PickerView{
			Title:      "Select account",
			StorageKey: "finance-accounts-picker",
			Action:     action,
			ForID:      forID,
			Query:      q,
			Schema:     luceneSchema(app, "account"),
			CreateHref: routePath(app, nameAccountCreate),
			Error:      filterErr,
			Columns:    cols,
			Enabled:    enabled,
			ColHeaders: []fragments.Column{
				{Key: "code", Label: "Code"},
				{Key: "name", Label: "Name"},
				{Key: "balance_type", Label: "Balance Type"},
				{Key: "is_group", Label: "Group"},
			},
			Rows:      tableRows,
			Page:      page,
			Pages:     pages,
			PrevHref:  prev,
			NextHref:  next,
			EmptyText: "No accounts match.",
		}),
	})
}

func accountDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	var acct Account
	var btype string
	err = pool.QueryRow(r.Context(),
		`SELECT id, name, code, is_group, balance_type::text, parent_id FROM finance_accounts.accounts WHERE id = $1`, id,
	).Scan(&acct.ID, &acct.Name, &acct.Code, &acct.IsGroup, &btype, &acct.ParentID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "accountDetailPage query", err)
		return
	}
	acct.BalanceType = BalanceType(btype)

	bal, err := computeAccountBalance(r.Context(), pool, acct.ID)
	if err != nil {
		internalError(w, "accountDetailPage balance", err)
		return
	}
	curFmt, err := defaultCurrencyFormatFromPool(r.Context(), pool)
	if err != nil {
		internalError(w, "accountDetailPage currency", err)
		return
	}

	fields := []fragments.DetailField{
		{Label: "Code", Value: strconv.Itoa(int(acct.Code))},
		{Label: "Name", Value: acct.Name},
		{Label: "Balance Type", Value: string(acct.BalanceType)},
		{Label: "Group Account", Value: fmt.Sprintf("%t", acct.IsGroup)},
		{Label: "Balance", Value: bal.FormatCurrency(curFmt.Symbol, curFmt.MinorUnit)},
	}
	if acct.ParentID != nil {
		labels, err := loadAccountLabels(r.Context(), pool, []int64{*acct.ParentID})
		if err == nil && labels[*acct.ParentID] != "" {
			fields = append(fields, fragments.DetailField{
				Label: "Parent Account",
				Value: labels[*acct.ParentID],
				Href:  routePath(app, nameAccountDetail, "id", formatID(*acct.ParentID)),
			})
		}
	}

	listHref := routePath(app, nameAccountsList)
	idStr := formatID(acct.ID)
	renderPage(app, w, r, fragments.Page{
		Title: fmt.Sprintf("%d — %s", acct.Code, acct.Name),
		Crumbs: []fragments.Crumb{
			{Label: "Accounting", Href: listHref},
			{Label: "Accounts", Href: listHref},
			{Label: fmt.Sprintf("%d — %s", acct.Code, acct.Name)},
		},
		Sidebar: accountingSidebar(app, "accounts"),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:  fmt.Sprintf("%d — %s", acct.Code, acct.Name),
			Fields: fields,
			Actions: []fragments.DetailAction{
				{Label: "Journal Entries", Href: routePath(app, nameAccountJournalEntries, "id", idStr), Variant: "neutral"},
				{Label: "Journal Items", Href: routePath(app, nameAccountJournalItems, "id", idStr), Variant: "neutral"},
				{Label: "Edit", Href: routePath(app, nameAccountEdit, "id", idStr), Modal: true, Variant: "primary"},
				{Label: "Delete", Href: routePath(app, nameAccountDelete, "id", idStr), Modal: true, Variant: "danger"},
			},
		}),
	})
}

func accountJournalEntriesPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountJournalEntriesPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	vals := requestValues(r)
	page, size := parsePage(vals)
	offset := (page - 1) * size

	var total int
	err = pool.QueryRow(r.Context(), `
		WITH RECURSIVE sub AS (
			SELECT id FROM finance_accounts.accounts WHERE id = $1
			UNION ALL
			SELECT a.id FROM finance_accounts.accounts a JOIN sub s ON a.parent_id = s.id
		)
		SELECT COUNT(DISTINCT jei.journal_entry_id)
		FROM finance_accounts.journal_entry_items jei
		JOIN sub ON sub.id = jei.account_id`, id).Scan(&total)
	if err != nil {
		internalError(w, "accountJournalEntriesPage count", err)
		return
	}
	pages := (total + size - 1) / size
	if pages < 1 {
		pages = 1
	}

	rows, err := pool.Query(r.Context(), `
		WITH RECURSIVE sub AS (
			SELECT id FROM finance_accounts.accounts WHERE id = $1
			UNION ALL
			SELECT a.id FROM finance_accounts.accounts a JOIN sub s ON a.parent_id = s.id
		)
		SELECT DISTINCT je.id, je.datetime, j.name, sd.source_doc_type
		FROM finance_accounts.journal_entries je
		JOIN finance_accounts.journals j ON j.id = je.journal_id
		JOIN finance_accounts.source_docs sd ON sd.id = je.source_doc_id
		JOIN finance_accounts.journal_entry_items jei ON jei.journal_entry_id = je.id
		JOIN sub ON sub.id = jei.account_id
		ORDER BY je.datetime DESC, je.id DESC
		LIMIT $2 OFFSET $3`, id, size, offset)
	if err != nil {
		internalError(w, "accountJournalEntriesPage query", err)
		return
	}
	defer rows.Close()

	var tableRows []fragments.TableRow
	for rows.Next() {
		var jeID int64
		var dt any
		var jName, sdType string
		if err := rows.Scan(&jeID, &dt, &jName, &sdType); err != nil {
			internalError(w, "accountJournalEntriesPage scan", err)
			return
		}
		tableRows = append(tableRows, fragments.TableRow{
			IDText: formatID(jeID),
			Href:   routePath(app, nameJournalEntryDetail, "id", formatID(jeID)),
			Cells:  []string{formatID(jeID), fmt.Sprintf("%v", dt), jName, sdType},
		})
	}
	idStr := formatID(id)
	selfHref := routePath(app, nameAccountJournalEntries, "id", idStr)
	cols := []webcomponents.ColumnOption{
		{Key: "id", Label: "ID", Enabled: true},
		{Key: "datetime", Label: "Date", Enabled: true},
		{Key: "journal", Label: "Journal", Enabled: true},
		{Key: "source", Label: "Source", Enabled: true},
	}
	prev, next := buildPaginationHrefs(selfHref, page, pages, "", "", cols)
	renderPage(app, w, r, fragments.Page{
		Title: "Account Journal Entries",
		Crumbs: []fragments.Crumb{
			{Label: "Accounting", Href: routePath(app, nameAccountsList)},
			{Label: "Account", Href: routePath(app, nameAccountDetail, "id", idStr)},
			{Label: "Journal Entries"},
		},
		Sidebar: accountingSidebar(app, "accounts"),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Journal Entries",
			StorageKey: "finance-account-journal-entries",
			Action:     selfHref,
			Columns:    cols,
			ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "datetime", Label: "Date"}, {Key: "journal", Label: "Journal"}, {Key: "source", Label: "Source"}},
			Rows:       tableRows,
			Page:       page,
			Pages:      pages,
			PrevHref:   prev,
			NextHref:   next,
			EmptyText:  "No journal entries found.",
		}),
	})
}

func accountJournalItemsPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountJournalItemsPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	vals := requestValues(r)
	page, size := parsePage(vals)
	offset := (page - 1) * size

	var total int
	err = pool.QueryRow(r.Context(), `
		WITH RECURSIVE sub AS (
			SELECT id FROM finance_accounts.accounts WHERE id = $1
			UNION ALL
			SELECT a.id FROM finance_accounts.accounts a JOIN sub s ON a.parent_id = s.id
		)
		SELECT COUNT(*) FROM finance_accounts.journal_entry_items jei JOIN sub ON sub.id = jei.account_id`, id).Scan(&total)
	if err != nil {
		internalError(w, "accountJournalItemsPage count", err)
		return
	}
	pages := (total + size - 1) / size
	if pages < 1 {
		pages = 1
	}

	rows, err := pool.Query(r.Context(), `
		WITH RECURSIVE sub AS (
			SELECT id FROM finance_accounts.accounts WHERE id = $1
			UNION ALL
			SELECT a.id FROM finance_accounts.accounts a JOIN sub s ON a.parent_id = s.id
		)
		SELECT jei.journal_entry_id, jei.datetime, a.name, jei.amount
		FROM finance_accounts.journal_entry_items jei
		JOIN finance_accounts.accounts a ON a.id = jei.account_id
		JOIN sub ON sub.id = jei.account_id
		ORDER BY jei.datetime DESC, jei.id DESC
		LIMIT $2 OFFSET $3`, id, size, offset)
	if err != nil {
		internalError(w, "accountJournalItemsPage query", err)
		return
	}
	defer rows.Close()

	var tableRows []fragments.TableRow
	for rows.Next() {
		var jeID int64
		var dt any
		var acctName string
		var amt formula.Decimal
		if err := rows.Scan(&jeID, &dt, &acctName, &amt); err != nil {
			internalError(w, "accountJournalItemsPage scan", err)
			return
		}
		tableRows = append(tableRows, fragments.TableRow{
			IDText: formatID(jeID),
			Href:   routePath(app, nameJournalEntryDetail, "id", formatID(jeID)),
			Cells:  []string{formatID(jeID), fmt.Sprintf("%v", dt), acctName, amt.String()},
		})
	}
	idStr := formatID(id)
	selfHref := routePath(app, nameAccountJournalItems, "id", idStr)
	cols := []webcomponents.ColumnOption{
		{Key: "entry", Label: "Entry", Enabled: true},
		{Key: "datetime", Label: "Date", Enabled: true},
		{Key: "account", Label: "Account", Enabled: true},
		{Key: "amount", Label: "Amount", Enabled: true},
	}
	prev, next := buildPaginationHrefs(selfHref, page, pages, "", "", cols)
	renderPage(app, w, r, fragments.Page{
		Title: "Account Journal Items",
		Crumbs: []fragments.Crumb{
			{Label: "Accounting", Href: routePath(app, nameAccountsList)},
			{Label: "Account", Href: routePath(app, nameAccountDetail, "id", idStr)},
			{Label: "Journal Items"},
		},
		Sidebar: accountingSidebar(app, "accounts"),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Journal Entry Items",
			StorageKey: "finance-account-journal-items",
			Action:     selfHref,
			Columns:    cols,
			ColHeaders: []fragments.Column{{Key: "entry", Label: "Entry"}, {Key: "datetime", Label: "Date"}, {Key: "account", Label: "Account"}, {Key: "amount", Label: "Amount"}},
			Rows:       tableRows,
			Page:       page,
			Pages:      pages,
			PrevHref:   prev,
			NextHref:   next,
			EmptyText:  "No journal entry items found.",
		}),
	})
}

func accountCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Account",
		Crumbs:  []fragments.Crumb{{Label: "Accounts", Href: routePath(app, nameAccountsList)}, {Label: "New"}},
		Sidebar: accountingSidebar(app, "accounts"),
		Modal:   !wantsDocument(r),
		Main: fragments.AccountForm(fragments.AccountFormView{
			Title:        "New Account",
			Action:       routePath(app, nameAccountCreateSubmit),
			Submit:       "Create",
			Cancel:       routePath(app, nameAccountsList),
			BalanceType:  string(BalanceDebit),
			ParentPicker: routePath(app, nameAccountSelect) + "?group=1",
		}),
	})
}

func accountCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	codeStr := strings.TrimSpace(vals.Get("code"))
	btype := strings.TrimSpace(vals.Get("balance_type"))
	isGroup := checkboxChecked(vals, "is_group")
	parentID := parsePositiveInt64(vals.Get("parent_id"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Account",
			Sidebar: accountingSidebar(app, "accounts"),
			Main: fragments.AccountForm(fragments.AccountFormView{
				Title:        "New Account",
				Action:       routePath(app, nameAccountCreateSubmit),
				Submit:       "Create",
				Cancel:       routePath(app, nameAccountsList),
				Error:        msg,
				Name:         name,
				Code:         codeStr,
				IsGroup:      isGroup,
				BalanceType:  btype,
				ParentID:     vals.Get("parent_id"),
				ParentPicker: routePath(app, nameAccountSelect) + "?group=1",
			}),
		})
	}

	if name == "" {
		renderErr("Name is required.")
		return
	}
	code, err := strconv.Atoi(codeStr)
	if err != nil || code <= 0 {
		renderErr("Code must be a positive integer.")
		return
	}
	if btype != string(BalanceDebit) && btype != string(BalanceCredit) {
		renderErr("Balance Type must be Debit or Credit.")
		return
	}

	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountCreateSubmit pool", err)
		return
	}

	var id int64
	_, err = withTx(r.Context(), pool, func(tx pgx.Tx) (struct{}, error) {
		var pArg any
		if parentID > 0 {
			var pGroup bool
			if err := tx.QueryRow(r.Context(), `SELECT is_group FROM finance_accounts.accounts WHERE id = $1`, parentID).Scan(&pGroup); err != nil {
				return struct{}{}, errors.New("parent account not found")
			}
			if !pGroup {
				return struct{}{}, errors.New("parent account must be a group account")
			}
			pArg = parentID
		}
		return struct{}{}, tx.QueryRow(r.Context(), `
			INSERT INTO finance_accounts.accounts (created_at, updated_at, name, code, is_group, balance_type, parent_id)
			VALUES (now(), now(), $1, $2, $3, $4::finance_accounts.balance_type, $5) RETURNING id`,
			name, code, isGroup, btype, pArg,
		).Scan(&id)
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameAccountDetail, "id", formatID(id)), http.StatusSeeOther)
}

func accountEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var acct Account
	var btype string
	err = pool.QueryRow(r.Context(),
		`SELECT id, name, code, is_group, balance_type::text, parent_id FROM finance_accounts.accounts WHERE id = $1`, id,
	).Scan(&acct.ID, &acct.Name, &acct.Code, &acct.IsGroup, &btype, &acct.ParentID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "accountEditForm query", err)
		return
	}
	var parentIDStr, parentDisplay string
	if acct.ParentID != nil {
		parentIDStr = formatID(*acct.ParentID)
		if labels, err := loadAccountLabels(r.Context(), pool, []int64{*acct.ParentID}); err == nil {
			parentDisplay = labels[*acct.ParentID]
		}
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Account",
		Sidebar: accountingSidebar(app, "accounts"),
		Modal:   !wantsDocument(r),
		Main: fragments.AccountForm(fragments.AccountFormView{
			Title:         "Edit Account",
			Action:        routePath(app, nameAccountEditSubmit, "id", idStr),
			Submit:        "Save",
			Cancel:        routePath(app, nameAccountDetail, "id", idStr),
			Name:          acct.Name,
			Code:          strconv.Itoa(int(acct.Code)),
			IsGroup:       acct.IsGroup,
			BalanceType:   btype,
			ParentID:      parentIDStr,
			ParentDisplay: parentDisplay,
			ParentPicker:  routePath(app, nameAccountSelect) + "?group=1&exclude=" + idStr,
		}),
	})
}

func accountEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountEditSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	codeStr := strings.TrimSpace(vals.Get("code"))
	btype := strings.TrimSpace(vals.Get("balance_type"))
	isGroup := checkboxChecked(vals, "is_group")
	parentID := parsePositiveInt64(vals.Get("parent_id"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Account",
			Sidebar: accountingSidebar(app, "accounts"),
			Main: fragments.AccountForm(fragments.AccountFormView{
				Title:        "Edit Account",
				Action:       routePath(app, nameAccountEditSubmit, "id", idStr),
				Submit:       "Save",
				Cancel:       routePath(app, nameAccountDetail, "id", idStr),
				Error:        msg,
				Name:         name,
				Code:         codeStr,
				IsGroup:      isGroup,
				BalanceType:  btype,
				ParentID:     vals.Get("parent_id"),
				ParentPicker: routePath(app, nameAccountSelect) + "?group=1&exclude=" + idStr,
			}),
		})
	}

	if name == "" {
		renderErr("Name is required.")
		return
	}
	code, err := strconv.Atoi(codeStr)
	if err != nil || code <= 0 {
		renderErr("Code must be a positive integer.")
		return
	}
	if btype != string(BalanceDebit) && btype != string(BalanceCredit) {
		renderErr("Balance Type must be Debit or Credit.")
		return
	}
	if parentID == id {
		renderErr("An account cannot be its own parent.")
		return
	}

	_, err = withTx(r.Context(), pool, func(tx pgx.Tx) (struct{}, error) {
		if !isGroup {
			var childCount int
			if err := tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM finance_accounts.accounts WHERE parent_id = $1`, id).Scan(&childCount); err != nil {
				return struct{}{}, err
			}
			if childCount > 0 {
				return struct{}{}, errors.New("cannot mark account as leaf while it has child accounts")
			}
		}
		var pArg any
		if parentID > 0 {
			var isDescendant bool
			if err := tx.QueryRow(r.Context(), `
				WITH RECURSIVE sub AS (
					SELECT id FROM finance_accounts.accounts WHERE id = $1
					UNION ALL
					SELECT a.id FROM finance_accounts.accounts a JOIN sub s ON a.parent_id = s.id
				) SELECT EXISTS(SELECT 1 FROM sub WHERE id = $2)`, id, parentID).Scan(&isDescendant); err != nil {
				return struct{}{}, err
			}
			if isDescendant {
				return struct{}{}, errors.New("parent account cannot be a descendant")
			}
			var pGroup bool
			if err := tx.QueryRow(r.Context(), `SELECT is_group FROM finance_accounts.accounts WHERE id = $1`, parentID).Scan(&pGroup); err != nil {
				return struct{}{}, errors.New("parent account not found")
			}
			if !pGroup {
				return struct{}{}, errors.New("parent account must be a group account")
			}
			pArg = parentID
		}
		tag, err := tx.Exec(r.Context(), `
			UPDATE finance_accounts.accounts
			SET updated_at = now(), name = $1, code = $2, is_group = $3, balance_type = $4::finance_accounts.balance_type, parent_id = $5
			WHERE id = $6`, name, code, isGroup, btype, pArg, id)
		if err != nil {
			return struct{}{}, err
		}
		if tag.RowsAffected() == 0 {
			return struct{}{}, errors.New("account not found")
		}
		return struct{}{}, nil
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameAccountDetail, "id", idStr), http.StatusSeeOther)
}

func accountDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Account",
		Sidebar: accountingSidebar(app, "accounts"),
		Modal:   !wantsDocument(r),
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Delete Account",
			Message: "Delete this account? Accounts referenced by journal lines or templates cannot be deleted.",
			Action:  routePath(app, nameAccountDeleteSubmit, "id", idStr),
			Cancel:  routePath(app, nameAccountDetail, "id", idStr),
		}),
	})
}

func accountDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountDeleteSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	tag, err := pool.Exec(r.Context(), `DELETE FROM finance_accounts.accounts WHERE id = $1`, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Account",
			Sidebar: accountingSidebar(app, "accounts"),
			Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
				Title:   "Delete Account",
				Message: "Delete this account?",
				Action:  routePath(app, nameAccountDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameAccountDetail, "id", idStr),
				Error:   err.Error(),
			}),
		})
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameAccountsList), http.StatusSeeOther)
}

func shiftPlaceholders(where string, offset int) string {
	if offset == 0 {
		return where
	}
	// Replace $N placeholders in descending order to avoid $1 matching $10.
	out := where
	for i := 50; i >= 1; i-- {
		oldP := fmt.Sprintf("$%d", i)
		newP := fmt.Sprintf("$%d", i+offset)
		out = strings.ReplaceAll(out, oldP, newP)
	}
	return out
}

func defaultCurrencyFormatFromPool(ctx context.Context, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (CurrencyFormat, error) {
	var out CurrencyFormat
	err := pool.QueryRow(ctx, `
		SELECT c.id, c.symbol, c.minor_unit
		FROM finance_accounts.accounting_preferences p
		JOIN finance_accounts.currencies c ON c.id = p.default_currency_id
		WHERE p.id = 1`).Scan(&out.CurrencyID, &out.Symbol, &out.MinorUnit)
	if errors.Is(err, pgx.ErrNoRows) {
		err = pool.QueryRow(ctx, `SELECT id, symbol, minor_unit FROM finance_accounts.currencies WHERE code = 356 LIMIT 1`).
			Scan(&out.CurrencyID, &out.Symbol, &out.MinorUnit)
		if errors.Is(err, pgx.ErrNoRows) {
			return CurrencyFormat{MinorUnit: 2}, nil
		}
	}
	return out, err
}
