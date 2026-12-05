package lib

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_products/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var productColSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "product_kind", Label: "Kind"},
	{Key: "hsn_code", Label: "HSN/SAC"},
	{Key: "sales_price_formula", Label: "Price Formula"},
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryProductsTable(app, w, r, false)
}

func selectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	queryProductsTable(app, w, r, true)
}

func queryProductsTable(app *core.App, w http.ResponseWriter, r *http.Request, picker bool) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "queryProductsTable pool", err)
		return
	}
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "product")
	if !ok || m == nil {
		internalError(w, "queryProductsTable model", errors.New("product model not found"))
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	forID := strings.TrimSpace(vals.Get("for"))
	multi := vals.Get("multi") == "1"
	sortParam := strings.TrimSpace(vals.Get("sort"))
	page, size := parsePage(vals)
	cols, enabled, _ := webcomponents.ParseColumns(vals.Get("columns"), productColSpecs)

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
		internalError(w, "queryProductsTable count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	rows, err := pool.Query(r.Context(),
		fmt.Sprintf(`SELECT id, name, product_kind::text, hsn_code, sales_price_formula, COALESCE(variables, '{}'), COALESCE(remarks, '') FROM %s WHERE %s ORDER BY name ASC, id ASC LIMIT $%d OFFSET $%d`, m.TableIdent(), whereSQL, len(args)+1, len(args)+2),
		append(args, size, offset)...,
	)
	if err != nil {
		internalError(w, "queryProductsTable query", err)
		return
	}
	defer rows.Close()

	var tableRows []fragments.ProductRow
	for rows.Next() {
		var id int64
		var name, kind, pf, vars, remarks string
		var hsn *int64
		if err := rows.Scan(&id, &name, &kind, &hsn, &pf, &vars, &remarks); err != nil {
			internalError(w, "queryProductsTable scan", err)
			return
		}
		hsnStr := ""
		if hsn != nil {
			hsnStr = strconv.FormatInt(*hsn, 10)
		}
		salesPrice := ""
		if pf != "" {
			if dec, err := formula.ParseDecimal(pf); err == nil {
				salesPrice = dec.String()
			}
		}
		idStr := formatID(id)
		row := fragments.ProductRow{
			IDText:     idStr,
			Href:       routePath(app, nameDetail, "id", idStr),
			Name:       name,
			Kind:       kind,
			HSNCode:    hsnStr,
			Formula:    pf,
			SalesPrice: salesPrice,
			Variables:  vars,
			Remarks:    remarks,
		}
		if !picker {
			row.EditHref = routePath(app, nameEdit, "id", idStr)
			row.DeleteHref = routePath(app, nameDelete, "id", idStr)
		}
		tableRows = append(tableRows, row)
	}

	if picker {
		action := routePath(app, nameSelect)
		prev, next := buildPaginationHrefs(webcomponents.PickerBase(action, vals), page, pages, size, q, "", cols)
		renderPage(app, w, r, fragments.Page{
			Title: "Select Product",
			Modal: true,
			Main: fragments.PickerPage(fragments.PickerView{
				Title:      "Select Product",
				StorageKey: "finance-products-picker",
				Action:     action,
				ForID:      forID,
				Multi:      multi,
				Query:      q,
				Schema:     luceneSchema(app),
				CreateHref: webcomponents.AppendQuery(routePath(app, nameCreate), "for", webcomponents.SanitizeForID(forID)),
				Error:      filterErr,
				Columns:    cols,
				Enabled:    enabled,
				Rows:       tableRows,
				Page:       page,
				PageSize:   size,
				Pages:      pages,
				PrevHref:   prev,
				NextHref:   next,
			}),
		})
		return
	}

	action := routePath(app, nameList)
	prev, next := buildPaginationHrefs(action, page, pages, size, q, sortParam, cols)
	renderPage(app, w, r, fragments.Page{
		Title:   "Products",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Products"}},
		Sidebar: accountingSidebar(app),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Products",
			StorageKey: "finance-products-list",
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
			PageSize:   size,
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
	m, err := loadProductsByIDs(r.Context(), pool, []int64{id})
	if err != nil {
		internalError(w, "detailPage query", err)
		return
	}
	p, ok := m[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	taxIDsMap, _ := loadProductTaxIDs(r.Context(), pool, []int64{id})
	var taxIDStrs []string
	for _, tid := range taxIDsMap[id] {
		taxIDStrs = append(taxIDStrs, formatID(tid))
	}

	rows, err := pool.Query(r.Context(), `
		SELECT journal_id, account_id, formula FROM finance_products.product_journal_entry_item_templates WHERE product_id = $1 ORDER BY id`, id)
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
		if am, err := fn(r.Context(), acctIDs); err == nil {
			acctLabels = am
		}
	}
	journalName := ""
	journalHref := ""
	if jid > 0 {
		journalHref = "/dashboard/finance/journals/" + formatID(jid)
		if fn, ok := app.GetItem[financeaccounts.JournalLabelsFunc]("finance_accounts", "services", "journal_labels"); ok && fn != nil {
			if jm, err := fn(r.Context(), []int64{jid}); err == nil {
				journalName = jm[jid]
			}
		}
		if journalName == "" {
			journalName = "#" + formatID(jid)
		}
	}
	var templateLines []fragments.JournalLineRow
	for _, l := range specs {
		lbl := acctLabels[l.AccountID]
		if lbl == "" {
			lbl = fmt.Sprintf("Account #%d", l.AccountID)
		}
		templateLines = append(templateLines, fragments.JournalLineRow{Account: lbl, Formula: l.Formula})
	}
	hsnStr := ""
	if p.HSNCode != nil {
		hsnStr = strconv.FormatInt(*p.HSNCode, 10)
	}
	rem := ""
	if p.Remarks != nil {
		rem = *p.Remarks
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   p.Name,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Products", Href: routePath(app, nameList)}, {Label: p.Name}},
		Sidebar: productRecordSidebar(app, id, p.Name),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:         p.Name,
			Name:          p.Name,
			Kind:          string(p.ProductKind),
			HSNCode:       hsnStr,
			Remarks:       rem,
			Variables:     productVariableRows(p.Variables),
			PriceFormula:  p.SalesPriceFormula,
			TaxIDs:        strings.Join(taxIDStrs, ","),
			TaxSelected:   "/dashboard/finance-taxes/selected",
			JournalName:   journalName,
			JournalHref:   journalHref,
			TemplateLines: templateLines,
			EditHref:      routePath(app, nameEdit, "id", idStr),
		}),
	})
}

