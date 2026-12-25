package lib

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

type dbQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type accountFKRef struct {
	Schema string
	Table  string
	Column string
}

func loadAccountFKRefs(ctx context.Context, q dbQuerier) ([]accountFKRef, error) {
	rows, err := q.Query(ctx, `
		SELECT n.nspname, cl.relname, att.attname
		FROM pg_constraint c
		JOIN pg_class cl ON cl.oid = c.conrelid
		JOIN pg_namespace n ON n.oid = cl.relnamespace
		JOIN LATERAL unnest(c.conkey, c.confkey) AS cols(conattnum, confattnum) ON true
		JOIN pg_attribute att ON att.attrelid = c.conrelid AND att.attnum = cols.conattnum
		JOIN pg_attribute ref_att ON ref_att.attrelid = c.confrelid AND ref_att.attnum = cols.confattnum
		WHERE c.contype = 'f'
		  AND c.confrelid = 'finance_accounts.accounts'::regclass
		  AND ref_att.attname = 'id'
		ORDER BY n.nspname, cl.relname, att.attname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []accountFKRef
	for rows.Next() {
		var r accountFKRef
		if err := rows.Scan(&r.Schema, &r.Table, &r.Column); err != nil {
			return nil, err
		}
		refs = append(refs, r)
	}
	return refs, rows.Err()
}

// planPruneOrder traverses all accounts in post-order depth-first order and
// returns accounts that have no remaining children, no external references,
// and a zero balance.
func planPruneOrder(accounts []Account, referenced, nonZeroBalance map[int64]bool) []Account {
	byID := make(map[int64]Account, len(accounts))
	children := make(map[int64][]int64)
	remainingChildren := make(map[int64]int, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
		if a.ParentID != nil {
			children[*a.ParentID] = append(children[*a.ParentID], a.ID)
			remainingChildren[*a.ParentID]++
		}
	}

	visited := make(map[int64]bool, len(accounts))
	var toDelete []Account
	var visit func(id int64)
	visit = func(id int64) {
		if visited[id] {
			return
		}
		visited[id] = true
		for _, childID := range children[id] {
			visit(childID)
		}
		a := byID[id]
		if remainingChildren[id] > 0 || referenced[id] || nonZeroBalance[id] {
			return
		}
		toDelete = append(toDelete, a)
		if a.ParentID != nil {
			remainingChildren[*a.ParentID]--
		}
	}

	for _, a := range accounts {
		if a.ParentID == nil {
			visit(a.ID)
		} else if _, ok := byID[*a.ParentID]; !ok {
			visit(a.ID)
		}
	}
	for _, a := range accounts {
		visit(a.ID)
	}
	return toDelete
}

func loadPrunePlan(ctx context.Context, q dbQuerier, lockForUpdate bool) ([]Account, error) {
	query := `SELECT id, parent_id, code, name FROM finance_accounts.accounts ORDER BY code ASC, id ASC`
	if lockForUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	var accounts []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.ParentID, &a.Code, &a.Name); err != nil {
			rows.Close()
			return nil, err
		}
		accounts = append(accounts, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	refs, err := loadAccountFKRefs(ctx, q)
	if err != nil {
		return nil, err
	}
	referenced := make(map[int64]bool)
	for _, ref := range refs {
		if ref.Schema == "finance_accounts" && ref.Table == "accounts" && ref.Column == "parent_id" {
			continue
		}
		tbl := pgx.Identifier{ref.Schema, ref.Table}.Sanitize()
		col := pgx.Identifier{ref.Column}.Sanitize()
		refRows, err := q.Query(ctx, fmt.Sprintf(`SELECT DISTINCT %s FROM %s WHERE %s IS NOT NULL`, col, tbl, col))
		if err != nil {
			return nil, err
		}
		for refRows.Next() {
			var id int64
			if err := refRows.Scan(&id); err != nil {
				refRows.Close()
				return nil, err
			}
			referenced[id] = true
		}
		refRows.Close()
		if err := refRows.Err(); err != nil {
			return nil, err
		}
	}

	nonZeroBalance := make(map[int64]bool)
	balRows, err := q.Query(ctx, `SELECT account_id, COALESCE(SUM(amount), 0) FROM finance_accounts.journal_entry_items GROUP BY account_id`)
	if err != nil {
		return nil, err
	}
	for balRows.Next() {
		var acctID int64
		var bal formula.Decimal
		if err := balRows.Scan(&acctID, &bal); err != nil {
			balRows.Close()
			return nil, err
		}
		if !bal.IsZero() {
			nonZeroBalance[acctID] = true
		}
	}
	balRows.Close()
	if err := balRows.Err(); err != nil {
		return nil, err
	}

	return planPruneOrder(accounts, referenced, nonZeroBalance), nil
}

func accountsPruneConfirm(app *core.App, toDelete []Account, errMsg string) fragments.Page {
	const previewLimit = 20
	var fields []fragments.DetailField
	for i, a := range toDelete {
		if i >= previewLimit {
			fields = append(fields, fragments.DetailField{
				Label: "More",
				Value: fmt.Sprintf("...and %d more account(s)", len(toDelete)-previewLimit),
			})
			break
		}
		fields = append(fields, fragments.DetailField{
			Label: strconv.Itoa(int(a.Code)),
			Value: a.Name,
			Href:  routePath(app, nameAccountDetail, "id", formatID(a.ID)),
		})
	}
	msg := "No unreferenced zero-balance accounts found."
	if len(toDelete) > 0 {
		msg = fmt.Sprintf("Delete %d unreferenced account(s) with 0 balance (depth-first)?", len(toDelete))
	}
	return fragments.Page{
		Title:   "Delete Unused Accounts",
		Sidebar: accountingSidebar(app, "accounts"),
		Modal:   true,
		Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
			Title:   "Delete Unused Accounts",
			Message: msg,
			Action:  routePath(app, nameAccountsPruneSubmit),
			Cancel:  routePath(app, nameAccountsList),
			Error:   errMsg,
			Fields:  fields,
		}),
	}
}

func accountsPruneForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountsPruneForm pool", err)
		return
	}
	toDelete, err := loadPrunePlan(r.Context(), pool, false)
	if err != nil {
		internalError(w, "accountsPruneForm plan", err)
		return
	}
	renderPage(app, w, r, accountsPruneConfirm(app, toDelete, ""))
}

func accountsPruneSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountsPruneSubmit pool", err)
		return
	}
	_, err = withTx(r.Context(), pool, func(tx pgx.Tx) (int, error) {
		toDelete, err := loadPrunePlan(r.Context(), tx, true)
		if err != nil {
			return 0, err
		}
		for _, a := range toDelete {
			if _, err := tx.Exec(r.Context(), `DELETE FROM finance_accounts.accounts WHERE id = $1`, a.ID); err != nil {
				return 0, err
			}
		}
		return len(toDelete), nil
	})
	if err != nil {
		toDelete, _ := loadPrunePlan(r.Context(), pool, false)
		renderFormError(app, w, r, accountsPruneConfirm(app, toDelete, friendlyDBError(err)))
		return
	}
	http.Redirect(w, r, routePath(app, nameAccountsList), http.StatusSeeOther)
}

func loadAccountAncestors(ctx context.Context, pool *pgxpool.Pool, startID *int64) ([]Account, error) {
	if startID == nil || *startID <= 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		WITH RECURSIVE anc AS (
			SELECT id, code, name, parent_id, 0 AS depth
			FROM finance_accounts.accounts
			WHERE id = $1
			UNION ALL
			SELECT a.id, a.code, a.name, a.parent_id, anc.depth + 1
			FROM finance_accounts.accounts a
			JOIN anc ON a.id = anc.parent_id
		)
		SELECT id, code, name, parent_id FROM anc ORDER BY depth DESC`, *startID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.ParentID); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func accountBreadcrumbs(app *core.App, listHref string, ancestors []Account, current *Account, action string) []fragments.Crumb {
	crumbs := []fragments.Crumb{
		{Label: "Accounting", Href: listHref},
		{Label: "Accounts", Href: listHref},
	}
	for _, anc := range ancestors {
		crumbs = append(crumbs, fragments.Crumb{
			Label: fmt.Sprintf("%d — %s", anc.Code, anc.Name),
			Href:  routePath(app, nameAccountDetail, "id", formatID(anc.ID)),
		})
	}
	if current != nil {
		crumb := fragments.Crumb{Label: fmt.Sprintf("%d — %s", current.Code, current.Name)}
		if strings.TrimSpace(action) != "" {
			crumb.Href = routePath(app, nameAccountDetail, "id", formatID(current.ID))
		}
		crumbs = append(crumbs, crumb)
	}
	if action = strings.TrimSpace(action); action != "" {
		crumbs = append(crumbs, fragments.Crumb{Label: action})
	}
	return crumbs
}

func loadAccountTrail(ctx context.Context, pool *pgxpool.Pool, id int64) (Account, []Account, error) {
	var acct Account
	err := pool.QueryRow(ctx, `SELECT id, code, name, parent_id FROM finance_accounts.accounts WHERE id = $1`, id).
		Scan(&acct.ID, &acct.Code, &acct.Name, &acct.ParentID)
	if err != nil {
		return Account{}, nil, err
	}
	ancestors, err := loadAccountAncestors(ctx, pool, acct.ParentID)
	if err != nil {
		return acct, nil, err
	}
	return acct, ancestors, nil
}

func accountSelectURL(base string, forID string, excludeID int64, onlyGroup, onlyLeaf bool, parentID int64) string {
	v := url.Values{}
	if forID != "" {
		v.Set("for", forID)
	}
	if excludeID > 0 {
		v.Set("exclude", formatID(excludeID))
	}
	if onlyGroup {
		v.Set("group", "1")
	} else if onlyLeaf {
		v.Set("leaf", "1")
	}
	if parentID > 0 {
		v.Set("parent_id", formatID(parentID))
	}
	if enc := v.Encode(); enc != "" {
		return base + "?" + enc
	}
	return base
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
	parentID := parsePositiveInt64(vals.Get("parent_id"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), accountColSpecs)

	clauses := []string{"TRUE"}
	var args []any
	var filterErr string
	if q != "" {
		clause, qArgs, err := luceneIDClause(r.Context(), pool, m, q, "id", 0)
		if err != nil {
			filterErr = err.Error()
		} else {
			clauses = append(clauses, clause)
			args = append(args, qArgs...)
		}
	} else if parentID > 0 {
		args = append(args, parentID)
		clauses = append(clauses, fmt.Sprintf("parent_id = $%d", len(args)))
	} else {
		clauses = append(clauses, "parent_id IS NULL")
	}
	whereSQL := strings.Join(clauses, " AND ")

	var total int
	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, m.TableIdent(), whereSQL)
	if err := pool.QueryRow(r.Context(), countSQL, args...).Scan(&total); err != nil {
		internalError(w, "accountsListPage count", err)
		return
	}

	pages := max((total+size-1)/size, 1)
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

	listHref := routePath(app, nameAccountsList)
	var tableRows []fragments.TableRow
	var ancestors []Account
	if q == "" && parentID > 0 {
		ancestors, _ = loadAccountAncestors(r.Context(), pool, &parentID)
		if page == 1 {
			upHref := listHref
			if len(ancestors) >= 2 {
				upHref = listHref + "?parent_id=" + formatID(ancestors[len(ancestors)-2].ID)
			}
			tableRows = append(tableRows, fragments.TableRow{
				Href:  upHref,
				Title: "..",
				Cells: []string{"", "..", "", ""},
			})
		}
	}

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
		idStr := formatID(id)
		tableRows = append(tableRows, fragments.TableRow{
			IDText:     idStr,
			Href:       routePath(app, nameAccountDetail, "id", idStr),
			EditHref:   routePath(app, nameAccountEdit, "id", idStr),
			DeleteHref: routePath(app, nameAccountDelete, "id", idStr),
			Title:      fmt.Sprintf("%d — %s", code, name),
			Cells:      []string{strconv.Itoa(int(code)), name, btype, grp},
		})
	}
	if err := rows.Err(); err != nil {
		internalError(w, "accountsListPage rows", err)
		return
	}

	actionHref := listHref
	createHref := routePath(app, nameAccountCreate)
	crumbs := []fragments.Crumb{{Label: "Accounting", Href: listHref}, {Label: "Accounts"}}
	title := "Chart of Accounts"
	if q == "" && parentID > 0 {
		actionHref = listHref + "?parent_id=" + formatID(parentID)
		createHref += "?parent_id=" + formatID(parentID)
		crumbs = accountBreadcrumbs(app, listHref, ancestors, nil, "")
		if len(ancestors) > 0 {
			last := ancestors[len(ancestors)-1]
			title = fmt.Sprintf("%d — %s", last.Code, last.Name)
		}
	}
	prev, next := buildPaginationHrefs(actionHref, page, pages, size, q, sortParam, cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Accounts",
		Crumbs:  crumbs,
		Sidebar: accountingSidebar(app, "accounts"),
		Main: fragments.ListPage(fragments.ListView{
			Title:       title,
			StorageKey:  "finance-accounts-list",
			Action:      listHref,
			Query:       q,
			Schema:      luceneSchema(app, "account"),
			Sort:        sortParam,
			CreateHref:             createHref,
			CreateLabel:            "New account",
			SecondaryCreateHref:    routePath(app, nameAccountsPrune),
			SecondaryCreateLabel:   "Delete unused accounts",
			SecondaryCreateVariant: "error",
			Error:                  filterErr,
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
			PageSize:  size,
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
	parentID := parsePositiveInt64(vals.Get("parent_id"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), accountColSpecs)

	clauses := []string{"TRUE"}
	var args []any
	var filterErr string
	if onlyGroup {
		clauses = append(clauses, "is_group = true")
	} else if onlyLeaf && q != "" {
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
	} else if parentID > 0 {
		args = append(args, parentID)
		clauses = append(clauses, fmt.Sprintf("parent_id = $%d", len(args)))
	} else {
		clauses = append(clauses, "parent_id IS NULL")
	}
	whereSQL := strings.Join(clauses, " AND ")

	var total int
	if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, m.TableIdent(), whereSQL), args...).Scan(&total); err != nil {
		internalError(w, "accountSelectPage count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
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

	action := routePath(app, nameAccountSelect)
	var tableRows []fragments.TableRow
	if q == "" && parentID > 0 && page == 1 {
		var grandparentID *int64
		_ = pool.QueryRow(r.Context(), `SELECT parent_id FROM finance_accounts.accounts WHERE id = $1`, parentID).Scan(&grandparentID)
		var gp int64
		if grandparentID != nil {
			gp = *grandparentID
		}
		tableRows = append(tableRows, fragments.TableRow{
			Href:  accountSelectURL(action, forID, excludeID, onlyGroup, onlyLeaf, gp),
			Title: "..",
			Cells: []string{"", "..", "", ""},
		})
	}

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
		row := fragments.TableRow{
			Title: fmt.Sprintf("%d — %s", code, name),
			Cells: []string{strconv.Itoa(int(code)), name, btype, grp},
		}
		if isGroup {
			drillURL := accountSelectURL(action, forID, excludeID, onlyGroup, onlyLeaf, id)
			if onlyLeaf {
				row.Href = drillURL
			} else {
				row.IDText = formatID(id)
				row.DrillHref = drillURL
			}
		} else {
			row.IDText = formatID(id)
		}
		tableRows = append(tableRows, row)
	}
	if err := rows.Err(); err != nil {
		internalError(w, "accountSelectPage rows", err)
		return
	}

	basePageURL := accountSelectURL(action, forID, excludeID, onlyGroup, onlyLeaf, parentID)
	prev, next := buildPaginationHrefs(basePageURL, page, pages, size, q, "", cols)
	createHref := routePath(app, nameAccountCreate)
	if parentID > 0 {
		createHref = webcomponents.AppendQuery(createHref, "parent_id", formatID(parentID))
	}
	createHref = webcomponents.AppendQuery(createHref, "for", webcomponents.SanitizeForID(forID))
	var excludeStr string
	if excludeID > 0 {
		excludeStr = formatID(excludeID)
	}
	renderPage(app, w, r, fragments.Page{
		Title: "Select account",
		Modal: true,
		Main: fragments.PickerPage(fragments.PickerView{
			Title:      "Select account",
			StorageKey: "finance-accounts-picker",
			Action:     action,
			ForID:      forID,
			ExcludeID:  excludeStr,
			OnlyGroup:  onlyGroup,
			OnlyLeaf:   onlyLeaf,
			Query:      q,
			Schema:     luceneSchema(app, "account"),
			CreateHref: createHref,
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
			PageSize:  size,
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
		{Label: "Balance", Value: bal.String(), Decimal: &fragments.DecimalField{Value: bal.String(), Currency: curFmt.Symbol, MinorUnit: curFmt.MinorUnit}},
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
	ancestors, _ := loadAccountAncestors(r.Context(), pool, acct.ParentID)

	var extra templ.Component
	if acct.IsGroup {
		var ok bool
		extra, ok = renderAccountChildren(app, w, r, pool, acct, listHref)
		if !ok {
			return
		}
	}

	renderPage(app, w, r, fragments.Page{
		Title:   fmt.Sprintf("%d — %s", acct.Code, acct.Name),
		Crumbs:  accountBreadcrumbs(app, listHref, ancestors, &acct, ""),
		Sidebar: accountRecordSidebar(app, id, acct.Name, "detail"),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:  fmt.Sprintf("%d — %s", acct.Code, acct.Name),
			Fields: fields,
			Extra:  extra,
			Actions: []fragments.DetailAction{
				{Label: "Edit", Href: routePath(app, nameAccountEdit, "id", idStr), Modal: true, Variant: "primary"},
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
	pages := max((total+size-1)/size, 1)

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
		jeIDStr := formatID(jeID)
		tableRows = append(tableRows, fragments.TableRow{
			IDText:     jeIDStr,
			Href:       routePath(app, nameJournalEntryDetail, "id", jeIDStr),
			EditHref:   routePath(app, nameJournalEntryEdit, "id", jeIDStr),
			DeleteHref: routePath(app, nameJournalEntryDelete, "id", jeIDStr),
			Cells:      []string{jeIDStr, fmt.Sprintf("%v", dt), jName, sdType},
		})
	}
	acct, ancestors, err := loadAccountTrail(r.Context(), pool, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "accountJournalEntriesPage account", err)
		return
	}
	idStr := formatID(id)
	selfHref := routePath(app, nameAccountJournalEntries, "id", idStr)
	cols := []webcomponents.ColumnOption{
		{Key: "id", Label: "ID", Enabled: true},
		{Key: "datetime", Label: "Date", Enabled: true},
		{Key: "journal", Label: "Journal", Enabled: true},
		{Key: "source", Label: "Source", Enabled: true},
	}
	prev, next := buildPaginationHrefs(selfHref, page, pages, size, "", "", cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Account Journal Entries",
		Crumbs:  accountBreadcrumbs(app, routePath(app, nameAccountsList), ancestors, &acct, "Journal entries"),
		Sidebar: accountRecordSidebar(app, id, acct.Name, "journal-entries"),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Journal Entries",
			StorageKey: "finance-account-journal-entries",
			Action:     selfHref,
			Columns:    cols,
			ColHeaders: []fragments.Column{{Key: "id", Label: "ID"}, {Key: "datetime", Label: "Date"}, {Key: "journal", Label: "Journal"}, {Key: "source", Label: "Source"}},
			Rows:       tableRows,
			Page:       page,
			PageSize:   size,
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
	pages := max((total+size-1)/size, 1)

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
	acct, ancestors, err := loadAccountTrail(r.Context(), pool, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "accountJournalItemsPage account", err)
		return
	}
	idStr := formatID(id)
	selfHref := routePath(app, nameAccountJournalItems, "id", idStr)
	cols := []webcomponents.ColumnOption{
		{Key: "entry", Label: "Entry", Enabled: true},
		{Key: "datetime", Label: "Date", Enabled: true},
		{Key: "account", Label: "Account", Enabled: true},
		{Key: "amount", Label: "Amount", Enabled: true},
	}
	prev, next := buildPaginationHrefs(selfHref, page, pages, size, "", "", cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Account Journal Items",
		Crumbs:  accountBreadcrumbs(app, routePath(app, nameAccountsList), ancestors, &acct, "Journal entry items"),
		Sidebar: accountRecordSidebar(app, id, acct.Name, "journal-entry-items"),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Journal Entry Items",
			StorageKey: "finance-account-journal-items",
			Action:     selfHref,
			Columns:    cols,
			ColHeaders: []fragments.Column{{Key: "entry", Label: "Entry"}, {Key: "datetime", Label: "Date"}, {Key: "account", Label: "Account"}, {Key: "amount", Label: "Amount"}},
			Rows:       tableRows,
			Page:       page,
			PageSize:   size,
			Pages:      pages,
			PrevHref:   prev,
			NextHref:   next,
			EmptyText:  "No journal entry items found.",
		}),
	})
}

func accountCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	parentID := parsePositiveInt64(vals.Get("parent_id"))
	var parentIDStr, parentDisplay string
	if parentID > 0 {
		parentIDStr = formatID(parentID)
		if pool, err := poolFromBus(app); err == nil {
			if labels, err := loadAccountLabels(r.Context(), pool, []int64{parentID}); err == nil {
				parentDisplay = labels[parentID]
			}
		}
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "New Account",
		Crumbs:  []fragments.Crumb{{Label: "Accounts", Href: routePath(app, nameAccountsList)}, {Label: "New"}},
		Sidebar: accountingSidebar(app, "accounts"),
		Modal:   true,
		Main: fragments.AccountForm(fragments.AccountFormView{
			Title:         "New Account",
			Action:        webcomponents.WithFor(routePath(app, nameAccountCreateSubmit), r),
			Submit:        "Create",
			Cancel:        routePath(app, nameAccountsList),
			Name:          webcomponents.PrefilledName("", r),
			BalanceType:   string(BalanceDebit),
			ParentID:      parentIDStr,
			ParentDisplay: parentDisplay,
			ParentPicker:  routePath(app, nameAccountSelect) + "?group=1&for=parent_account",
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
				Action:       webcomponents.WithFor(routePath(app, nameAccountCreateSubmit), r),
				Submit:       "Create",
				Cancel:       routePath(app, nameAccountsList),
				Error:        msg,
				Name:         name,
				Code:         codeStr,
				IsGroup:      isGroup,
				BalanceType:  btype,
				ParentID:     vals.Get("parent_id"),
				ParentPicker: routePath(app, nameAccountSelect) + "?group=1&for=parent_account",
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
		renderErr(friendlyDBError(err))
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, formatID(id), name, routePath(app, nameAccountDetail, "id", formatID(id)), nil)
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
		Sidebar: accountRecordSidebar(app, id, acct.Name, "detail"),
		Modal:   true,
		Main: fragments.AccountForm(fragments.AccountFormView{
			Title:         "Edit Account",
			Action:        routePath(app, nameAccountEditSubmit, "id", idStr),
			Submit:        "Save",
			DeleteHref:    routePath(app, nameAccountDelete, "id", idStr),
			Name:          acct.Name,
			Code:          strconv.Itoa(int(acct.Code)),
			IsGroup:       acct.IsGroup,
			BalanceType:   btype,
			ParentID:      parentIDStr,
			ParentDisplay: parentDisplay,
			ParentPicker:  routePath(app, nameAccountSelect) + "?group=1&for=parent_account&exclude=" + idStr,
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
			Sidebar: accountRecordSidebar(app, id, name, "detail"),
			Main: fragments.AccountForm(fragments.AccountFormView{
				Title:        "Edit Account",
				Action:       routePath(app, nameAccountEditSubmit, "id", idStr),
				Submit:       "Save",
				DeleteHref:   routePath(app, nameAccountDelete, "id", idStr),
				Error:        msg,
				Name:         name,
				Code:         codeStr,
				IsGroup:      isGroup,
				BalanceType:  btype,
				ParentID:     vals.Get("parent_id"),
				ParentPicker: routePath(app, nameAccountSelect) + "?group=1&for=parent_account&exclude=" + idStr,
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
		renderErr(friendlyDBError(err))
		return
	}
	http.Redirect(w, r, routePath(app, nameAccountDetail, "id", idStr), http.StatusSeeOther)
}

func accountDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Account",
		Sidebar: accountRecordSidebar(app, id, "", "detail"),
		Modal:   true,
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
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	idStr := formatID(id)
	renderDeleteErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Account",
			Sidebar: accountRecordSidebar(app, id, "", "detail"),
			Main: fragments.DeleteConfirmForm(fragments.DeleteConfirmView{
				Title:   "Delete Account",
				Message: "Delete this account?",
				Action:  routePath(app, nameAccountDeleteSubmit, "id", idStr),
				Cancel:  routePath(app, nameAccountDetail, "id", idStr),
				Error:   msg,
			}),
		})
	}
	var exists int
	if err := pool.QueryRow(r.Context(), `SELECT 1 FROM finance_accounts.accounts WHERE id = $1`, id).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		internalError(w, "accountDeleteSubmit check", err)
		return
	}
	var hasChildren bool
	if err := pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM finance_accounts.accounts WHERE parent_id = $1)`, id).Scan(&hasChildren); err != nil {
		internalError(w, "accountDeleteSubmit children", err)
		return
	}
	if hasChildren {
		renderDeleteErr("Accounts with child accounts cannot be deleted.")
		return
	}
	tag, err := pool.Exec(r.Context(), `DELETE FROM finance_accounts.accounts WHERE id = $1`, id)
	if err != nil {
		renderDeleteErr(friendlyDBError(err))
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, routePath(app, nameAccountsList), http.StatusSeeOther)
}

// shiftPlaceholders shifts PostgreSQL positional parameters $1..$50 by offset
// in descending order so $1 never partially matches $10.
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

func renderAccountChildren(app *core.App, w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, acct Account, listHref string) (templ.Component, bool) {
	idStr := formatID(acct.ID)
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	cPage, cSize := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), accountColSpecs)
	clauses := []string{"parent_id = $1"}
	args := []any{acct.ID}
	var filterErr string
	if q != "" {
		if m, err := modelByName(app, "account"); err == nil {
			clause, qArgs, err := luceneIDClause(r.Context(), pool, m, q, "id", len(args))
			if err != nil {
				filterErr = err.Error()
			} else {
				clauses = append(clauses, clause)
				args = append(args, qArgs...)
			}
		}
	}
	whereSQL := strings.Join(clauses, " AND ")
	var cTotal int
	if err := pool.QueryRow(r.Context(), fmt.Sprintf(`SELECT COUNT(*) FROM finance_accounts.accounts WHERE %s`, whereSQL), args...).Scan(&cTotal); err != nil {
		internalError(w, "renderAccountChildren count", err)
		return nil, false
	}
	cPages := max((cTotal+cSize-1)/cSize, 1)
	if cPage > cPages {
		cPage = cPages
	}
	cOffset := (cPage - 1) * cSize
	cRows, err := pool.Query(r.Context(),
		fmt.Sprintf(`SELECT id, code, name, balance_type::text, is_group
		 FROM finance_accounts.accounts
		 WHERE %s
		 ORDER BY code ASC, id ASC
		 LIMIT $%d OFFSET $%d`, whereSQL, len(args)+1, len(args)+2),
		append(args, cSize, cOffset)...,
	)
	if err != nil {
		internalError(w, "renderAccountChildren query", err)
		return nil, false
	}
	defer cRows.Close()

	var childRows []fragments.TableRow
	if cPage == 1 {
		upHref := listHref
		if acct.ParentID != nil && *acct.ParentID > 0 {
			upHref = routePath(app, nameAccountDetail, "id", formatID(*acct.ParentID))
		}
		childRows = append(childRows, fragments.TableRow{
			Href:  upHref,
			Title: "..",
			Cells: []string{"", "..", "", ""},
		})
	}
	for cRows.Next() {
		var cid int64
		var ccode int32
		var cname, cbtype string
		var cisGroup bool
		if err := cRows.Scan(&cid, &ccode, &cname, &cbtype, &cisGroup); err != nil {
			internalError(w, "renderAccountChildren scan", err)
			return nil, false
		}
		grp := "No"
		if cisGroup {
			grp = "Yes"
		}
		cidStr := formatID(cid)
		childRows = append(childRows, fragments.TableRow{
			IDText:     cidStr,
			Href:       routePath(app, nameAccountDetail, "id", cidStr),
			EditHref:   routePath(app, nameAccountEdit, "id", cidStr),
			DeleteHref: routePath(app, nameAccountDelete, "id", cidStr),
			Title:      fmt.Sprintf("%d — %s", ccode, cname),
			Cells:      []string{strconv.Itoa(int(ccode)), cname, cbtype, grp},
		})
	}
	if err := cRows.Err(); err != nil {
		internalError(w, "renderAccountChildren rows", err)
		return nil, false
	}
	childrenHref := routePath(app, nameAccountChildren, "id", idStr)
	cPrev, cNext := buildPaginationHrefs(childrenHref, cPage, cPages, cSize, q, "", cols)
	return fragments.ListPage(fragments.ListView{
		Title:       "Sub-accounts",
		StorageKey:  "finance-accounts-children",
		Action:      childrenHref,
		Query:       q,
		Error:       filterErr,
		Schema:      luceneSchema(app, "account"),
		CreateHref:  routePath(app, nameAccountCreate) + "?parent_id=" + idStr,
		CreateLabel: "New sub-account",
		Columns:     cols,
		Enabled:     enabled,
		ColHeaders: []fragments.Column{
			{Key: "code", Label: "Code"},
			{Key: "name", Label: "Name"},
			{Key: "balance_type", Label: "Balance Type"},
			{Key: "is_group", Label: "Group"},
		},
		Rows:      childRows,
		Page:      cPage,
		PageSize:  cSize,
		Pages:     cPages,
		PrevHref:  cPrev,
		NextHref:  cNext,
		EmptyText: "No sub-accounts yet.",
	}), true
}

func accountChildrenList(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "accountChildrenList pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var acct Account
	err = pool.QueryRow(r.Context(),
		`SELECT id, parent_id, is_group FROM finance_accounts.accounts WHERE id = $1`, id,
	).Scan(&acct.ID, &acct.ParentID, &acct.IsGroup)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "accountChildrenList query", err)
		return
	}
	listHref := routePath(app, nameAccountsList)
	extra, ok := renderAccountChildren(app, w, r, pool, acct, listHref)
	if !ok {
		return
	}
	renderPage(app, w, r, fragments.Page{
		Main: extra,
	})
}
