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

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_purchases/lib/fragments"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func transactingPartyLabel(app *core.App, ctx context.Context, id int64) string {
	if fn, ok := app.GetItem[party.TransactingPartyDisplayNameFunc]("transacting_party", "services", "display_name"); ok && fn != nil {
		if name := fn(ctx, id); name != "" {
			return name
		}
	}
	return fmt.Sprintf("Transacting party #%d", id)
}

func vnodeLabelAndHref(ctx context.Context, app *core.App, id *int64) (string, string) {
	if id == nil || *id <= 0 {
		return "", ""
	}
	name := fmt.Sprintf("#%d", *id)
	if fn, ok := app.GetItem[filesystem.GetNodeFunc]("filesystem", "services", "get_node"); ok && fn != nil {
		if info, found, err := fn(ctx, *id); err == nil && found && info.Name != "" {
			name = info.Name
		}
	}
	href, _ := httplib.Path(app, "filesystem", "node", strconv.FormatInt(*id, 10))
	return name, href
}

func vnodePickerHref(app *core.App) string {
	p, err := httplib.Path(app, "filesystem", "file_select")
	if err != nil || p == "" {
		return "/dashboard/filesystem/file-select?for=vnode"
	}
	return webcomponents.AppendQuery(p, "for", "vnode")
}

func draftsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPurchaseListPage(app, w, r, "drafts")
}

func postedListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPurchaseListPage(app, w, r, "posted")
}

func cancelledListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPurchaseListPage(app, w, r, "cancelled")
}

func transactingPartyPurchasesPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	partyID := parsePositiveInt64(r.PathValue("id"))
	if partyID <= 0 {
		http.NotFound(w, r)
		return
	}
	renderPurchaseListPageFor(app, w, r, "posted", partyID)
}

func renderPurchaseListPage(app *core.App, w http.ResponseWriter, r *http.Request, tab string) {
	renderPurchaseListPageFor(app, w, r, tab, 0)
}

// renderPurchaseListPageFor lists purchases of tab. A positive partyID scopes the list to one
// transacting party and renders it inside that party's navigation.
func renderPurchaseListPageFor(app *core.App, w http.ResponseWriter, r *http.Request, tab string, partyID int64) {
	view, err := purchaseHubView(r.Context(), app, financecommon.RequestValues(r), tab, partyID, "")
	if err != nil {
		internalError(w, "renderPurchaseListPage", err)
		return
	}
	activeKey := "purchases-drafts"
	switch tab {
	case "posted":
		activeKey = "purchases-posted"
	case "cancelled":
		activeKey = "purchases-cancelled"
	}
	crumbs := []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: view.Title}}
	sidebar := accountingSidebar(app, activeKey)
	if partyID > 0 {
		if pc, ps, ok := partyChrome(app, r, partyID, "purchases", "Purchases"); ok {
			crumbs, sidebar = pc, ps
		}
	}
	renderPage(app, w, r, fragments.Page{
		Title:   view.Title,
		Crumbs:  crumbs,
		Sidebar: sidebar,
		Main:    fragments.HubPage(view),
	})
}

