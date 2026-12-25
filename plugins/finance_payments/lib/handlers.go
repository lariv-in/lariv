package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_payments/lib/fragments"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// installFragments registers the document, nav, and body HTML fragments with lariv.http_server.
func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	return httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody))
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	return fragments.Shell(app, ctx, fragments.PageFrom(ctx))
}

func renderNav(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Nav(fragments.PageFrom(ctx))
}

func renderBody(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Body(fragments.PageFrom(ctx))
}

// renderPage picks FragDocument, FragNav, or FragBody from the request fetch mode.
// page.Modal is honored only for GET partial requests so form submissions never nest modals.
func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	w.Header().Set("Cache-Control", "no-store")
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
}

// renderFormError renders page inline (Modal=false) with HTTP 422, bypassing HTMLFragHandler
// so the non-200 status code is preserved for lariv-form replacement.
func renderFormError(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	page.Modal = false
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	var doc templ.Component
	if httplib.IsPartial(r) {
		doc = renderBody(app, ctx)
	} else {
		doc = renderDocument(app, ctx)
	}
	var buf bytes.Buffer
	if err := doc.Render(ctx, &buf); err != nil {
		log.Printf("finance_payments: render error fragment: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = w.Write(buf.Bytes())
}

func resolveAccountingSidebarItem(app *core.App, it financeaccounts.SidebarItem, activeKey string) (fragments.SidebarItem, bool) {
	if len(it.Children) > 0 {
		out := fragments.SidebarItem{Title: it.Label}
		for _, ch := range it.Children {
			resolved, ok := resolveAccountingSidebarItem(app, ch, activeKey)
			if !ok {
				continue
			}
			if resolved.Active {
				out.Open = true
			}
			out.Children = append(out.Children, resolved)
		}
		if len(out.Children) == 0 {
			return fragments.SidebarItem{}, false
		}
		return out, true
	}
	href, err := httplib.PathForKey(app, it.RouteKey)
	if err != nil || href == "" {
		return fragments.SidebarItem{}, false
	}
	return fragments.SidebarItem{
		Title:  it.Label,
		Href:   href,
		Active: it.Key == activeKey,
	}, true
}

func accountingSidebar(app *core.App) templ.Component {
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{paymentsAccountingSection(app)}})
}

func paymentRecordSidebar(app *core.App, id int64, number string) templ.Component {
	label := strings.TrimSpace(number)
	if label == "" {
		label = "#" + strconv.FormatInt(id, 10)
	}
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{
		{
			Title: "Payment " + label,
			Items: []fragments.SidebarItem{{
				Title:  "Payment Detail",
				Href:   routePath(app, nameDetail, "id", strconv.FormatInt(id, 10)),
				Active: true,
			}},
		},
		paymentsAccountingSection(app),
	}})
}

func paymentsAccountingSection(app *core.App) fragments.SidebarSection {
	sec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range collectAccountingSidebar(app) {
		if resolved, ok := resolveAccountingSidebarItem(app, it, "payments"); ok {
			sec.Items = append(sec.Items, resolved)
		}
	}
	return sec
}