// productVariableRows reads a stored schema object in key order.
// A value may be {"type","accepted_unit"} or a bare type name.
func productVariableRows(raw string) []fragments.VariableRow {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil
	}
	var rows []fragments.VariableRow
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return rows
		}
		name, ok := keyTok.(string)
		if !ok || strings.TrimSpace(name) == "" {
			return rows
		}
		var spec json.RawMessage
		if err := dec.Decode(&spec); err != nil {
			return rows
		}
		typeName, unit := variableTypeAndUnit(spec)
		if typeName == "" {
			continue
		}
		rows = append(rows, fragments.VariableRow{Name: name, Type: typeName, Unit: unit})
	}
	return rows
}

func variableTypeAndUnit(raw json.RawMessage) (string, string) {
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return displayVariableType(asString)
	}
	var spec struct {
		Type         string `json:"type"`
		AcceptedUnit string `json:"accepted_unit"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return "", ""
	}
	typeName, unit := displayVariableType(spec.Type)
	if spec.AcceptedUnit != "" {
		unit = spec.AcceptedUnit
	}
	return typeName, unit
}

func displayVariableType(raw string) (string, string) {
	parsed, err := formula.ParseVariableType(raw)
	if err != nil {
		label := strings.TrimSpace(raw)
		if label == "" {
			return "", ""
		}
		return label, ""
	}
	label := string(parsed)
	if label != "" {
		label = strings.ToUpper(label[:1]) + label[1:]
	}
	return label, formula.DefaultUnit(parsed)
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	journalID, journalDisplay, linesJSON := "", "", "[]"
	if pool, err := poolFromBus(app); err == nil {
		var jid int64
		if err := pool.QueryRow(r.Context(), `
			SELECT journal_id FROM finance_products.product_preference_journal_items
			WHERE product_preferences_id = 1 ORDER BY id LIMIT 1`).Scan(&jid); err == nil && jid > 0 {
			journalID = formatID(jid)
			if fn, ok := app.GetItem[financeaccounts.JournalLabelsFunc]("finance_accounts", "services", "journal_labels"); ok && fn != nil {
				if m, err := fn(r.Context(), []int64{jid}); err == nil {
					journalDisplay = m[jid]
				}
			}
		}
		if rows, err := pool.Query(r.Context(), `
			SELECT account_id, formula FROM finance_products.product_preference_journal_items
			WHERE product_preferences_id = 1 ORDER BY id`); err == nil {
			defer rows.Close()
			var specs []financecommon.TemplateLineSpec
			for rows.Next() {
				var l financecommon.TemplateLineSpec
				if rows.Scan(&l.AccountID, &l.Formula) == nil {
					specs = append(specs, l)
				}
			}
			if len(specs) > 0 {
				if b, err := json.Marshal(specs); err == nil {
					linesJSON = string(b)
				}
			}
		}
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "New Product",
		Sidebar: accountingSidebar(app),
		Modal:   true,
		Main: fragments.ProductForm(fragments.FormView{
			Title:          "New Product",
			Action:         webcomponents.WithFor(routePath(app, nameCreateSubmit), r),
			Submit:         "Create",
			Cancel:         routePath(app, nameList),
			Name:           webcomponents.PrefilledName("", r),
			ProductKind:    string(ProductKindGoods),
			VariablesJSON:  "{}",
			TaxPicker:      "/dashboard/finance-taxes/multi-select?multi=1&for=taxes",
			TaxCreate:      "/dashboard/finance-taxes/create",
			TaxSelected:    "/dashboard/finance-taxes/selected",
			JournalID:      journalID,
			JournalDisplay: journalDisplay,
			JournalPicker:  "/dashboard/finance/journals/select?for=journal",
			LinesJSON:      linesJSON,
		}),
	})
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	kindStr := strings.TrimSpace(vals.Get("product_kind"))
	hsnStr := strings.TrimSpace(vals.Get("hsn_code"))
	remarks := strings.TrimSpace(vals.Get("remarks"))
	pf := strings.TrimSpace(vals.Get("sales_price_formula"))
	varsRaw := strings.TrimSpace(vals.Get("variables"))
	taxIDs := parseIDList(vals.Get("tax_ids"))
	journalID := parsePositiveInt64(vals.Get("journal_id"))
	linesRaw := strings.TrimSpace(vals.Get("lines"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Product",
			Sidebar: accountingSidebar(app),
			Main: fragments.ProductForm(fragments.FormView{
				Title:             "New Product",
				Action:            webcomponents.WithFor(routePath(app, nameCreateSubmit), r),
				Submit:            "Create",
				Cancel:            routePath(app, nameList),
				Error:             msg,
				Name:              name,
				ProductKind:       kindStr,
				HSNCode:           hsnStr,
				Remarks:           remarks,
				VariablesJSON:     varsRaw,
				SalesPriceFormula: pf,
				TaxIDs:            vals.Get("tax_ids"),
				TaxPicker:         "/dashboard/finance-taxes/multi-select?multi=1&for=taxes",
				TaxCreate:         "/dashboard/finance-taxes/create",
				TaxSelected:       "/dashboard/finance-taxes/selected",
				JournalID:         vals.Get("journal_id"),
				JournalPicker:     "/dashboard/finance/journals/select?for=journal",
				LinesJSON:         linesRaw,
			}),
		})
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	kind, err := ParseProductKind(kindStr)
	if err != nil {
		renderErr(err.Error())
		return
	}
	var hsnArg any
	if hsnStr != "" {
		v, err := strconv.ParseInt(hsnStr, 10, 64)
		if err != nil || v <= 0 {
			renderErr("HSN/SAC code must be a positive integer.")
			return
		}
		hsnArg = v
	}
	schema, err := formula.ParseSchema(varsRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if err := formula.ValidateFormula(pf, schema); err != nil {
		renderErr("Sales price formula: " + err.Error())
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
		if err := financecommon.ValidateTemplateLines(lines, productTemplateSchema(schema)); err != nil {
			renderErr(err.Error())
			return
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

	var remArg any
	if remarks != "" {
		remArg = remarks
	}
	schemaJSON, _ := formula.SchemaToJSON(schema)
	var id int64
	if err := tx.QueryRow(r.Context(), `
		INSERT INTO finance_products.products (created_at, updated_at, product_kind, remarks, name, hsn_code, variables, sales_price_formula)
		VALUES (now(), now(), $1::finance_products.product_kind, $2, $3, $4, $5, $6) RETURNING id`,
		string(kind), remArg, name, hsnArg, schemaJSON, pf,
	).Scan(&id); err != nil {
		renderErr(err.Error())
		return
	}
	for _, tid := range taxIDs {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO finance_products.product_taxes (product_id, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, tid); err != nil {
			renderErr(err.Error())
			return
		}
	}
	for _, l := range lines {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO finance_products.product_journal_entry_item_templates (created_at, updated_at, product_id, journal_id, account_id, formula)
			VALUES (now(), now(), $1, $2, $3, $4)`, id, journalID, l.AccountID, l.Formula); err != nil {
			renderErr(err.Error())
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		internalError(w, "createSubmit commit", err)
		return
	}
	extra := map[string]string{
		"has_formula": "0",
		"variables":   schemaJSON,
		"remarks":     remarks,
		"hsn_code":    hsnStr,
	}
	if pf != "" {
		extra["has_formula"] = "1"
		extra["sales_price_formula"] = pf
		if dec, err := formula.ParseDecimal(pf); err == nil {
			extra["sales_price"] = dec.String()
		}
	}
	webcomponents.FinishFkeyOrRedirect(w, r, formatID(id), name, routePath(app, nameDetail, "id", formatID(id)), extra)
}

func editForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "editForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	m, err := loadProductsByIDs(r.Context(), pool, []int64{id})
	if err != nil {
		internalError(w, "editForm query", err)
		return
	}
	p, ok := m[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	taxIDsMap, _ := loadProductTaxIDs(r.Context(), pool, []int64{id})
	var taxIDStrs []string
	for _, tid := range taxIDsMap[id] {
		taxIDStrs = append(taxIDStrs, formatID(tid))
	}
	rows, err := pool.Query(r.Context(), `
		SELECT journal_id, account_id, formula FROM finance_products.product_journal_entry_item_templates WHERE product_id = $1 ORDER BY id`, id)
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
	hsnStr := ""
	if p.HSNCode != nil {
		hsnStr = strconv.FormatInt(*p.HSNCode, 10)
	}
	rem := ""
	if p.Remarks != nil {
		rem = *p.Remarks
	}
	jidStr := ""
	journalDisplay := ""
	if jid > 0 {
		jidStr = formatID(jid)
		if fn, ok := app.GetItem[financeaccounts.JournalLabelsFunc]("finance_accounts", "services", "journal_labels"); ok && fn != nil {
			if jm, err := fn(r.Context(), []int64{jid}); err == nil {
				journalDisplay = jm[jid]
			}
		}
	}
	idStr := formatID(id)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Product",
		Sidebar: productRecordSidebar(app, id, p.Name),
		Modal:   true,
		Main: fragments.ProductForm(fragments.FormView{
			Title:             "Edit Product",
			Action:            routePath(app, nameEditSubmit, "id", idStr),
			Submit:            "Save",
			DeleteHref:        routePath(app, nameDelete, "id", idStr),
			Name:              p.Name,
			ProductKind:       string(p.ProductKind),
			HSNCode:           hsnStr,
			Remarks:           rem,
			VariablesJSON:     p.Variables,
			SalesPriceFormula: p.SalesPriceFormula,
			TaxIDs:            strings.Join(taxIDStrs, ","),
			TaxPicker:         "/dashboard/finance-taxes/multi-select?multi=1&for=taxes",
			TaxCreate:         "/dashboard/finance-taxes/create",
			TaxSelected:       "/dashboard/finance-taxes/selected",
			JournalID:         jidStr,
			JournalDisplay:    journalDisplay,
			JournalPicker:     "/dashboard/finance/journals/select?for=journal",
			LinesJSON:         string(linesJSON),
		}),
	})
}

func editSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := formatID(id)
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	kindStr := strings.TrimSpace(vals.Get("product_kind"))
	hsnStr := strings.TrimSpace(vals.Get("hsn_code"))
	remarks := strings.TrimSpace(vals.Get("remarks"))
	pf := strings.TrimSpace(vals.Get("sales_price_formula"))
	varsRaw := strings.TrimSpace(vals.Get("variables"))
	taxIDs := parseIDList(vals.Get("tax_ids"))
	journalID := parsePositiveInt64(vals.Get("journal_id"))
	linesRaw := strings.TrimSpace(vals.Get("lines"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Product",
			Sidebar: productRecordSidebar(app, id, name),
			Main: fragments.ProductForm(fragments.FormView{
				Title:             "Edit Product",
				Action:            routePath(app, nameEditSubmit, "id", idStr),
				Submit:            "Save",
				DeleteHref:        routePath(app, nameDelete, "id", idStr),
				Error:             msg,
				Name:              name,
				ProductKind:       kindStr,
				HSNCode:           hsnStr,
				Remarks:           remarks,
				VariablesJSON:     varsRaw,
				SalesPriceFormula: pf,
				TaxIDs:            vals.Get("tax_ids"),
				TaxPicker:         "/dashboard/finance-taxes/multi-select?multi=1&for=taxes",
				TaxCreate:         "/dashboard/finance-taxes/create",
				TaxSelected:       "/dashboard/finance-taxes/selected",
				JournalID:         vals.Get("journal_id"),
				JournalPicker:     "/dashboard/finance/journals/select?for=journal",
				LinesJSON:         linesRaw,
			}),
		})
	}
	if name == "" {
		renderErr("Name is required.")
		return
	}
	kind, err := ParseProductKind(kindStr)
	if err != nil {
		renderErr(err.Error())
		return
	}
	var hsnArg any
	if hsnStr != "" {
		v, err := strconv.ParseInt(hsnStr, 10, 64)
		if err != nil || v <= 0 {
			renderErr("HSN/SAC code must be a positive integer.")
			return
		}
		hsnArg = v
	}
	schema, err := formula.ParseSchema(varsRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if err := formula.ValidateFormula(pf, schema); err != nil {
		renderErr("Sales price formula: " + err.Error())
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
		if err := financecommon.ValidateTemplateLines(lines, productTemplateSchema(schema)); err != nil {
			renderErr(err.Error())
			return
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

	var remArg any
	if remarks != "" {
		remArg = remarks
	}
	schemaJSON, _ := formula.SchemaToJSON(schema)
	tag, err := tx.Exec(r.Context(), `
		UPDATE finance_products.products
		SET updated_at = now(), product_kind = $1::finance_products.product_kind, remarks = $2, name = $3, hsn_code = $4, variables = $5, sales_price_formula = $6
		WHERE id = $7`, string(kind), remArg, name, hsnArg, schemaJSON, pf, id)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM finance_products.product_taxes WHERE product_id = $1`, id); err != nil {
		renderErr(err.Error())
		return
	}
	for _, tid := range taxIDs {
		if _, err := tx.Exec(r.Context(), `INSERT INTO finance_products.product_taxes (product_id, tax_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, tid); err != nil {
			renderErr(err.Error())
			return
		}
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM finance_products.product_journal_entry_item_templates WHERE product_id = $1`, id); err != nil {
		renderErr(err.Error())
		return
	}
	for _, l := range lines {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO finance_products.product_journal_entry_item_templates (created_at, updated_at, product_id, journal_id, account_id, formula)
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
		Title:   "Delete Product",
		Sidebar: productRecordSidebar(app, id, ""),
		Modal:   true,
		Main: fragments.DeleteForm(fragments.DeleteView{
			Title:   "Delete Product",
			Message: "Delete this product? Products referenced by drafts, quotations, or posted lines cannot be deleted.",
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
	tag, err := pool.Exec(r.Context(), `DELETE FROM finance_products.products WHERE id = $1`, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Product",
			Sidebar: productRecordSidebar(app, id, ""),
			Main: fragments.DeleteForm(fragments.DeleteView{
				Title:   "Delete Product",
				Message: "Delete this product?",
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

func priceLineEndpoint(app *core.App, w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProductID      int64           `json:"product_id"`
		Quantity       formula.Decimal `json:"quantity"`
		Rate           formula.Decimal `json:"rate"`
		VariableValues string          `json:"variable_values"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid request body"})
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	m, err := loadProductsByIDs(r.Context(), pool, []int64{body.ProductID})
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	p, ok := m[body.ProductID]
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "product not found"})
		return
	}
	vars := strings.TrimSpace(body.VariableValues)
	if vars == "" {
		vars = "{}"
	}
	unitRate, preTax, err := priceProductLine(p, body.Quantity, body.Rate, vars)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{
		"rate":    unitRate.String(),
		"pre_tax": preTax.String(),
	})
}