// purchaseHubView builds the purchase table of tab for the query values vals. A positive partyID scopes
// it to one transacting party, with every control (search, sort, columns, paging) pointing at that
// party's purchases page. storageKey overrides the table's localStorage key when not empty.
func purchaseHubView(ctx context.Context, app *core.App, vals url.Values, tab string, partyID int64, storageKey string) (fragments.HubView, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return fragments.HubView{}, err
	}
	title := "Draft Purchases"
	action := routePath(app, nameDraftsList)
	createHref := routePath(app, nameDraftCreate)
	createLabel := "New draft purchase"
	emptyText := "No draft purchases found."
	switch tab {
	case "posted":
		title = "Posted Purchases"
		action = routePath(app, namePostedList)
		createHref = ""
		createLabel = ""
		emptyText = "No posted purchases found."
	case "cancelled":
		title = "Cancelled Purchases"
		action = routePath(app, nameCancelledList)
		createHref = ""
		createLabel = ""
		emptyText = "No cancelled purchases found."
	}
	if partyID > 0 {
		action = routePath(app, nameTransactingPartyPurchases, "id", strconv.FormatInt(partyID, 10))
	}
	q := strings.TrimSpace(vals.Get("q"))
	sortKey, _, sortDir := financecommon.ParseSort(vals.Get("sort"), map[string]string{
		"id":                "id",
		"internal_number":   "internal_number",
		"number":            "number",
		"transacting_party": "transacting_party",
		"date":              "date",
		"delivery_date":     "delivery_date",
		"references":        "references",
		"payment_reference": "payment_reference",
		"bank_account":      "bank_account",
		"vnode":             "vnode",
		"remarks":           "remarks",
		"total":             "total",
	}, "id", "desc")
	purchaseSpecs := []webcomponents.ColumnSpec{
		{Key: "internal_number", Label: "Internal Number", Default: true},
		{Key: "number", Label: "Number", Default: true},
		{Key: "transacting_party", Label: "Transacting party", Default: true},
		{Key: "date", Label: "Date", Default: true},
		{Key: "delivery_date", Label: "Delivery Date"},
		{Key: "references", Label: "References"},
		{Key: "payment_reference", Label: "Payment Ref"},
		{Key: "bank_account", Label: "Bank Account"},
		{Key: "vnode", Label: "Attachment"},
		{Key: "remarks", Label: "Remarks"},
		{Key: "total", Label: "Total", Default: true},
	}
	cols, enabledCols, _ := webcomponents.ParseColumns(vals.Get("columns"), purchaseSpecs)
	pageSize := financecommon.ParsePageSize(vals.Get("page_size"))
	var (
		total     int64
		summaries []PurchaseSummary
		searchErr string
	)
	filter, err := newPurchaseFilter(ctx, app, pool, tab, q)
	if se, ok := errors.AsType[pgdb.SearchError](err); ok {
		searchErr = se.Message
	} else if err != nil {
		return fragments.HubView{}, err
	}
	if searchErr == "" {
		if total, err = countPurchases(ctx, pool, tab, filter, partyID); err != nil {
			return fragments.HubView{}, err
		}
	}
	pages := financecommon.PageCount(total, pageSize)
	page := min(financecommon.ParsePage(vals.Get("page")), pages)
	if searchErr == "" {
		if summaries, err = searchPurchasesPage(ctx, pool, tab, filter, partyID, sortKey, sortDir, pageSize, (page-1)*pageSize); err != nil {
			return fragments.HubView{}, err
		}
	}
	var prevHref, nextHref string
	if page > 1 {
		prevHref = financecommon.PageSizeHref(action, vals, page-1, pageSize)
	}
	if page < pages {
		nextHref = financecommon.PageSizeHref(action, vals, page+1, pageSize)
	}

	var rows []fragments.HubRow
	for _, s := range summaries {
		var href, editHref, deleteHref string
		idStr := strconv.FormatInt(s.ID, 10)
		switch tab {
		case "posted":
			href = routePath(app, namePostedDetail, "id", idStr)
		case "cancelled":
			href = routePath(app, nameCancelledDetail, "id", idStr)
		default:
			href = routePath(app, nameDraftDetail, "id", idStr)
			editHref = routePath(app, nameDraftEdit, "id", idStr)
			deleteHref = routePath(app, nameDraftDelete, "id", idStr)
		}
		delivDate := ""
		if s.DeliveryDate != nil {
			delivDate = s.DeliveryDate.Format("2006-01-02")
		}
		vnodeName, _ := vnodeLabelAndHref(ctx, app, s.VNodeID)
		rows = append(rows, fragments.HubRow{
			IDText:           idStr,
			Href:             href,
			EditHref:         editHref,
			DeleteHref:       deleteHref,
			InternalNumber:   s.InternalNumber,
			Number:           s.Number,
			TransactingParty: transactingPartyLabel(app, ctx, s.TransactingPartyID),
			Date:             s.Datetime.In(usersLib.Location(app, ctx)).Format("2006-01-02"),
			DeliveryDate:     delivDate,
			References:       financecommon.FormatReferences(s.References),
			PaymentReference: s.PaymentReference,
			BankAccount:      s.BankAccount,
			VNode:            vnodeName,
			Remarks:          s.Remarks,
			Total:            s.Total.String(),
		})
	}
	if storageKey == "" {
		storageKey = "finance-purchases-" + tab
	}
	cf := defaultCurrencyFormat(ctx, app)
	return fragments.HubView{
		Title:                title,
		StorageKey:           storageKey,
		CreateHref:           createHref,
		CreateLabel:          createLabel,
		Action:               action,
		Query:                q,
		Sort:                 strings.TrimSpace(vals.Get("sort")),
		Schema:               purchaseSearchSchema(app, tab),
		Error:                searchErr,
		EmptyText:            emptyText,
		DefaultColumns:       webcomponents.DefaultColumns(purchaseSpecs),
		Currency:             cf.Symbol,
		MinorUnit:            cf.MinorUnit,
		Columns:              cols,
		Enabled:              enabledCols,
		Rows:                 rows,
		Page:                 page,
		Pages:                pages,
		PageSize:             pageSize,
		PrevHref:             prevHref,
		NextHref:             nextHref,
		SortInternalNumber:   financecommon.BuildSortHeader(action, vals, "Internal Number", "internal_number", sortKey, sortDir),
		SortNumber:           financecommon.BuildSortHeader(action, vals, "Number", "number", sortKey, sortDir),
		SortTransactingParty: financecommon.BuildSortHeader(action, vals, "Transacting party", "transacting_party", sortKey, sortDir),
		SortDate:             financecommon.BuildSortHeader(action, vals, "Date", "date", sortKey, sortDir),
		SortDeliveryDate:     financecommon.BuildSortHeader(action, vals, "Delivery Date", "delivery_date", sortKey, sortDir),
		SortReferences:       financecommon.BuildSortHeader(action, vals, "References", "references", sortKey, sortDir),
		SortPaymentReference: financecommon.BuildSortHeader(action, vals, "Payment Ref", "payment_reference", sortKey, sortDir),
		SortBankAccount:      financecommon.BuildSortHeader(action, vals, "Bank Account", "bank_account", sortKey, sortDir),
		SortVNode:            financecommon.BuildSortHeader(action, vals, "Attachment", "vnode", sortKey, sortDir),
		SortRemarks:          financecommon.BuildSortHeader(action, vals, "Remarks", "remarks", sortKey, sortDir),
		SortTotal:            financecommon.BuildSortHeader(action, vals, "Total", "total", sortKey, sortDir),
	}, nil
}

func defaultPurchaseBankAccount(ctx context.Context, app *core.App) (string, string) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", ""
	}
	var id *int64
	if err := pool.QueryRow(ctx, `SELECT default_bank_account_id FROM finance_purchases.purchase_preferences WHERE id = 1`).Scan(&id); err != nil || id == nil || *id <= 0 {
		return "", ""
	}
	return strconv.FormatInt(*id, 10), financecommon.BankAccountLabel(ctx, pool, *id)
}