func parsePositiveInt64(raw string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

// parseIDList splits a comma-separated ID list, dropping non-positive values and duplicates while preserving order.
func parseIDList(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	seen := map[int64]bool{}
	var out []int64
	for part := range strings.SplitSeq(raw, ",") {
		if id := parsePositiveInt64(part); id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPaymentsTable(app, w, r, 0)
}

func selectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := financecommon.RequestValues(r)
	forID := strings.TrimSpace(vals.Get("for"))
	customerID := parsePositiveInt64(vals.Get("transacting_party_id"))
	view, err := paymentsListViewWithBase(r.Context(), app, vals, customerID, routePath(app, nameSelect), "finance-payments-select")
	if err != nil {
		internalError(w, "selectPage", err)
		return
	}
	partyIDStr := ""
	if customerID > 0 {
		partyIDStr = strconv.FormatInt(customerID, 10)
	}
	createQ := url.Values{}
	if forID != "" {
		createQ.Set("for", forID)
	}
	if customerID > 0 {
		createQ.Set("TransactingPartyID", partyIDStr)
	}
	createHref := routePath(app, nameCreate)
	if enc := createQ.Encode(); enc != "" {
		createHref += "?" + enc
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Select Payment",
		Sidebar: accountingSidebar(app),
		Modal:   true,
		Main: fragments.PickerPage(fragments.PickerView{
			Title:                "Select Payment",
			StorageKey:           view.StorageKey,
			Action:               view.Action,
			CreateHref:           createHref,
			ForID:                forID,
			TransactingPartyID:   partyIDStr,
			Query:                view.Query,
			Sort:                 view.Sort,
			Schema:               view.Schema,
			Error:                view.Error,
			Currency:             view.Currency,
			MinorUnit:            view.MinorUnit,
			Rows:                 view.Rows,
			Page:                 view.Page,
			PageSize:             view.PageSize,
			Pages:                view.Pages,
			PrevHref:             view.PrevHref,
			NextHref:             view.NextHref,
			Columns:              view.Columns,
			Enabled:              view.Enabled,
			SortNumber:           view.SortNumber,
			SortTransactingParty: view.SortTransactingParty,
			SortAmount:           view.SortAmount,
			SortDate:             view.SortDate,
		}),
	})
}

func transactingPartyPaymentsPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	cid := parsePositiveInt64(r.PathValue("id"))
	if cid <= 0 {
		http.NotFound(w, r)
		return
	}
	renderPaymentsTable(app, w, r, cid)
}

func renderPaymentsTable(app *core.App, w http.ResponseWriter, r *http.Request, customerID int64) {
	view, err := paymentsListView(r.Context(), app, financecommon.RequestValues(r), customerID, "")
	if err != nil {
		internalError(w, "renderPaymentsTable", err)
		return
	}
	crumbs := []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Payments"}}
	sidebar := accountingSidebar(app)
	if customerID > 0 {
		if pc, ps, ok := partyChrome(app, r, customerID, "payments", "Payments"); ok {
			crumbs, sidebar = pc, ps
		}
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Payments",
		Crumbs:  crumbs,
		Sidebar: sidebar,
		Main:    fragments.ListPage(view),
	})
}

// paymentsListView builds the payments table for the query values vals. A positive customerID scopes
// it to one transacting party, with every control (search, sort, columns, paging) pointing at that
// party's payments page. storageKey overrides the table's localStorage key when not empty.
func paymentsListView(ctx context.Context, app *core.App, vals url.Values, customerID int64, storageKey string) (fragments.ListView, error) {
	base := routePath(app, nameList)
	if customerID > 0 {
		base = routePath(app, nameTransactingPartyPayments, "id", strconv.FormatInt(customerID, 10))
	}
	return paymentsListViewWithBase(ctx, app, vals, customerID, base, storageKey)
}

func paymentsListViewWithBase(ctx context.Context, app *core.App, vals url.Values, customerID int64, base, storageKey string) (fragments.ListView, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return fragments.ListView{}, err
	}
	page := financecommon.ParsePage(vals.Get("page"))
	size := financecommon.ParsePageSize(vals.Get("page_size"))
	q := strings.TrimSpace(vals.Get("q"))
	var conds []string
	var args []any
	if customerID > 0 {
		args = append(args, customerID)
		conds = append(conds, "p.transacting_party_id = $1")
	}
	var searchErr string
	switch {
	case q == "":
	case !financecommon.IsLuceneQuery(q):
		args = append(args, pgdb.LikePattern(q))
		conds = append(conds, paymentModel().PlainTextMatch("p", len(args)))
	default:
		sub, subArgs, err := financecommon.LuceneIDSubquery(ctx, pool, paymentSearchModel(app), q)
		if se, ok := errors.AsType[financecommon.SearchError](err); ok {
			searchErr = se.Message
		} else if err != nil {
			return fragments.ListView{}, err
		} else {
			conds = append(conds, "p.id IN ("+financecommon.ShiftPlaceholders(sub, len(args))+")")
			args = append(args, subArgs...)
		}
	}
	if searchErr != "" {
		conds = append(conds, "FALSE")
	}
	where := "TRUE"
	if len(conds) > 0 {
		where = strings.Join(conds, " AND ")
	}
	var total int
	if searchErr == "" {
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM finance_payments.payments p WHERE `+where, args...).Scan(&total); err != nil {
			return fragments.ListView{}, err
		}
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	sortKey, sortExpr, sortDir := financecommon.ParseSort(vals.Get("sort"), map[string]string{
		"id":                "p.id",
		"number":            "p.number",
		"transacting_party": "CASE WHEN cust.is_individual THEN COALESCE(cust_ct.name, '') ELSE COALESCE(cust_co.name, '') END",
		"amount":            "p.amount",
		"date":              "p.datetime",
	}, "id", "desc")
	orderDir := "DESC"
	if sortDir == "asc" {
		orderDir = "ASC"
	}
	orderBy := fmt.Sprintf("%s %s, p.id %s", sortExpr, orderDir, orderDir)
	if sortKey == "id" {
		orderBy = "p.id " + orderDir
	}
	custJoins := ""
	if sortKey == "transacting_party" {
		custJoins = `
			LEFT JOIN transacting_party.transacting_parties cust ON cust.id = p.transacting_party_id
			LEFT JOIN companies.companies cust_co ON cust_co.id = cust.company_id
			LEFT JOIN contacts.contacts cust_ct ON cust_ct.id = cust.individual_id`
	}
	rows, err := pool.Query(ctx,
		fmt.Sprintf(`SELECT p.id, p.number, p.transacting_party_id, p.amount, p.datetime FROM finance_payments.payments p%s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
			custJoins, where, orderBy, len(args)+1, len(args)+2),
		append(args, size, offset)...,
	)
	if err != nil {
		return fragments.ListView{}, err
	}
	defer rows.Close()

	type rawRow struct {
		id, cid int64
		num     string
		amt     formula.Decimal
		dt      time.Time
	}
	var raw []rawRow
	var custIDs []int64
	for rows.Next() {
		var rr rawRow
		if err := rows.Scan(&rr.id, &rr.num, &rr.cid, &rr.amt, &rr.dt); err != nil {
			return fragments.ListView{}, err
		}
		raw = append(raw, rr)
		custIDs = append(custIDs, rr.cid)
	}

	custNames := map[int64]string{}
	if getCust, ok := app.GetItem[customer.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party"); ok && getCust != nil {
		for _, cid := range custIDs {
			if _, seen := custNames[cid]; !seen {
				if c, err := getCust(ctx, cid); err == nil {
					custNames[cid] = c.Name
				}
			}
		}
	}
	items := make([]fragments.PaymentRow, 0, len(raw))
	for _, rr := range raw {
		cname := custNames[rr.cid]
		if cname == "" {
			cname = fmt.Sprintf("Transacting party #%d", rr.cid)
		}
		idStr := strconv.FormatInt(rr.id, 10)
		amtStr := rr.amt.FormatFixed(2)
		disp := rr.num
		if disp == "" {
			disp = "#" + idStr
		}
		disp = fmt.Sprintf("%s (%s)", disp, amtStr)
		items = append(items, fragments.PaymentRow{
			IDText:   idStr,
			Display:  disp,
			Href:     routePath(app, nameDetail, "id", idStr),
			Number:   rr.num,
			Customer: cname,
			Amount:   rr.amt.String(),
			Date:     rr.dt.In(usersLib.Location(app, ctx)).Format("2006-01-02 15:04"),
		})
	}
	var prev, next string
	if page > 1 {
		prev = financecommon.PageSizeHref(base, vals, page-1, size)
	}
	if page < pages {
		next = financecommon.PageSizeHref(base, vals, page+1, size)
	}
	cols, enabledCols, _ := webcomponents.ParseColumns(vals.Get("columns"), []webcomponents.ColumnSpec{
		{Key: "number", Label: "Number"},
		{Key: "transacting_party", Label: "Transacting party"},
		{Key: "amount", Label: "Amount"},
		{Key: "date", Label: "Date"},
	})
	if storageKey == "" {
		storageKey = "finance-payments-list"
	}
	cf := defaultCurrencyFormat(ctx, app)
	return fragments.ListView{
		Title:                "Payments",
		StorageKey:           storageKey,
		Action:               base,
		Query:                q,
		Sort:                 strings.TrimSpace(vals.Get("sort")),
		Schema:               paymentSearchSchema(app),
		Error:                searchErr,
		CreateHref:           routePath(app, nameCreate),
		Currency:             cf.Symbol,
		MinorUnit:            cf.MinorUnit,
		Columns:              cols,
		Enabled:              enabledCols,
		Rows:                 items,
		Page:                 page,
		PageSize:             size,
		Pages:                pages,
		PrevHref:             prev,
		NextHref:             next,
		SortNumber:           financecommon.BuildSortHeader(base, vals, "Number", "number", sortKey, sortDir),
		SortTransactingParty: financecommon.BuildSortHeader(base, vals, "Transacting party", "transacting_party", sortKey, sortDir),
		SortAmount:           financecommon.BuildSortHeader(base, vals, "Amount", "amount", sortKey, sortDir),
		SortDate:             financecommon.BuildSortHeader(base, vals, "Date", "date", sortKey, sortDir),
	}, nil
}