func defaultPurchaseReferences(ctx context.Context, app *core.App) string {
	pool, err := poolFromBus(app)
	if err != nil {
		return "[]"
	}
	var refs [][2]string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(default_references, '[]'::jsonb) FROM finance_purchases.purchase_preferences WHERE id = 1`).Scan(&refs); err != nil {
		return "[]"
	}
	return financecommon.MarshalReferencesJSON(refs)
}

func optInt64Ptr(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	return &v
}

func draftCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	baID, baDisp := defaultPurchaseBankAccount(r.Context(), app)
	renderPage(app, w, r, fragments.Page{
		Title:   "New Draft Purchase",
		Sidebar: accountingSidebar(app),
		Modal:   true,
		Main: fragments.DraftForm(fragments.DraftFormView{
			Title:                  "New Draft Purchase",
			Action:                 webcomponents.WithFor(routePath(app, nameDraftCreateSub), r),
			Submit:                 "Create Draft",
			Cancel:                 routePath(app, nameDraftsList),
			TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
			BankAccountID:          baID,
			BankAccountDisplay:     baDisp,
			VNodePicker:            vnodePickerHref(app),
			ReferencesJSON:         defaultPurchaseReferences(r.Context(), app),
			Datetime:               financecommon.FormatDatetimeLocal(time.Now(), usersLib.Location(app, r.Context())),
			LinesJSON:              "[]",
		}),
	})
}

func draftCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	_ = financecommon.ParseRequestForm(r)
	vid := parsePositiveInt64(r.FormValue("transacting_party_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	delivStr := strings.TrimSpace(r.FormValue("delivery_date"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Draft Purchase",
			Sidebar: accountingSidebar(app),
			Main: fragments.DraftForm(fragments.DraftFormView{
				Title:                  "New Draft Purchase",
				Action:                 webcomponents.WithFor(routePath(app, nameDraftCreateSub), r),
				Submit:                 "Create Draft",
				Cancel:                 routePath(app, nameDraftsList),
				Error:                  msg,
				TransactingPartyID:     r.FormValue("transacting_party_id"),
				TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
				VNodeID:                r.FormValue("vnode_id"),
				VNodePicker:            vnodePickerHref(app),
				InternalNumber:         r.FormValue("internal_number"),
				Number:                 r.FormValue("number"),
				ReferencesJSON:         r.FormValue("references"),
				Datetime:               dtStr,
				DeliveryDate:           delivStr,
				Remarks:                r.FormValue("remarks"),
				LinesJSON:              linesRaw,
			}),
		})
	}
	if vid <= 0 {
		renderErr("Transacting party is required.")
		return
	}
	dt, err := financecommon.ParseDatetime(dtStr, usersLib.Location(app, r.Context()))
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	delivDate, err := financecommon.ParseOptionalDate(delivStr)
	if err != nil {
		renderErr("Delivery Date must be valid YYYY-MM-DD.")
		return
	}
	var lines []LineInput
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil || len(lines) == 0 {
		renderErr("At least one valid purchase line JSON is required.")
		return
	}
	refs, err := financecommon.ParseReferencesJSON(r.FormValue("references"))
	if err != nil {
		renderErr("References must be valid JSON.")
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftCreateSubmit pool", err)
		return
	}
	baID := parsePositiveInt64(r.FormValue("bank_account_id"))
	vnodeID := parsePositiveInt64(r.FormValue("vnode_id"))
	id, err := createDraftPurchase(r.Context(), app, pool, DraftPurchaseInput{
		TransactingPartyID: vid,
		BankAccountID:      optInt64Ptr(baID),
		VNodeID:            optInt64Ptr(vnodeID),
		Datetime:           dt,
		DeliveryDate:       delivDate,
		InternalNumber:     r.FormValue("internal_number"),
		Number:             r.FormValue("number"),
		References:         refs,
		Remarks:            r.FormValue("remarks"),
		Lines:              lines,
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	var label string
	_ = pool.QueryRow(r.Context(), `SELECT internal_number FROM finance_purchases.draft_purchases WHERE id = $1`, id).Scan(&label)
	if label == "" {
		label = fmt.Sprintf("#%d", id)
	}
	webcomponents.FinishFkeyOrRedirect(w, r, strconv.FormatInt(id, 10), label, routePath(app, nameDraftDetail, "id", strconv.FormatInt(id, 10)), nil)
}

func draftDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var internalNum, num, rem string
	var refs [][2]string
	var vid int64
	var vnodeID *int64
	var dt time.Time
	var delivDate *time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT d.internal_number, COALESCE(d.number, ''), COALESCE(d."references", '[]'::jsonb), COALESCE(d.remarks, ''), d.transacting_party_id, d.vnode_id, d.datetime, d.delivery_date
		FROM finance_purchases.draft_purchases d WHERE d.id = $1`, id).
		Scan(&internalNum, &num, &refs, &rem, &vid, &vnodeID, &dt, &delivDate)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "draftDetailPage query", err)
		return
	}
	total, err := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_purchases.draft_purchase_lines", "draft_purchase_id",
		"finance_purchases.draft_purchase_line_taxes", "draft_purchase_line_id",
		"finance_purchases.draft_purchase_taxes", "draft_purchase_id",
	)
	if err != nil {
		internalError(w, "draftDetailPage total", err)
		return
	}
	lineCols, lineEnabled, _ := webcomponents.ParseColumns(r.URL.Query().Get("columns"), purchaseLineColumns)
	lines, err := loadPurchaseDetailLines(r.Context(), pool, "finance_purchases.draft_purchase_lines", "draft_purchase_id", "finance_purchases.draft_purchase_line_taxes", "draft_purchase_line_id", id)
	if err != nil {
		internalError(w, "draftDetailPage lines", err)
		return
	}
	vnodeName, vnodeHref := vnodeLabelAndHref(r.Context(), app, vnodeID)
	idStr := strconv.FormatInt(id, 10)
	cf := defaultCurrencyFormat(r.Context(), app)
	renderPage(app, w, r, fragments.Page{
		Title:   internalNum,
		Crumbs:  purchaseSectionCrumbs(app, "draft", id, internalNum, ""),
		Sidebar: purchaseRecordSidebar(app, "draft", id, internalNum),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:            internalNum,
			InternalNumber:   internalNum,
			Number:           num,
			TransactingParty: transactingPartyLabel(app, r.Context(), vid),
			Date:             dt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04"),
			DeliveryDate:     financecommon.FormatOptionalDate(delivDate),
			References:       refs,
			VNode:            vnodeName,
			VNodeHref:        vnodeHref,
			Remarks:          rem,
			Total:            total.String(),
			Currency:         cf.Symbol,
			MinorUnit:        cf.MinorUnit,
			LineColumns:      lineCols,
			LineEnabled:      lineEnabled,
			Lines:            lines,
			PDFHref:          routePath(app, nameDraftPDFModal, "id", idStr),
			EditHref:         routePath(app, nameDraftEdit, "id", idStr),
			PostHref:         routePath(app, nameDraftPost, "id", idStr),
		}),
	})
}