func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "detailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var rec PaymentRecord
	err = pool.QueryRow(r.Context(), `
		SELECT id, number, transacting_party_id, amount, datetime, journal_entry_id
		FROM finance_payments.payments WHERE id = $1`, id).
		Scan(&rec.ID, &rec.Number, &rec.TransactingPartyID, &rec.Amount, &rec.Datetime, &rec.JournalEntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "detailPage query", err)
		return
	}
	custName := fmt.Sprintf("Transacting party #%d", rec.TransactingPartyID)
	if getCust, ok := app.GetItem[customer.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party"); ok && getCust != nil {
		if c, err := getCust(r.Context(), rec.TransactingPartyID); err == nil {
			custName = c.Name
		}
	}
	rows, err := pool.Query(r.Context(), `SELECT tax_id FROM finance_payments.payment_taxes WHERE payment_id = $1`, id)
	if err != nil {
		internalError(w, "detailPage taxes", err)
		return
	}
	var taxIDs []int64
	for rows.Next() {
		var tid int64
		if err := rows.Scan(&tid); err == nil {
			taxIDs = append(taxIDs, tid)
		}
	}
	rows.Close()
	var taxLabels []string
	if fn, ok := app.GetItem[financetaxes.LoadTaxesByIDsFunc]("finance_taxes", "services", "load_taxes_by_ids"); ok && fn != nil && len(taxIDs) > 0 {
		if tm, err := fn(r.Context(), taxIDs); err == nil {
			for _, tid := range taxIDs {
				if t, ok := tm[tid]; ok {
					taxLabels = append(taxLabels, t.Label())
				}
			}
		}
	}

	payLabel := strings.TrimSpace(rec.Number)
	if payLabel == "" {
		payLabel = "#" + strconv.FormatInt(id, 10)
	}
	cf := defaultCurrencyFormat(r.Context(), app)
	renderPage(app, w, r, fragments.Page{
		Title:   payLabel,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Payments", Href: routePath(app, nameList)}, {Label: payLabel}},
		Sidebar: paymentRecordSidebar(app, id, rec.Number),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:                rec.Number,
			Number:               rec.Number,
			CustomerName:         custName,
			TransactingPartyHref: fmt.Sprintf("/dashboard/finance/transacting-parties/%d", rec.TransactingPartyID),
			Amount:               rec.Amount.String(),
			Currency:             cf.Symbol,
			MinorUnit:            cf.MinorUnit,
			Date:                 rec.Datetime.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04"),
			Taxes:                strings.Join(taxLabels, ", "),
			JournalEntryHref:     fmt.Sprintf("/dashboard/finance/journal-entries/%d", rec.JournalEntryID),
			JournalEntryID:       strconv.FormatInt(rec.JournalEntryID, 10),
		}),
	})
}

func defaultCurrencyFormat(ctx context.Context, app *core.App) financeaccounts.CurrencyFormat {
	cf := financeaccounts.CurrencyFormat{MinorUnit: 2}
	if fn, ok := app.GetItem[financeaccounts.DefaultCurrencyFormatFunc]("finance_accounts", "services", "default_currency_format"); ok && fn != nil {
		if loaded, err := fn(ctx); err == nil {
			cf = loaded
		}
	}
	return cf
}

func transactingPartyLabel(app *core.App, ctx context.Context, id int64) string {
	if id <= 0 {
		return ""
	}
	if fn, ok := app.GetItem[customer.TransactingPartyDisplayNameFunc]("transacting_party", "services", "display_name"); ok && fn != nil {
		if name := fn(ctx, id); name != "" {
			return name
		}
	}
	if getCust, ok := app.GetItem[customer.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party"); ok && getCust != nil {
		if c, err := getCust(ctx, id); err == nil {
			return c.Name
		}
	}
	return ""
}

func journalLabel(app *core.App, ctx context.Context, id int64) string {
	if id <= 0 {
		return ""
	}
	if fn, ok := app.GetItem[financeaccounts.JournalLabelsFunc]("finance_accounts", "services", "journal_labels"); ok && fn != nil {
		if jm, err := fn(ctx, []int64{id}); err == nil {
			return jm[id]
		}
	}
	return ""
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	partyIDStr := strings.TrimSpace(r.URL.Query().Get("TransactingPartyID"))
	renderPage(app, w, r, fragments.Page{
		Title:   "New Payment",
		Sidebar: accountingSidebar(app),
		Modal:   true,
		Main: fragments.PaymentForm(fragments.FormView{
			Title:                   "New Payment",
			Action:                  webcomponents.WithFor(routePath(app, nameCreateSubmit), r),
			Cancel:                  routePath(app, nameList),
			TransactingPartyID:      partyIDStr,
			TransactingPartyDisplay: transactingPartyLabel(app, r.Context(), parsePositiveInt64(partyIDStr)),
			TransactingPartyPicker:  "/dashboard/transacting-parties/pick?for=transacting_party",
			Datetime:                financecommon.FormatDatetimeLocal(time.Now(), usersLib.Location(app, r.Context())),
			TaxPicker:               "/dashboard/finance-taxes/multi-select?multi=1&for=taxes",
			TaxCreate:               "/dashboard/finance-taxes/create",
			TaxSelected:             "/dashboard/finance-taxes/selected",
			JournalPicker:           "/dashboard/finance/journals/select?for=journal",
			LinesJSON:               "[]",
		}),
	})
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	_ = financecommon.ParseRequestForm(r)
	cid := parsePositiveInt64(r.FormValue("transacting_party_id"))
	amtStr := strings.TrimSpace(r.FormValue("amount"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	taxIDs := parseIDList(r.FormValue("tax_ids"))
	jid := parsePositiveInt64(r.FormValue("journal_id"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))

	renderErr := func(msg string) {
		resolvedLines := linesRaw
		if pool, err := poolFromBus(app); err == nil && pool != nil {
			resolvedLines = financecommon.ResolveJournalLinesJSON(r.Context(), pool, linesRaw)
		}
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Payment",
			Sidebar: accountingSidebar(app),
			Main: fragments.PaymentForm(fragments.FormView{
				Title:                   "New Payment",
				Action:                  webcomponents.WithFor(routePath(app, nameCreateSubmit), r),
				Cancel:                  routePath(app, nameList),
				Error:                   msg,
				TransactingPartyID:      r.FormValue("transacting_party_id"),
				TransactingPartyDisplay: transactingPartyLabel(app, r.Context(), cid),
				TransactingPartyPicker:  "/dashboard/transacting-parties/pick?for=transacting_party",
				Amount:                  amtStr,
				Datetime:                dtStr,
				TaxIDs:                  r.FormValue("tax_ids"),
				TaxPicker:               "/dashboard/finance-taxes/multi-select?multi=1&for=taxes",
				TaxCreate:               "/dashboard/finance-taxes/create",
				TaxSelected:             "/dashboard/finance-taxes/selected",
				JournalID:               r.FormValue("journal_id"),
				JournalDisplay:          journalLabel(app, r.Context(), jid),
				JournalPicker:           "/dashboard/finance/journals/select?for=journal",
				LinesJSON:               resolvedLines,
			}),
		})
	}
	if cid <= 0 {
		renderErr("Customer is required.")
		return
	}
	amt, err := formula.ParseDecimal(amtStr)
	if err != nil || amt.Sign() <= 0 {
		renderErr("Amount must be a positive decimal.")
		return
	}
	dt, err := financecommon.ParseDatetime(dtStr, usersLib.Location(app, r.Context()))
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	var lines []financeaccounts.JournalLineSpec
	if linesRaw != "" && linesRaw != "[]" {
		if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil {
			renderErr("Invalid custom journal lines JSON: " + err.Error())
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

	payID, _, err := createPaymentTx(r.Context(), app, tx, CreatePaymentInput{
		TransactingPartyID: cid,
		Amount:             amt,
		Datetime:           dt,
		TaxIDs:             taxIDs,
		JournalID:          jid,
		JournalLines:       lines,
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		internalError(w, "createSubmit commit", err)
		return
	}
	webcomponents.FinishFkeyOrRedirect(w, r, strconv.FormatInt(payID, 10), financecommon.DocLabel(r.Context(), pool, "finance_payments.payments", payID), routePath(app, nameDetail, "id", strconv.FormatInt(payID, 10)), nil)
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_payments: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

// partyChrome loads the transacting party's own breadcrumbs and sidebar for a party-scoped page.
// ok is false when the party plugin is not installed or the party does not exist.
func partyChrome(app *core.App, r *http.Request, partyID int64, activeKey, action string) (crumbs []fragments.Crumb, sidebar templ.Component, ok bool) {
	fn, found := app.GetItem[financeparties.PartyChromeFunc]("finance_transacting_parties", "services", "party_chrome")
	if !found || fn == nil {
		return nil, nil, false
	}
	chrome, err := fn(r.Context(), partyID, activeKey, action)
	if err != nil {
		return nil, nil, false
	}
	for _, c := range chrome.Crumbs {
		crumbs = append(crumbs, fragments.Crumb{Label: c.Label, Href: c.Href})
	}
	var convert func([]financeparties.ChromeItem) []fragments.SidebarItem
	convert = func(items []financeparties.ChromeItem) []fragments.SidebarItem {
		out := make([]fragments.SidebarItem, 0, len(items))
		for _, it := range items {
			out = append(out, fragments.SidebarItem{Title: it.Title, Href: it.Href, Active: it.Active, Open: it.Open, Children: convert(it.Children)})
		}
		return out
	}
	sections := make([]fragments.SidebarSection, 0, len(chrome.Sections))
	for _, s := range chrome.Sections {
		sections = append(sections, fragments.SidebarSection{Title: s.Title, Items: convert(s.Items)})
	}
	return crumbs, fragments.Sidebar(fragments.SidebarView{Sections: sections}), true
}

// paymentSearchSchema is the autocomplete schema for the payments search box.
func paymentSearchSchema(app *core.App) string {
	return financecommon.LuceneSchemaJSON(paymentSearchModel(app))
}