func loadPurchaseEditLines(ctx context.Context, pool *pgxpool.Pool, draftID int64) ([]LineInput, error) {
	rows, err := pool.Query(ctx, `
		SELECT l.id, COALESCE(l.product_id, 0), COALESCE(NULLIF(p.name, ''), l.product_name, ''), COALESCE(l.product_name, ''), l.hsn_code, l.rate, l.quantity, l.variable_values, COALESCE(l.remarks, '')
		FROM finance_purchases.draft_purchase_lines l
		LEFT JOIN finance_products.products p ON p.id = l.product_id
		WHERE l.draft_purchase_id = $1 ORDER BY l.id`, draftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []LineInput
	var lineIDs []int64
	for rows.Next() {
		var id int64
		var l LineInput
		if err := rows.Scan(&id, &l.ProductID, &l.ProductDisplay, &l.ProductName, &l.HSNCode, &l.Rate, &l.Quantity, &l.VariableValues, &l.Remarks); err != nil {
			return nil, err
		}
		settleLineProduct(&l)
		lines = append(lines, l)
		lineIDs = append(lineIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(lineIDs) == 0 {
		return lines, nil
	}
	taxRows, err := pool.Query(ctx, `
		SELECT lt.draft_purchase_line_id, t.id, t.name, t.percentage, t.tax_type::text
		FROM finance_purchases.draft_purchase_line_taxes lt
		JOIN finance_taxes.taxes t ON t.id = lt.tax_id
		WHERE lt.draft_purchase_line_id = ANY($1)
		ORDER BY t.id`, lineIDs)
	if err != nil {
		return nil, err
	}
	defer taxRows.Close()
	indexOf := make(map[int64]int, len(lineIDs))
	for i, id := range lineIDs {
		indexOf[id] = i
	}
	for taxRows.Next() {
		var lineID, taxID int64
		var name, taxType string
		var pct formula.Decimal
		if err := taxRows.Scan(&lineID, &taxID, &name, &pct, &taxType); err != nil {
			return nil, err
		}
		i, ok := indexOf[lineID]
		if !ok {
			continue
		}
		lines[i].TaxIDs = append(lines[i].TaxIDs, taxID)
		if lines[i].TaxLabels == nil {
			lines[i].TaxLabels = map[int64]string{}
		}
		lines[i].TaxLabels[taxID] = fmt.Sprintf("%s (%s%%)", name, pct.String())
		if lines[i].TaxRates == nil {
			lines[i].TaxRates = map[int64]LineTaxRate{}
		}
		lines[i].TaxRates[taxID] = LineTaxRate{Percentage: pct.String(), TaxType: taxType}
	}
	if err := taxRows.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func draftEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var internalNum, num, rem string
	var refs [][2]string
	var vid int64
	var bankAcctID, vnodeID *int64
	var dt time.Time
	var delivDate *time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT internal_number, COALESCE(number, ''), COALESCE("references", '[]'::jsonb), COALESCE(remarks, ''), transacting_party_id, bank_account_id, vnode_id, datetime, delivery_date
		FROM finance_purchases.draft_purchases WHERE id = $1`, id).Scan(&internalNum, &num, &refs, &rem, &vid, &bankAcctID, &vnodeID, &dt, &delivDate)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "draftEditForm query", err)
		return
	}
	lines, err := loadPurchaseEditLines(r.Context(), pool, id)
	if err != nil {
		internalError(w, "draftEditForm lines", err)
		return
	}
	lb, _ := json.Marshal(lines)
	if len(lines) == 0 {
		lb = []byte("[]")
	}
	var baIDStr, baDisp string
	if bankAcctID != nil && *bankAcctID > 0 {
		baIDStr = strconv.FormatInt(*bankAcctID, 10)
		baDisp = financecommon.BankAccountLabel(r.Context(), pool, *bankAcctID)
	}
	var vnodeIDStr, vnodeDisp string
	if vnodeID != nil && *vnodeID > 0 {
		vnodeIDStr = strconv.FormatInt(*vnodeID, 10)
		vnodeDisp, _ = vnodeLabelAndHref(r.Context(), app, vnodeID)
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Draft Purchase",
		Sidebar: purchaseRecordSidebar(app, "draft", id, internalNum),
		Modal:   true,
		Main: fragments.DraftForm(fragments.DraftFormView{
			Title:                  "Edit Draft Purchase",
			Action:                 routePath(app, nameDraftEditSub, "id", idStr),
			Submit:                 "Save",
			DeleteHref:             routePath(app, nameDraftDelete, "id", idStr),
			TransactingPartyID:     strconv.FormatInt(vid, 10),
			TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
			BankAccountID:          baIDStr,
			BankAccountDisplay:     baDisp,
			VNodeID:                vnodeIDStr,
			VNodeDisplay:           vnodeDisp,
			VNodePicker:            vnodePickerHref(app),
			InternalNumber:         internalNum,
			Number:                 num,
			ReferencesJSON:         financecommon.MarshalReferencesJSON(refs),
			Datetime:               financecommon.FormatDatetimeLocal(dt, usersLib.Location(app, r.Context())),
			DeliveryDate:           financecommon.FormatOptionalDate(delivDate),
			Remarks:                rem,
			LinesJSON:              string(lb),
		}),
	})
}

func draftEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := strconv.FormatInt(id, 10)
	_ = financecommon.ParseRequestForm(r)
	vid := parsePositiveInt64(r.FormValue("transacting_party_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	delivStr := strings.TrimSpace(r.FormValue("delivery_date"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Draft Purchase",
			Sidebar: purchaseRecordSidebar(app, "draft", id, r.FormValue("internal_number")),
			Main: fragments.DraftForm(fragments.DraftFormView{
				Title:                  "Edit Draft Purchase",
				Action:                 routePath(app, nameDraftEditSub, "id", idStr),
				Submit:                 "Save",
				DeleteHref:             routePath(app, nameDraftDelete, "id", idStr),
				Error:                  msg,
				TransactingPartyID:     r.FormValue("transacting_party_id"),
				TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
				VNodeID:                r.FormValue("vnode_id"),
				VNodePicker:            vnodePickerHref(app),
				InternalNumber:         r.FormValue("internal_number"),
				Number:                 r.FormValue("number"),
				ReferencesJSON:         r.FormValue("references"),
				Datetime:               dtStr,
				DeliveryDate:           delivStr,
				Remarks:                r.FormValue("remarks"),
				LinesJSON:              linesRaw,
			}),
		})
	}
	if vid <= 0 {
		renderErr("Transacting party is required.")
		return
	}
	dt, err := financecommon.ParseDatetime(dtStr, usersLib.Location(app, r.Context()))
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	delivDate, err := financecommon.ParseOptionalDate(delivStr)
	if err != nil {
		renderErr("Delivery Date must be valid YYYY-MM-DD.")
		return
	}
	var lines []LineInput
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil || len(lines) == 0 {
		renderErr("At least one valid purchase line JSON is required.")
		return
	}
	refs, err := financecommon.ParseReferencesJSON(r.FormValue("references"))
	if err != nil {
		renderErr("References must be valid JSON.")
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftEditSubmit pool", err)
		return
	}
	baID := parsePositiveInt64(r.FormValue("bank_account_id"))
	vnodeID := parsePositiveInt64(r.FormValue("vnode_id"))
	if err := updateDraftPurchase(r.Context(), app, pool, id, DraftPurchaseInput{
		TransactingPartyID: vid,
		BankAccountID:      optInt64Ptr(baID),
		VNodeID:            optInt64Ptr(vnodeID),
		Datetime:           dt,
		DeliveryDate:       delivDate,
		InternalNumber:     r.FormValue("internal_number"),
		Number:             r.FormValue("number"),
		References:         refs,
		Remarks:            r.FormValue("remarks"),
		Lines:              lines,
	}); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameDraftDetail, "id", idStr), http.StatusSeeOther)
}

func draftDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Draft Purchase",
		Sidebar: purchaseRecordSidebar(app, "draft", parsePositiveInt64(idStr), ""),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Delete Draft Purchase",
			Message: "Delete this draft purchase?",
			Action:  routePath(app, nameDraftDeleteSub, "id", idStr),
			Submit:  "Delete",
			Cancel:  routePath(app, nameDraftDetail, "id", idStr),
			Variant: "error",
		}),
	})
}

func draftDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftDeleteSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if err := deleteDraftPurchase(r.Context(), pool, id); err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Draft Purchase",
			Sidebar: purchaseRecordSidebar(app, "draft", id, ""),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Delete Draft Purchase",
				Message: "Delete this draft purchase?",
				Action:  routePath(app, nameDraftDeleteSub, "id", r.PathValue("id")),
				Submit:  "Delete",
				Cancel:  routePath(app, nameDraftDetail, "id", r.PathValue("id")),
				Variant: "error",
				Error:   err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameDraftsList), http.StatusSeeOther)
}

func draftPostForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftPostForm pool", err)
		return
	}
	idStr := r.PathValue("id")
	id := parsePositiveInt64(idStr)
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	jid, jDisp, dt, linesJSON, err := previewDraftPurchasePost(r.Context(), app, pool, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	var errMsg string
	if err != nil {
		errMsg = err.Error()
	}
	jidStr := ""
	if jid > 0 {
		jidStr = strconv.FormatInt(jid, 10)
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Post Purchase",
		Sidebar: purchaseRecordSidebar(app, "draft", id, ""),
		Modal:   true,
		Main: fragments.PostForm(fragments.PostFormView{
			Title:          "Post Purchase",
			Action:         routePath(app, nameDraftPostSub, "id", idStr),
			Submit:         "Post Purchase",
			Cancel:         routePath(app, nameDraftDetail, "id", idStr),
			Error:          errMsg,
			JournalID:      jidStr,
			JournalDisplay: jDisp,
			Datetime:       financecommon.FormatDatetimeLocal(dt, usersLib.Location(app, r.Context())),
			LinesJSON:      linesJSON,
		}),
	})
}

func draftPostSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftPostSubmit pool", err)
		return
	}
	idStr := r.PathValue("id")
	id := parsePositiveInt64(idStr)
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	jid, dt, items, rawLines, parseErr := financecommon.ParsePostJEInput(r)
	renderErr := func(msg string) {
		jidStr := ""
		if jid > 0 {
			jidStr = strconv.FormatInt(jid, 10)
		}
		jDisp, linesJSON, _ := financecommon.BuildJournalLinesJSON(r.Context(), pool, jid, items)
		if linesJSON == "[]" && rawLines != "" {
			linesJSON = financecommon.ResolveJournalLinesJSON(r.Context(), pool, rawLines)
		}
		renderFormError(app, w, r, fragments.Page{
			Title:   "Post Purchase",
			Sidebar: purchaseRecordSidebar(app, "draft", id, ""),
			Main: fragments.PostForm(fragments.PostFormView{
				Title:          "Post Purchase",
				Action:         routePath(app, nameDraftPostSub, "id", idStr),
				Submit:         "Post Purchase",
				Cancel:         routePath(app, nameDraftDetail, "id", idStr),
				Error:          msg,
				JournalID:      jidStr,
				JournalDisplay: jDisp,
				Datetime:       strings.TrimSpace(r.FormValue("datetime")),
				LinesJSON:      linesJSON,
			}),
		})
	}
	if parseErr != nil {
		renderErr(parseErr.Error())
		return
	}
	jeLines := make([]financeaccounts.JournalLineSpec, 0, len(items))
	for _, it := range items {
		jeLines = append(jeLines, financeaccounts.JournalLineSpec{AccountID: it.AccountID, Amount: it.Amount})
	}
	postedID, err := postDraftPurchaseWithJE(r.Context(), app, pool, id, &postJEOverride{
		JournalID: jid,
		Datetime:  dt,
		Lines:     jeLines,
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, namePostedDetail, "id", strconv.FormatInt(postedID, 10)), http.StatusSeeOther)
}

func postedDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var internalNum, num, rem string
	var refs [][2]string
	var vid, jeID int64
	var vnodeID *int64
	var dt time.Time
	var delivDate *time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT p.internal_number, p.number, COALESCE(p."references", '[]'::jsonb), COALESCE(p.remarks, ''), p.transacting_party_id, p.vnode_id, p.datetime, p.delivery_date, p.journal_entry_id
		FROM finance_purchases.posted_purchases p WHERE p.id = $1`, id).
		Scan(&internalNum, &num, &refs, &rem, &vid, &vnodeID, &dt, &delivDate, &jeID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "postedDetailPage query", err)
		return
	}
	total, err := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_purchases.posted_purchase_lines", "posted_purchase_id",
		"finance_purchases.posted_purchase_line_taxes", "posted_purchase_line_id",
		"finance_purchases.posted_purchase_taxes", "posted_purchase_id",
	)
	if err != nil {
		internalError(w, "postedDetailPage total", err)
		return
	}
	lineCols, lineEnabled, _ := webcomponents.ParseColumns(r.URL.Query().Get("columns"), purchaseLineColumns)
	lines, err := loadPurchaseDetailLines(r.Context(), pool, "finance_purchases.posted_purchase_lines", "posted_purchase_id", "finance_purchases.posted_purchase_line_taxes", "posted_purchase_line_id", id)
	if err != nil {
		internalError(w, "postedDetailPage lines", err)
		return
	}
	vnodeName, vnodeHref := vnodeLabelAndHref(r.Context(), app, vnodeID)
	idStr := strconv.FormatInt(id, 10)
	cf := defaultCurrencyFormat(r.Context(), app)
	renderPage(app, w, r, fragments.Page{
		Title:   internalNum,
		Crumbs:  purchaseSectionCrumbs(app, "posted", id, internalNum, ""),
		Sidebar: purchaseRecordSidebar(app, "posted", id, internalNum),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:            internalNum,
			InternalNumber:   internalNum,
			Number:           num,
			TransactingParty: transactingPartyLabel(app, r.Context(), vid),
			Date:             dt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04"),
			DeliveryDate:     financecommon.FormatOptionalDate(delivDate),
			References:       refs,
			VNode:            vnodeName,
			VNodeHref:        vnodeHref,
			Remarks:          rem,
			Total:            total.String(),
			Currency:         cf.Symbol,
			MinorUnit:        cf.MinorUnit,
			LineColumns:      lineCols,
			LineEnabled:      lineEnabled,
			Lines:            lines,
			PDFHref:          routePath(app, namePostedPDFModal, "id", idStr),
			CancelHref:       routePath(app, namePostedCancel, "id", idStr),
			EntryHref:        fmt.Sprintf("/dashboard/finance/journal-entries/%d", jeID),
			EntryID:          strconv.FormatInt(jeID, 10),
		}),
	})
}

func postedCancelForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Cancel Purchase",
		Crumbs:  purchaseSectionCrumbs(app, "posted", parsePositiveInt64(idStr), "", "Cancel"),
		Sidebar: purchaseRecordSidebar(app, "posted", parsePositiveInt64(idStr), ""),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:      "Cancel Purchase",
			Message:    "Cancel this posted purchase and create a reversing journal entry?",
			Action:     routePath(app, namePostedCancelSub, "id", idStr),
			Submit:     "Cancel Purchase",
			Cancel:     routePath(app, namePostedDetail, "id", idStr),
			Variant:    "danger",
			WithReason: true,
		}),
	})
}

func postedCancelSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedCancelSubmit pool", err)
		return
	}
	_ = financecommon.ParseRequestForm(r)
	id := parsePositiveInt64(r.PathValue("id"))
	cancelledID, err := cancelPostedPurchase(r.Context(), app, pool, id, r.FormValue("reason"))
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Cancel Purchase",
			Crumbs:  purchaseSectionCrumbs(app, "posted", id, "", "Cancel"),
			Sidebar: purchaseRecordSidebar(app, "posted", id, ""),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:      "Cancel Purchase",
				Message:    "Cancel this posted purchase?",
				Action:     routePath(app, namePostedCancelSub, "id", r.PathValue("id")),
				Submit:     "Cancel Purchase",
				Cancel:     routePath(app, namePostedDetail, "id", r.PathValue("id")),
				Variant:    "danger",
				WithReason: true,
				Reason:     r.FormValue("reason"),
				Error:      err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameCancelledDetail, "id", strconv.FormatInt(cancelledID, 10)), http.StatusSeeOther)
}

func cancelledDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "cancelledDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var internalNum, num, rem string
	var refs [][2]string
	var vid, revID int64
	var vnodeID *int64
	var dt time.Time
	var delivDate *time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT c.internal_number, c.number, COALESCE(c."references", '[]'::jsonb), COALESCE(c.reason, ''), c.transacting_party_id, c.vnode_id, c.datetime, c.delivery_date, c.reversed_journal_entry_id
		FROM finance_purchases.cancelled_purchases c WHERE c.id = $1`, id).
		Scan(&internalNum, &num, &refs, &rem, &vid, &vnodeID, &dt, &delivDate, &revID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "cancelledDetailPage query", err)
		return
	}
	total, err := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_purchases.cancelled_purchase_lines", "cancelled_purchase_id",
		"finance_purchases.cancelled_purchase_line_taxes", "cancelled_purchase_line_id",
		"finance_purchases.cancelled_purchase_taxes", "cancelled_purchase_id",
	)
	if err != nil {
		internalError(w, "cancelledDetailPage total", err)
		return
	}
	lineCols, lineEnabled, _ := webcomponents.ParseColumns(r.URL.Query().Get("columns"), purchaseLineColumns)
	lines, err := loadPurchaseDetailLines(r.Context(), pool, "finance_purchases.cancelled_purchase_lines", "cancelled_purchase_id", "finance_purchases.cancelled_purchase_line_taxes", "cancelled_purchase_line_id", id)
	if err != nil {
		internalError(w, "cancelledDetailPage lines", err)
		return
	}
	vnodeName, vnodeHref := vnodeLabelAndHref(r.Context(), app, vnodeID)
	idStr := strconv.FormatInt(id, 10)
	cf := defaultCurrencyFormat(r.Context(), app)
	renderPage(app, w, r, fragments.Page{
		Title:   internalNum + " (Cancelled)",
		Crumbs:  purchaseSectionCrumbs(app, "cancelled", id, internalNum, ""),
		Sidebar: purchaseRecordSidebar(app, "cancelled", id, internalNum),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:            internalNum + " (Cancelled)",
			InternalNumber:   internalNum,
			Number:           num,
			TransactingParty: transactingPartyLabel(app, r.Context(), vid),
			Date:             dt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04"),
			DeliveryDate:     financecommon.FormatOptionalDate(delivDate),
			References:       refs,
			VNode:            vnodeName,
			VNodeHref:        vnodeHref,
			Remarks:          rem,
			Total:            total.String(),
			Currency:         cf.Symbol,
			MinorUnit:        cf.MinorUnit,
			LineColumns:      lineCols,
			LineEnabled:      lineEnabled,
			Lines:            lines,
			PDFHref:          routePath(app, nameCancelledPDFMod, "id", idStr),
			EntryHref:        fmt.Sprintf("/dashboard/finance/journal-entries/%d", revID),
			EntryID:          strconv.FormatInt(revID, 10),
		}),
	})
}

func bulkPDFs(app *core.App, w http.ResponseWriter, r *http.Request) {
	tab := r.URL.Query().Get("tab")
	if tab != "posted" && tab != "cancelled" {
		tab = "drafts"
	}
	ids := parseIDList(r.URL.Query().Get("ids"))
	if len(ids) == 0 {
		http.Error(w, "ids is required", http.StatusBadRequest)
		return
	}
	docs := make([]fragments.PDFDoc, 0, len(ids))
	for _, id := range ids {
		source, num, assets, err := buildPurchasePDFSource(r, app, tab, id)
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			internalError(w, "bulkPDFs", err)
			return
		}
		docs = append(docs, fragments.PDFDoc{
			Title:    num,
			Filename: fmt.Sprintf("%s_%d.pdf", pdfFilename(num), id),
			Source:   source,
			Assets:   assets,
		})
	}
	active := "purchases-drafts"
	switch tab {
	case "posted":
		active = "purchases-posted"
	case "cancelled":
		active = "purchases-cancelled"
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Purchase PDFs",
		Sidebar: accountingSidebar(app, active),
		Main:    fragments.PDFBulk(docs),
	})
}

func buildPurchasePDFSource(r *http.Request, app *core.App, tab string, id int64) (source, title, assets string, err error) {
	ctx := r.Context()
	pool, err := poolFromBus(app)
	if err != nil {
		return "", "", "", err
	}
	var tmplSrc string
	_ = pool.QueryRow(ctx, `SELECT COALESCE(purchase_pdf_template, '') FROM finance_purchases.purchase_preferences WHERE id = 1`).Scan(&tmplSrc)

	doc, err := loadPurchasePDF(ctx, pool, tab, id)
	if err != nil {
		return "", "", "", err
	}
	extras, err := pdfExtras(ctx, app, pool, tab, id)
	if err != nil {
		return "", "", "", err
	}
	source, assets, err = renderPurchasePDF(ctx, app, tmplSrc, doc, extras)
	return source, doc.Title, assets, err
}

func renderPurchasePDFModal(app *core.App, w http.ResponseWriter, r *http.Request, activeKey, tab, title string) {
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	source, num, assets, err := buildPurchasePDFSource(r, app, tab, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "purchase pdf", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   title,
		Sidebar: purchasePDFSidebar(app, tab, id, num),
		Modal:   true,
		Main: fragments.PDFPreview(fragments.PDFDoc{
			Title: title, Filename: pdfFilename(num) + ".pdf", Source: source, Assets: assets,
		}),
	})
}

func draftPDFModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPurchasePDFModal(app, w, r, "purchases-drafts", "drafts", "Draft Purchase PDF")
}

func postedPDFModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPurchasePDFModal(app, w, r, "purchases-posted", "posted", "Purchase PDF")
}

func cancelledPDFModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPurchasePDFModal(app, w, r, "purchases-cancelled", "cancelled", "Cancelled Purchase PDF")
}

// pdfFilename replaces characters outside [A-Za-z0-9_-] with hyphens, falling back
// to "document" when the trimmed input is empty.
func pdfFilename(number string) string {
	var b strings.Builder
	for _, ch := range strings.TrimSpace(number) {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b.WriteRune(ch)
		} else {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "document"
	}
	return b.String()
}

var purchaseLineColumns = []webcomponents.ColumnSpec{
	{Key: "product", Label: "Product"},
	{Key: "hsn", Label: "HSN/SAC"},
	{Key: "remarks", Label: "Remarks"},
	{Key: "qty", Label: "Qty"},
	{Key: "rate", Label: "Rate"},
	{Key: "taxes", Label: "Taxes"},
	{Key: "pre_tax", Label: "Pre-tax"},
	{Key: "tax", Label: "Tax"},
	{Key: "post_tax", Label: "Post-tax"},
}

func loadPurchaseDetailLines(ctx context.Context, pool *pgxpool.Pool, lineTable, fkCol, lineTaxTable, lineTaxFK string, docID int64) ([]fragments.DetailLineRow, error) {
	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT id, product_name, hsn_code, COALESCE(remarks, ''), quantity, rate, pre_tax_amount
		FROM %s WHERE %s = $1 ORDER BY id`, lineTable, fkCol), docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var lineIDs []int64
	var lineRows []fragments.DetailLineRow
	var linePreTaxes []formula.Decimal
	for rows.Next() {
		var lid int64
		var hsn *int64
		var prod, lrem string
		var qty, rate, pre formula.Decimal
		if err := rows.Scan(&lid, &prod, &hsn, &lrem, &qty, &rate, &pre); err != nil {
			return nil, err
		}
		hsnStr := ""
		if hsn != nil {
			hsnStr = strconv.FormatInt(*hsn, 10)
		}
		lineIDs = append(lineIDs, lid)
		linePreTaxes = append(linePreTaxes, pre)
		lineRows = append(lineRows, fragments.DetailLineRow{
			Product: prod,
			HSN:     hsnStr,
			Remarks: lrem,
			Qty:     qty.String(),
			Rate:    rate.String(),
			PreTax:  pre.String(),
			Tax:     formula.Zero.String(),
			PostTax: pre.String(),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if len(lineIDs) > 0 {
		ltRows, err := pool.Query(ctx, fmt.Sprintf(`
			SELECT lt.%s, t.name, t.percentage, t.tax_type::text
			FROM %s lt
			JOIN finance_taxes.taxes t ON t.id = lt.tax_id
			WHERE lt.%s = ANY($1)
			ORDER BY t.id`, lineTaxFK, lineTaxTable, lineTaxFK), lineIDs)
		if err == nil {
			defer ltRows.Close()
			byLine := map[int64][]string{}
			linePreByID := make(map[int64]formula.Decimal, len(lineIDs))
			lineTaxByID := map[int64]formula.Decimal{}
			for i, lid := range lineIDs {
				linePreByID[lid] = linePreTaxes[i]
			}
			for ltRows.Next() {
				var lid int64
				var tname, ttype string
				var tpct formula.Decimal
				if ltRows.Scan(&lid, &tname, &tpct, &ttype) == nil {
					byLine[lid] = append(byLine[lid], tname)
					amt := financecommon.TaxAmount(linePreByID[lid], tpct, ttype)
					lineTaxByID[lid] = lineTaxByID[lid].Add(amt)
				}
			}
			for i, lid := range lineIDs {
				lineRows[i].Taxes = strings.Join(byLine[lid], ", ")
				tax := lineTaxByID[lid]
				lineRows[i].Tax = tax.String()
				lineRows[i].PostTax = linePreTaxes[i].Add(tax).String()
			}
		}
	}
	return lineRows, nil
}

// partyChrome loads the transacting party's own breadcrumbs and sidebar for a party-scoped page.
// It reports !ok when lariv.finance_transacting_parties is absent or the party lookup fails.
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

func defaultCurrencyFormat(ctx context.Context, app *core.App) financeaccounts.CurrencyFormat {
	cf := financeaccounts.CurrencyFormat{MinorUnit: 2}
	if fn, ok := app.GetItem[financeaccounts.DefaultCurrencyFormatFunc]("finance_accounts", "services", "default_currency_format"); ok && fn != nil {
		if loaded, err := fn(ctx); err == nil {
			cf = loaded
		}
	}
	return cf
}
