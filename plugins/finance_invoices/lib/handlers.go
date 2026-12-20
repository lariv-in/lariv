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
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib/fragments"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var invoiceLineColSpecs = []webcomponents.ColumnSpec{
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

func quotationsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderInvoiceListPage(app, w, r, KindQuotation)
}

func draftsListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderInvoiceListPage(app, w, r, KindDraft)
}

func postedListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderInvoiceListPage(app, w, r, KindPosted)
}

func cancelledListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderInvoiceListPage(app, w, r, KindCancelled)
}

func transactingPartyInvoicesPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	partyID := parsePositiveInt64(r.PathValue("id"))
	if partyID <= 0 {
		http.NotFound(w, r)
		return
	}
	renderInvoiceListPageFor(app, w, r, KindPosted, partyID)
}

func renderInvoiceListPage(app *core.App, w http.ResponseWriter, r *http.Request, kind DetailKind) {
	renderInvoiceListPageFor(app, w, r, kind, 0)
}

// renderInvoiceListPageFor lists invoices of kind. A positive partyID scopes the list to one
// transacting party and renders it inside that party's navigation.
func renderInvoiceListPageFor(app *core.App, w http.ResponseWriter, r *http.Request, kind DetailKind, partyID int64) {
	view, err := invoiceHubView(r.Context(), app, financecommon.RequestValues(r), kind, partyID, "")
	if err != nil {
		internalError(w, "renderInvoiceListPage", err)
		return
	}
	crumbs := []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: view.Title}}
	sidebar := invoiceSidebar(app, kind, 0)
	if partyID > 0 {
		if pc, ps, ok := partyChrome(app, r, partyID, "invoices", "Invoices"); ok {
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

// invoiceHubView builds the invoice table of kind for the query values vals. A positive partyID scopes
// it to one transacting party, with every control (search, sort, columns, paging) pointing at that
// party's invoices page. storageKey overrides the table's localStorage key when not empty.
func invoiceHubView(ctx context.Context, app *core.App, vals url.Values, kind DetailKind, partyID int64, storageKey string) (fragments.HubView, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return fragments.HubView{}, err
	}
	tab := "drafts"
	title := "Draft Invoices"
	action := routePath(app, nameDraftsList)
	createHref := routePath(app, nameDraftCreate)
	createLabel := "New draft invoice"
	emptyText := "No draft invoices found."
	exportHref := ""
	switch kind {
	case KindQuotation:
		tab = "quotations"
		title = "Quotations"
		action = routePath(app, nameQuotationsList)
		createHref = routePath(app, nameQuotationCreate)
		createLabel = "New quotation"
		emptyText = "No quotations found."
	case KindPosted:
		tab = "posted"
		title = "Posted Invoices"
		action = routePath(app, namePostedList)
		createHref = ""
		createLabel = ""
		emptyText = "No posted invoices found."
		exportHref = routePath(app, namePostedExport)
	case KindCancelled:
		tab = "cancelled"
		title = "Cancelled Invoices"
		action = routePath(app, nameCancelledList)
		createHref = ""
		createLabel = ""
		emptyText = "No cancelled invoices found."
	}
	if partyID > 0 {
		action = routePath(app, nameTransactingPartyInvoices, "id", strconv.FormatInt(partyID, 10))
		exportHref = ""
	}
	q := strings.TrimSpace(vals.Get("q"))
	sortMap := map[string]string{
		"id":                "id",
		"number":            "number",
		"status":            "status",
		"transacting_party": "transacting_party",
		"date":              "date",
		"delivery_date":     "delivery_date",
		"references":        "references",
		"payment_reference": "payment_reference",
		"bank_account":      "bank_account",
		"remarks":           "remarks",
		"total":             "total",
	}
	if kind == KindPosted {
		sortMap["is_overdue"] = "is_overdue"
	}
	sortKey, _, sortDir := financecommon.ParseSort(vals.Get("sort"), sortMap, "id", "desc")
	hubSpecs := []webcomponents.ColumnSpec{
		{Key: "number", Label: "Number", Default: true},
		{Key: "status", Label: "Status", Default: true},
	}
	if kind == KindPosted {
		hubSpecs = append(hubSpecs, webcomponents.ColumnSpec{Key: "is_overdue", Label: "is_overdue", Default: true})
	}
	hubSpecs = append(hubSpecs,
		webcomponents.ColumnSpec{Key: "transacting_party", Label: "Transacting party", Default: true},
		webcomponents.ColumnSpec{Key: "date", Label: "Date", Default: true},
		webcomponents.ColumnSpec{Key: "delivery_date", Label: "Delivery Date"},
		webcomponents.ColumnSpec{Key: "references", Label: "References"},
		webcomponents.ColumnSpec{Key: "payment_reference", Label: "Payment Ref"},
		webcomponents.ColumnSpec{Key: "bank_account", Label: "Bank Account"},
		webcomponents.ColumnSpec{Key: "remarks", Label: "Remarks"},
		webcomponents.ColumnSpec{Key: "total", Label: "Total", Default: true},
	)
	addons := usableHubAddons(app, hubSpecs)
	extraColumns := make([]fragments.HubExtraColumn, 0, len(addons))
	for _, a := range addons {
		hubSpecs = append(hubSpecs, webcomponents.ColumnSpec{Key: a.Key, Label: hubAddonTitle(a)})
		extraColumns = append(extraColumns, fragments.HubExtraColumn{Key: a.Key, Title: hubAddonTitle(a)})
	}
	cols, enabledCols, _ := webcomponents.ParseColumns(vals.Get("columns"), hubSpecs)
	pageSize := financecommon.ParsePageSize(vals.Get("page_size"))
	var (
		total     int64
		summaries []InvoiceSummary
		searchErr string
	)
	filter, err := newInvoiceFilter(ctx, app, pool, tab, q)
	if se, ok := errors.AsType[financecommon.SearchError](err); ok {
		searchErr = se.Message
	} else if err != nil {
		return fragments.HubView{}, err
	}
	if searchErr == "" {
		if total, err = countInvoices(ctx, pool, tab, filter, partyID); err != nil {
			return fragments.HubView{}, err
		}
	}
	pages := financecommon.PageCount(total, pageSize)
	page := min(financecommon.ParsePage(vals.Get("page")), pages)
	if searchErr == "" {
		if summaries, err = searchInvoicesPage(ctx, pool, tab, filter, partyID, sortKey, sortDir, pageSize, (page-1)*pageSize); err != nil {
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
	extraCells, err := hubAddonCells(ctx, pool, kind, addons, enabledCols, summaries)
	if err != nil {
		return fragments.HubView{}, err
	}
	var rows []fragments.HubRow
	for _, s := range summaries {
		idStr := strconv.FormatInt(s.ID, 10)
		var href, editHref, deleteHref string
		switch kind {
		case KindQuotation:
			href = routePath(app, nameQuotationDetail, "id", idStr)
			editHref = routePath(app, nameQuotationEdit, "id", idStr)
			deleteHref = routePath(app, nameQuotationDelete, "id", idStr)
		case KindPosted:
			href = routePath(app, namePostedDetail, "id", idStr)
		case KindCancelled:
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
		var isOverdue bool
		var overdueText string
		if kind == KindPosted {
			isOverdue, overdueText = computeOverdue(s.DueDate, s.Status, time.Now(), usersLib.Location(app, ctx))
		}
		rows = append(rows, fragments.HubRow{
			IDText:           idStr,
			Href:             href,
			EditHref:         editHref,
			DeleteHref:       deleteHref,
			Number:           s.Number,
			Status:           s.Status,
			StatusColor:      invoiceStatusColor(s.Status),
			IsOverdue:        isOverdue,
			OverdueText:      overdueText,
			Customer:         transactingPartyLabel(app, ctx, s.TransactingPartyID),
			Date:             s.Datetime.In(usersLib.Location(app, ctx)).Format("2006-01-02"),
			DeliveryDate:     delivDate,
			References:       financecommon.FormatReferences(s.References),
			PaymentReference: s.PaymentReference,
			BankAccount:      s.BankAccount,
			Remarks:          s.Remarks,
			Total:            s.Total.FormatFixed(2),
			Extra:            extraCells[s.ID],
		})
	}
	if storageKey == "" {
		storageKey = "finance-invoices-" + tab
	}
	return fragments.HubView{
		Title:                title,
		StorageKey:           storageKey,
		CreateHref:           createHref,
		CreateLabel:          createLabel,
		ExportHref:           exportHref,
		Action:               action,
		Query:                q,
		Sort:                 strings.TrimSpace(vals.Get("sort")),
		Schema:               invoiceSearchSchema(app, tab),
		Error:                searchErr,
		EmptyText:            emptyText,
		DefaultColumns:       webcomponents.DefaultColumns(hubSpecs),
		Columns:              cols,
		Enabled:              enabledCols,
		Rows:                 rows,
		ExtraColumns:         extraColumns,
		Page:                 page,
		Pages:                pages,
		PageSize:             pageSize,
		PrevHref:             prevHref,
		NextHref:             nextHref,
		SortNumber:           financecommon.BuildSortHeader(action, vals, "Number", "number", sortKey, sortDir),
		SortStatus:           financecommon.BuildSortHeader(action, vals, "Status", "status", sortKey, sortDir),
		ShowOverdue:          kind == KindPosted,
		SortOverdue:          financecommon.BuildSortHeader(action, vals, "Is Overdue", "is_overdue", sortKey, sortDir),
		SortTransactingParty: financecommon.BuildSortHeader(action, vals, "Transacting party", "transacting_party", sortKey, sortDir),
		SortDate:             financecommon.BuildSortHeader(action, vals, "Date", "date", sortKey, sortDir),
		SortDeliveryDate:     financecommon.BuildSortHeader(action, vals, "Delivery Date", "delivery_date", sortKey, sortDir),
		SortReferences:       financecommon.BuildSortHeader(action, vals, "References", "references", sortKey, sortDir),
		SortPaymentReference: financecommon.BuildSortHeader(action, vals, "Payment Ref", "payment_reference", sortKey, sortDir),
		SortBankAccount:      financecommon.BuildSortHeader(action, vals, "Bank Account", "bank_account", sortKey, sortDir),
		SortRemarks:          financecommon.BuildSortHeader(action, vals, "Remarks", "remarks", sortKey, sortDir),
		SortTotal:            financecommon.BuildSortHeader(action, vals, "Total", "total", sortKey, sortDir),
	}, nil
}

func postedExportXLSX(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedExportXLSX pool", err)
		return
	}
	data, err := buildPostedInvoicesXLSX(r.Context(), app, pool)
	if err != nil {
		internalError(w, "postedExportXLSX build", err)
		return
	}
	filename := fmt.Sprintf("posted_invoices_%s.xlsx", time.Now().UTC().Format("20060102_150405"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write(data)
}

func transactingPartyLabel(app *core.App, ctx context.Context, cid int64) string {
	if cid <= 0 {
		return ""
	}
	if fn, ok := app.GetItem[customer.TransactingPartyDisplayNameFunc]("transacting_party", "services", "display_name"); ok && fn != nil {
		if name := fn(ctx, cid); name != "" {
			return name
		}
	}
	return fmt.Sprintf("Transacting party #%d", cid)
}

func bankAccountDisplay(ctx context.Context, app *core.App, id int64) string {
	if id <= 0 {
		return ""
	}
	pool, err := poolFromBus(app)
	if err != nil {
		return ""
	}
	return financecommon.BankAccountLabel(ctx, pool, id)
}

func defaultInvoiceBankAccount(ctx context.Context, app *core.App) (string, string) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", ""
	}
	var id *int64
	if err := pool.QueryRow(ctx, `
		SELECT c.bank_account_id
		FROM finance_invoices.invoice_preferences p
		JOIN companies.companies c ON c.id = p.company_id
		WHERE p.id = 1`).Scan(&id); err != nil || id == nil || *id <= 0 {
		return "", ""
	}
	return strconv.FormatInt(*id, 10), financecommon.BankAccountLabel(ctx, pool, *id)
}

func defaultInvoiceReferences(ctx context.Context, app *core.App) string {
	pool, err := poolFromBus(app)
	if err != nil {
		return "[]"
	}
	var refs [][2]string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(default_references, '[]'::jsonb) FROM finance_invoices.invoice_preferences WHERE id = 1`).Scan(&refs); err != nil {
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

const defaultPaymentTermJSON = `[{"date_kind":"relative","due_days":"15","amount_kind":"percentage","amount_percentage":"100"}]`

func invoiceStatusOptions(selected string) []fragments.StatusOption {
	selected = normalizeInvoiceStatus(selected)
	defs := invoiceStatusesForKind(KindDraft)
	opts := make([]fragments.StatusOption, 0, len(defs))
	for _, s := range defs {
		opts = append(opts, fragments.StatusOption{
			Value:    s.Value,
			Label:    s.Value,
			Selected: s.Value == selected,
		})
	}
	return opts
}

func draftCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	baID, baDisp := defaultInvoiceBankAccount(r.Context(), app)
	renderPage(app, w, r, fragments.Page{
		Title:   "New Draft Invoice",
		Sidebar: invoiceSidebar(app, "", 0),
		Modal:   true,
		Main: fragments.InvoiceForm(fragments.InvoiceFormView{
			Title:                  "New Draft Invoice",
			Action:                 webcomponents.WithFor(routePath(app, nameDraftCreateSub), r),
			Submit:                 "Create Draft",
			Cancel:                 routePath(app, nameDraftsList),
			TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
			BankAccountID:          baID,
			BankAccountDisplay:     baDisp,
			Status:                 StatusNotSent,
			Statuses:               invoiceStatusOptions(StatusNotSent),
			ReferencesJSON:         defaultInvoiceReferences(r.Context(), app),
			PaymentTermJSON:        defaultPaymentTermJSON,
			Datetime:               financecommon.FormatDatetimeLocal(time.Now(), usersLib.Location(app, r.Context())),
			LinesJSON:              "[]",
			Addons:                 renderFormAddons(r.Context(), app, 0),
		}),
	})
}

func draftCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	handleDocCreate(app, w, r, "draft")
}

func quotationCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	baID, baDisp := defaultInvoiceBankAccount(r.Context(), app)
	renderPage(app, w, r, fragments.Page{
		Title:   "New Quotation",
		Sidebar: invoiceSidebar(app, "", 0),
		Modal:   true,
		Main: fragments.InvoiceForm(fragments.InvoiceFormView{
			Title:                  "New Quotation",
			Action:                 webcomponents.WithFor(routePath(app, nameQuotationCreateSub), r),
			Submit:                 "Create Quotation",
			Cancel:                 routePath(app, nameQuotationsList),
			TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
			BankAccountID:          baID,
			BankAccountDisplay:     baDisp,
			Status:                 StatusNotSent,
			Statuses:               invoiceStatusOptions(StatusNotSent),
			ReferencesJSON:         defaultInvoiceReferences(r.Context(), app),
			PaymentTermJSON:        defaultPaymentTermJSON,
			Datetime:               financecommon.FormatDatetimeLocal(time.Now(), usersLib.Location(app, r.Context())),
			LinesJSON:              "[]",
		}),
	})
}

func quotationCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	handleDocCreate(app, w, r, "quotation")
}

func handleDocCreate(app *core.App, w http.ResponseWriter, r *http.Request, kind string) {
	_ = financecommon.ParseRequestForm(r)
	cid := parsePositiveInt64(r.FormValue("transacting_party_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	delivStr := strings.TrimSpace(r.FormValue("delivery_date"))
	paymentTermRaw := strings.TrimSpace(r.FormValue("payment_term"))
	if paymentTermRaw == "" {
		paymentTermRaw = "[]"
	}
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	action := webcomponents.WithFor(routePath(app, nameDraftCreateSub), r)
	cancel := routePath(app, nameDraftsList)
	title := "New Draft Invoice"
	submitLabel := "Create Draft"
	if kind == "quotation" {
		action = webcomponents.WithFor(routePath(app, nameQuotationCreateSub), r)
		cancel = routePath(app, nameQuotationsList)
		title = "New Quotation"
		submitLabel = "Create Quotation"
	}
	// Form addons extend draft invoices only.
	var addonSections []templ.Component
	var saveHook docTxHook
	if kind == "draft" {
		addonSections = renderFormAddons(r.Context(), app, 0)
		saveHook = formAddonSaveHook(app, r.Form)
	}
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   title,
			Sidebar: invoiceSidebar(app, "", 0),
			Main: fragments.InvoiceForm(fragments.InvoiceFormView{
				Title:                   title,
				Action:                  action,
				Submit:                  submitLabel,
				Cancel:                  cancel,
				Error:                   msg,
				TransactingPartyID:      r.FormValue("transacting_party_id"),
				TransactingPartyDisplay: transactingPartyLabel(app, r.Context(), cid),
				TransactingPartyPicker:  "/dashboard/transacting-parties/pick?for=transacting_party",
				BankAccountID:           r.FormValue("bank_account_id"),
				BankAccountDisplay:      bankAccountDisplay(r.Context(), app, parsePositiveInt64(r.FormValue("bank_account_id"))),
				Number:                  r.FormValue("number"),
				Status:                  normalizeInvoiceStatus(r.FormValue("status")),
				Statuses:                invoiceStatusOptions(r.FormValue("status")),
				ReferencesJSON:          r.FormValue("references"),
				Datetime:                dtStr,
				DeliveryDate:            delivStr,
				Remarks:                 r.FormValue("remarks"),
				PaymentTermJSON:         paymentTermRaw,
				LinesJSON:               linesRaw,
				Addons:                  addonSections,
			}),
		})
	}
	if cid <= 0 {
		renderErr("Customer is required.")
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
		renderErr("At least one valid line JSON is required.")
		return
	}
	refs, err := financecommon.ParseReferencesJSON(r.FormValue("references"))
	if err != nil {
		renderErr("References must be valid JSON.")
		return
	}
	paymentTerm, err := parsePaymentTermJSON(paymentTermRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "handleDocCreate pool", err)
		return
	}
	baID := parsePositiveInt64(r.FormValue("bank_account_id"))
	id, err := createInvoiceDocTx(r.Context(), app, pool, kind, InvoiceInput{
		TransactingPartyID: cid,
		BankAccountID:      optInt64Ptr(baID),
		Datetime:           dt,
		DeliveryDate:       delivDate,
		Number:             r.FormValue("number"),
		Status:             normalizeInvoiceStatus(r.FormValue("status")),
		References:         refs,
		Remarks:            r.FormValue("remarks"),
		Lines:              lines,
		PaymentTerm:        paymentTerm,
	}, saveHook)
	if err != nil {
		renderErr(err.Error())
		return
	}
	dest := routePath(app, nameDraftDetail, "id", strconv.FormatInt(id, 10))
	table := "finance_invoices.draft_invoices"
	if kind == "quotation" {
		dest = routePath(app, nameQuotationDetail, "id", strconv.FormatInt(id, 10))
		table = "finance_invoices.quotation_invoices"
	}
	webcomponents.FinishFkeyOrRedirect(w, r, strconv.FormatInt(id, 10), financecommon.DocLabel(r.Context(), pool, table, id), dest, nil)
}

func buildDetailView(r *http.Request, app *core.App, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, kind DetailKind, id int64,
) (fragments.DetailView, error) {
	var headerSQL, linesSQL, lineTaxTable, headerTaxTable, headerTaxCol string
	switch kind {
	case KindQuotation:
		headerSQL = `SELECT COALESCE(q.number, '#' || q.id::text), q.status::text, COALESCE(q."references", '[]'::jsonb), COALESCE(q.payment_reference, ''), q.bank_account_id, COALESCE(q.remarks, ''), q.transacting_party_id, q.datetime, q.delivery_date, NULL::date, q.quotation_payment_term_id, 0::bigint, 0::bigint FROM finance_invoices.quotation_invoices q WHERE q.id = $1`
		linesSQL = `SELECT id, product_name, hsn_code, COALESCE(remarks, ''), quantity, qty_unit, rate, pre_tax_amount FROM finance_invoices.quotation_invoice_lines WHERE quotation_invoice_id = $1 ORDER BY id`
		lineTaxTable = "finance_invoices.quotation_invoice_line_taxes"
		headerTaxTable = "finance_invoices.quotation_invoice_taxes"
		headerTaxCol = "quotation_invoice_id"
	case KindPosted:
		headerSQL = `SELECT p.number, p.status::text, COALESCE(p."references", '[]'::jsonb), COALESCE(p.payment_reference, ''), p.bank_account_id, COALESCE(p.remarks, ''), p.transacting_party_id, p.datetime, p.delivery_date, (SELECT MAX(ptl.due_date) FROM finance_invoices.posted_payment_term_lines ptl WHERE ptl.posted_payment_term_id = p.posted_payment_term_id), p.posted_payment_term_id, p.journal_entry_id, 0::bigint FROM finance_invoices.posted_invoices p WHERE p.id = $1`
		linesSQL = `SELECT id, product_name, hsn_code, COALESCE(remarks, ''), quantity, qty_unit, rate, pre_tax_amount FROM finance_invoices.posted_invoice_lines WHERE posted_invoice_id = $1 ORDER BY id`
		lineTaxTable = "finance_invoices.posted_invoice_line_taxes"
		headerTaxTable = "finance_invoices.posted_invoice_taxes"
		headerTaxCol = "posted_invoice_id"
	case KindCancelled:
		headerSQL = `SELECT c.number, c.status::text, COALESCE(c."references", '[]'::jsonb), COALESCE(c.payment_reference, ''), c.bank_account_id, COALESCE(c.remarks, ''), c.transacting_party_id, c.datetime, c.delivery_date, NULL::date, c.posted_payment_term_id, 0::bigint, c.credit_note_id FROM finance_invoices.cancelled_invoices c WHERE c.id = $1`
		linesSQL = `SELECT id, product_name, hsn_code, COALESCE(remarks, ''), quantity, qty_unit, rate, pre_tax_amount FROM finance_invoices.cancelled_invoice_lines WHERE cancelled_invoice_id = $1 ORDER BY id`
		lineTaxTable = "finance_invoices.cancelled_invoice_line_taxes"
		headerTaxTable = "finance_invoices.cancelled_invoice_taxes"
		headerTaxCol = "cancelled_invoice_id"
	default:
		headerSQL = `SELECT COALESCE(d.number, '#' || d.id::text), d.status::text, COALESCE(d."references", '[]'::jsonb), COALESCE(d.payment_reference, ''), d.bank_account_id, COALESCE(d.remarks, ''), d.transacting_party_id, d.datetime, d.delivery_date, NULL::date, d.draft_payment_term_id, 0::bigint, 0::bigint FROM finance_invoices.draft_invoices d WHERE d.id = $1`
		linesSQL = `SELECT id, product_name, hsn_code, COALESCE(remarks, ''), quantity, qty_unit, rate, pre_tax_amount FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = $1 ORDER BY id`
		lineTaxTable = "finance_invoices.draft_invoice_line_taxes"
		headerTaxTable = "finance_invoices.draft_invoice_taxes"
		headerTaxCol = "draft_invoice_id"
	}

	var num, status, payRef, rem string
	var refs [][2]string
	var bankAcctID, termID *int64
	var cid, jeID, cnID int64
	var dt time.Time
	var delivDate, termDueDate *time.Time
	if err := pool.QueryRow(r.Context(), headerSQL, id).Scan(&num, &status, &refs, &payRef, &bankAcctID, &rem, &cid, &dt, &delivDate, &termDueDate, &termID, &jeID, &cnID); err != nil {
		return fragments.DetailView{}, err
	}

	rows, err := pool.Query(r.Context(), linesSQL, id)
	if err != nil {
		return fragments.DetailView{}, err
	}
	defer rows.Close()
	var lineIDs []int64
	var lineRows []fragments.DetailLineRow
	total := formula.Zero
	linePreTaxes := make([]formula.Decimal, 0, 8)
	for rows.Next() {
		var lid int64
		var hsn *int64
		var prod, lrem string
		var qtyUnit string
		var qty, rate, pre formula.Decimal
		if err := rows.Scan(&lid, &prod, &hsn, &lrem, &qty, &qtyUnit, &rate, &pre); err != nil {
			return fragments.DetailView{}, err
		}
		hsnStr := ""
		if hsn != nil {
			hsnStr = strconv.FormatInt(*hsn, 10)
		}
		total = total.Add(pre)
		linePreTaxes = append(linePreTaxes, pre)
		lineIDs = append(lineIDs, lid)
		lineRows = append(lineRows, fragments.DetailLineRow{
			Product: prod,
			HSN:     hsnStr,
			Remarks: lrem,
			Qty:     qtyLabel(qty.String(), qtyUnit),
			Rate:    rate.FormatFixed(2),
			PreTax:  pre.FormatFixed(2),
			Tax:     formula.Zero.FormatFixed(2),
			PostTax: pre.FormatFixed(2),
		})
	}
	if err := rows.Err(); err != nil {
		return fragments.DetailView{}, err
	}
	rows.Close()

	taxTotal := formula.Zero
	if len(lineIDs) > 0 {
		lineCol := strings.TrimSuffix(lineTaxTable, "_taxes") + "_id"
		lineCol = lineCol[strings.Index(lineCol, ".")+1:]
		if ltRows, err := pool.Query(r.Context(), fmt.Sprintf(`
			SELECT lt.%s, t.name, t.percentage, t.tax_type::text
			FROM %s lt
			JOIN finance_taxes.taxes t ON t.id = lt.tax_id
			WHERE lt.%s = ANY($1)
			ORDER BY t.id`, lineCol, lineTaxTable, lineCol), lineIDs); err == nil {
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
					taxTotal = taxTotal.Add(amt)
				}
			}
			for i, lid := range lineIDs {
				lineRows[i].Taxes = strings.Join(byLine[lid], ", ")
				tax := lineTaxByID[lid]
				lineRows[i].Tax = tax.FormatFixed(2)
				lineRows[i].PostTax = linePreTaxes[i].Add(tax).FormatFixed(2)
			}
		}
	}

	var taxNames []string
	if htRows, err := pool.Query(r.Context(), fmt.Sprintf(`
		SELECT t.name, t.percentage, t.tax_type::text
		FROM %s ht
		JOIN finance_taxes.taxes t ON t.id = ht.tax_id
		WHERE ht.%s = $1
		ORDER BY t.id`, headerTaxTable, headerTaxCol), id); err == nil {
		defer htRows.Close()
		for htRows.Next() {
			var tname, ttype string
			var tpct formula.Decimal
			if htRows.Scan(&tname, &tpct, &ttype) == nil {
				taxNames = append(taxNames, tname)
				taxTotal = taxTotal.Add(financecommon.TaxAmount(total, tpct, ttype))
			}
		}
	}
	grandTotal := total.Add(taxTotal)

	delivStr := ""
	if delivDate != nil {
		delivStr = delivDate.Format("2006-01-02")
	}
	lineCols, lineEnabled, _ := webcomponents.ParseColumns(r.URL.Query().Get("columns"), invoiceLineColSpecs)
	idStr := strconv.FormatInt(id, 10)
	var bankAcct, bankAcctHref string
	if bankAcctID != nil && *bankAcctID > 0 {
		bankAcct = financecommon.BankAccountLabel(r.Context(), pool, *bankAcctID)
		bankAcctHref = fmt.Sprintf("/dashboard/bank-accounts/%d", *bankAcctID)
	}
	v := fragments.DetailView{
		Title:                num,
		Number:               num,
		Status:               status,
		StatusColor:          invoiceStatusColor(status),
		StatusActions:        invoiceStatusActions(app, kind, idStr, status),
		Customer:             transactingPartyLabel(app, r.Context(), cid),
		TransactingPartyHref: fmt.Sprintf("/dashboard/finance/transacting-parties/%d", cid),
		Date:                 dt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04"),
		DeliveryDate:         delivStr,
		References:           refs,
		PaymentReference:     payRef,
		BankAccount:          bankAcct,
		BankAccountHref:      bankAcctHref,
		Remarks:              rem,
		TaxLabels:            strings.Join(taxNames, ", "),
		Total:                grandTotal.FormatFixed(2),
		LineColumns:          lineCols,
		LineEnabled:          lineEnabled,
		Lines:                lineRows,
		PaymentTermLines:     loadDetailPaymentTermLines(r.Context(), pool, kind, termID, dt),
	}
	switch kind {
	case KindQuotation:
		v.Title = "Quotation " + num
		v.PDFHref = routePath(app, nameQuotationPDFModal, "id", idStr)
		v.EditHref = routePath(app, nameQuotationEdit, "id", idStr)
		v.CreateDraftHref = routePath(app, nameQuotationToDraft, "id", idStr)
		v.DeleteHref = routePath(app, nameQuotationDelete, "id", idStr)
	case KindPosted:
		v.Title = "Posted invoice " + num
		v.PDFHref = routePath(app, namePostedPDFModal, "id", idStr)
		v.IsOverdue, v.OverdueText = computeOverdue(termDueDate, status, time.Now(), usersLib.Location(app, r.Context()))
		v.NewDraftHref = routePath(app, namePostedNewDraft, "id", idStr)
		v.ResetDraftHref = routePath(app, namePostedResetDraft, "id", idStr)
		v.CancelHref = routePath(app, namePostedCancel, "id", idStr)
		v.EntryHref = fmt.Sprintf("/dashboard/finance/journal-entries/%d", jeID)
		v.EntryID = strconv.FormatInt(jeID, 10)
		if paidAmounts, paidSum, paErr := loadInvoicePaidAmounts(r.Context(), pool, id); paErr == nil && len(paidAmounts) > 0 {
			loc := usersLib.Location(app, r.Context())
			v.PaidAmount = paidSum.FormatFixed(2)
			v.RemainingBalance = grandTotal.Sub(paidSum).FormatFixed(2)
			for _, rec := range paidAmounts {
				payNum := rec.PaymentNo
				if payNum == "" {
					payNum = "#" + strconv.FormatInt(rec.PaymentID, 10)
				}
				payHref := financecommon.RoutePath(app, "finance_payments", "detail", "id", strconv.FormatInt(rec.PaymentID, 10))
				if payHref == "" {
					payHref = fmt.Sprintf("/dashboard/finance-payments/payments/%d", rec.PaymentID)
				}
				v.PaidAmounts = append(v.PaidAmounts, fragments.DetailPaidAmountRow{
					Amount:        rec.Amount.FormatFixed(2),
					PaymentNumber: payNum,
					PaymentHref:   payHref,
					CreatedAt:     rec.CreatedAt.In(loc).Format("2006-01-02 15:04"),
				})
			}
		}
	case KindCancelled:
		v.Title = "Cancelled invoice " + num
		v.PDFHref = routePath(app, nameCancelledPDFModal, "id", idStr)
		v.NewDraftHref = routePath(app, nameCancelledNewDraft, "id", idStr)
		v.CreditHref = fmt.Sprintf("/dashboard/finance-credit-notes/c/%d", cnID)
		v.CreditID = strconv.FormatInt(cnID, 10)
	default:
		v.Title = "Draft invoice " + num
		v.PDFHref = routePath(app, nameDraftPDFModal, "id", idStr)
		v.DuplicateAction = routePath(app, nameDraftDuplicate, "id", idStr)
		v.EditHref = routePath(app, nameDraftEdit, "id", idStr)
		v.PostHref = routePath(app, nameDraftPost, "id", idStr)
		v.DeleteHref = routePath(app, nameDraftDelete, "id", idStr)
	}
	return v, nil
}

func loadDetailPaymentTermLines(ctx context.Context, pool financecommon.DBQuerier, kind DetailKind, termID *int64, anchor time.Time) []fragments.DetailPaymentTermLine {
	if termID == nil || *termID <= 0 {
		return nil
	}
	tab := "drafts"
	switch kind {
	case KindQuotation:
		tab = "quotations"
	case KindPosted:
		tab = "posted"
	case KindCancelled:
		tab = "cancelled"
	}
	termTable, termColumn := invoicePaymentTermTable(tab)
	term := financecommon.LoadPaymentTerm(ctx, pool, financecommon.PaymentTermQuery{
		Table:     termTable,
		Column:    termColumn,
		TermID:    termID,
		Anchor:    anchor,
		MinorUnit: 2,
		Concrete:  kind == KindPosted || kind == KindCancelled,
	})
	if len(term.Lines) == 0 {
		return nil
	}
	out := make([]fragments.DetailPaymentTermLine, 0, len(term.Lines))
	for _, l := range term.Lines {
		out = append(out, fragments.DetailPaymentTermLine{
			DueDate: l.DueDateDisplay,
			Amount:  l.Amount,
		})
	}
	return out
}

func draftDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	v, err := buildDetailView(r, app, pool, KindDraft, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "draftDetailPage query", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   v.Number,
		Crumbs:  invoiceSectionCrumbs(app, KindDraft, id, v.Number, ""),
		Sidebar: invoiceSidebarNumbered(app, KindDraft, id, v.Number),
		Main:    fragments.DetailPage(v),
	})
}

func quotationDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "quotationDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	v, err := buildDetailView(r, app, pool, KindQuotation, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "quotationDetailPage query", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   v.Number,
		Crumbs:  invoiceSectionCrumbs(app, KindQuotation, id, v.Number, ""),
		Sidebar: invoiceSidebarNumbered(app, KindQuotation, id, v.Number),
		Main:    fragments.DetailPage(v),
	})
}

// loadInvoiceEditLines reads a draft or quotation's lines, including each line's taxes, for the
// line editor. kind is "quotation" or "draft".
func loadInvoiceEditLines(ctx context.Context, pool interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, kind string, docID int64,
) ([]LineInput, error) {
	lineTable, lineFK, lineTaxTable, lineTaxFK :=
		"finance_invoices.draft_invoice_lines", "draft_invoice_id",
		"finance_invoices.draft_invoice_line_taxes", "draft_invoice_line_id"
	if kind == "quotation" {
		lineTable, lineFK, lineTaxTable, lineTaxFK =
			"finance_invoices.quotation_invoice_lines", "quotation_invoice_id",
			"finance_invoices.quotation_invoice_line_taxes", "quotation_invoice_line_id"
	}
	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT l.id, COALESCE(l.product_id, 0), COALESCE(NULLIF(p.name, ''), l.product_name, ''), COALESCE(l.product_name, ''), l.hsn_code, l.rate, l.quantity, l.qty_kind, l.qty_unit, l.variable_values, COALESCE(NULLIF(p.variables, ''), l.variable_types, '{}'), COALESCE(NULLIF(p.sales_price_formula, ''), l.sales_price_formula, ''), COALESCE(l.remarks, '')
		FROM %s l
		LEFT JOIN finance_products.products p ON p.id = l.product_id
		WHERE l.%s = $1 ORDER BY l.id`, lineTable, lineFK), docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []LineInput
	var lineIDs []int64
	for rows.Next() {
		var id int64
		var l LineInput
		if err := rows.Scan(&id, &l.ProductID, &l.ProductDisplay, &l.ProductName, &l.HSNCode, &l.Rate, &l.Quantity, &l.QtyKind, &l.QtyUnit, &l.VariableValues, &l.VariableTypes, &l.SalesPriceFormula, &l.Remarks); err != nil {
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
	taxRows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT lt.%s, t.id, t.name, t.percentage, t.tax_type::text
		FROM %s lt
		JOIN finance_taxes.taxes t ON t.id = lt.tax_id
		WHERE lt.%s = ANY($1)
		ORDER BY t.id`, lineTaxFK, lineTaxTable, lineTaxFK), lineIDs)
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
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	var num, status, rem string
	var refs [][2]string
	var cid int64
	var bankAcctID *int64
	var dt time.Time
	var delivDate *time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(number, ''), status::text, COALESCE("references", '[]'::jsonb), COALESCE(remarks, ''), transacting_party_id, bank_account_id, datetime, delivery_date
		FROM finance_invoices.draft_invoices WHERE id = $1`, id).Scan(&num, &status, &refs, &rem, &cid, &bankAcctID, &dt, &delivDate)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "draftEditForm query", err)
		return
	}
	lines, err := loadInvoiceEditLines(r.Context(), pool, "draft", id)
	if err != nil {
		internalError(w, "draftEditForm lines", err)
		return
	}
	paymentTermJSON, err := loadUnpostedPaymentTermJSON(r.Context(), pool, "draft", id)
	if err != nil {
		internalError(w, "draftEditForm payment_term", err)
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
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Draft Invoice",
		Sidebar: invoiceSidebarNumbered(app, KindDraft, id, num),
		Modal:   true,
		Main: fragments.InvoiceForm(fragments.InvoiceFormView{
			Title:                   "Edit Draft Invoice",
			Action:                  routePath(app, nameDraftEditSub, "id", idStr),
			Submit:                  "Save",
			DeleteHref:              routePath(app, nameDraftDelete, "id", idStr),
			TransactingPartyID:      strconv.FormatInt(cid, 10),
			TransactingPartyDisplay: transactingPartyLabel(app, r.Context(), cid),
			TransactingPartyPicker:  "/dashboard/transacting-parties/pick?for=transacting_party",
			BankAccountID:           baIDStr,
			BankAccountDisplay:      baDisp,
			Number:                  num,
			Status:                  status,
			Statuses:                invoiceStatusOptions(status),
			ReferencesJSON:          financecommon.MarshalReferencesJSON(refs),
			Datetime:                financecommon.FormatDatetimeLocal(dt, usersLib.Location(app, r.Context())),
			DeliveryDate:            financecommon.FormatOptionalDate(delivDate),
			Remarks:                 rem,
			PaymentTermJSON:         paymentTermJSON,
			LinesJSON:               string(lb),
			Addons:                  renderFormAddons(r.Context(), app, id),
		}),
	})
}

func draftEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	_ = financecommon.ParseRequestForm(r)
	cid := parsePositiveInt64(r.FormValue("transacting_party_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	delivStr := strings.TrimSpace(r.FormValue("delivery_date"))
	paymentTermRaw := strings.TrimSpace(r.FormValue("payment_term"))
	if paymentTermRaw == "" {
		paymentTermRaw = "[]"
	}
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Draft Invoice",
			Sidebar: invoiceSidebarNumbered(app, KindDraft, id, r.FormValue("number")),
			Main: fragments.InvoiceForm(fragments.InvoiceFormView{
				Title:                   "Edit Draft Invoice",
				Action:                  routePath(app, nameDraftEditSub, "id", idStr),
				Submit:                  "Save",
				DeleteHref:              routePath(app, nameDraftDelete, "id", idStr),
				Error:                   msg,
				TransactingPartyID:      r.FormValue("transacting_party_id"),
				TransactingPartyDisplay: transactingPartyLabel(app, r.Context(), cid),
				TransactingPartyPicker:  "/dashboard/transacting-parties/pick?for=transacting_party",
				BankAccountID:           r.FormValue("bank_account_id"),
				BankAccountDisplay:      bankAccountDisplay(r.Context(), app, parsePositiveInt64(r.FormValue("bank_account_id"))),
				Number:                  r.FormValue("number"),
				Status:                  normalizeInvoiceStatus(r.FormValue("status")),
				Statuses:                invoiceStatusOptions(r.FormValue("status")),
				ReferencesJSON:          r.FormValue("references"),
				Datetime:                dtStr,
				DeliveryDate:            delivStr,
				Remarks:                 r.FormValue("remarks"),
				PaymentTermJSON:         paymentTermRaw,
				LinesJSON:               linesRaw,
				Addons:                  renderFormAddons(r.Context(), app, id),
			}),
		})
	}
	if cid <= 0 {
		renderErr("Customer is required.")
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
		renderErr("At least one valid line JSON is required.")
		return
	}
	refs, err := financecommon.ParseReferencesJSON(r.FormValue("references"))
	if err != nil {
		renderErr("References must be valid JSON.")
		return
	}
	paymentTerm, err := parsePaymentTermJSON(paymentTermRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftEditSubmit pool", err)
		return
	}
	if err := updateInvoiceDocTx(r.Context(), app, pool, "draft", id, InvoiceInput{
		TransactingPartyID: cid,
		BankAccountID:      optInt64Ptr(parsePositiveInt64(r.FormValue("bank_account_id"))),
		Datetime:           dt,
		DeliveryDate:       delivDate,
		Number:             r.FormValue("number"),
		Status:             normalizeInvoiceStatus(r.FormValue("status")),
		References:         refs,
		Remarks:            r.FormValue("remarks"),
		Lines:              lines,
		PaymentTerm:        paymentTerm,
	}, formAddonSaveHook(app, r.Form)); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameDraftDetail, "id", idStr), http.StatusSeeOther)
}

func draftDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Draft Invoice",
		Sidebar: invoiceSidebar(app, KindDraft, parsePositiveInt64(idStr)),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Delete Draft Invoice",
			Message: "Delete this draft invoice?",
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
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	if err := deleteDraftInvoice(r.Context(), pool, id); err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Draft Invoice",
			Sidebar: invoiceSidebar(app, KindDraft, id),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Delete Draft Invoice",
				Message: "Delete this draft invoice?",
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
	jid, jDisp, dt, linesJSON, err := previewDraftInvoicePost(r.Context(), app, pool, id)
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
		Title:   "Post Invoice",
		Sidebar: invoiceSidebar(app, KindDraft, id),
		Modal:   true,
		Main: fragments.PostForm(fragments.PostFormView{
			Title:          "Post Invoice",
			Action:         routePath(app, nameDraftPostSub, "id", idStr),
			Submit:         "Post Invoice",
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
			Title:   "Post Invoice",
			Sidebar: invoiceSidebar(app, KindDraft, id),
			Main: fragments.PostForm(fragments.PostFormView{
				Title:          "Post Invoice",
				Action:         routePath(app, nameDraftPostSub, "id", idStr),
				Submit:         "Post Invoice",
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
	postedID, err := postDraftInvoiceWithJE(r.Context(), app, pool, id, &postJEOverride{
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
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	v, err := buildDetailView(r, app, pool, KindPosted, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "postedDetailPage query", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   v.Number,
		Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, v.Number, ""),
		Sidebar: invoiceSidebarNumbered(app, KindPosted, id, v.Number),
		Main:    fragments.DetailPage(v),
	})
}

func postedCancelForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Cancel Invoice",
		Crumbs:  invoiceSectionCrumbs(app, KindPosted, parsePositiveInt64(idStr), "", "Cancel"),
		Sidebar: invoiceSidebar(app, KindPosted, parsePositiveInt64(idStr)),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:      "Cancel Invoice",
			Message:    "Cancel this posted invoice and issue a credit note?",
			Action:     routePath(app, namePostedCancelSub, "id", idStr),
			Submit:     "Cancel Invoice",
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
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	cancelledID, err := cancelPostedInvoice(r.Context(), app, pool, id, r.FormValue("reason"))
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Cancel Invoice",
			Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, "", "Cancel"),
			Sidebar: invoiceSidebar(app, KindPosted, id),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:      "Cancel Invoice",
				Message:    "Cancel this posted invoice?",
				Action:     routePath(app, namePostedCancelSub, "id", r.PathValue("id")),
				Submit:     "Cancel Invoice",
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
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	v, err := buildDetailView(r, app, pool, KindCancelled, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "cancelledDetailPage query", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   v.Number + " (Cancelled)",
		Crumbs:  invoiceSectionCrumbs(app, KindCancelled, id, v.Number, ""),
		Sidebar: invoiceSidebarNumbered(app, KindCancelled, id, v.Number),
		Main:    fragments.DetailPage(v),
	})
}

func bulkPDFs(app *core.App, w http.ResponseWriter, r *http.Request) {
	tab := r.URL.Query().Get("tab")
	if tab != "quotations" && tab != "posted" && tab != "cancelled" {
		tab = "drafts"
	}
	ids := parseIDList(r.URL.Query().Get("ids"))
	if len(ids) == 0 {
		http.Error(w, "ids is required", http.StatusBadRequest)
		return
	}
	docs := make([]fragments.PDFDoc, 0, len(ids))
	for _, id := range ids {
		source, num, assets, err := buildInvoicePDFSource(r, app, tab, id)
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
	kind := KindDraft
	switch tab {
	case "quotations":
		kind = KindQuotation
	case "posted":
		kind = KindPosted
	case "cancelled":
		kind = KindCancelled
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Invoice PDFs",
		Sidebar: invoiceSidebar(app, kind, 0),
		Main:    fragments.PDFBulk(docs),
	})
}

func buildInvoicePDFSource(r *http.Request, app *core.App, tab string, id int64) (string, string, string, error) {
	ctx := r.Context()
	pool, err := poolFromBus(app)
	if err != nil {
		return "", "", "", err
	}
	var tmplSrc string
	_ = pool.QueryRow(ctx, `SELECT COALESCE(invoice_pdf_template, '') FROM finance_invoices.invoice_preferences WHERE id = 1`).Scan(&tmplSrc)

	doc, err := loadInvoicePDF(ctx, app, pool, tab, id)
	if err != nil {
		return "", "", "", err
	}
	extras, err := pdfExtras(ctx, app, pool, tab, id)
	if err != nil {
		return "", "", "", err
	}
	source, assets, err := renderInvoicePDF(ctx, app, tmplSrc, doc, extras)
	return source, doc.Title, assets, err
}

func quotationEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "quotationEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	var num, status, rem string
	var refs [][2]string
	var cid int64
	var bankAcctID *int64
	var dt time.Time
	var delivDate *time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(number, ''), status::text, COALESCE("references", '[]'::jsonb), COALESCE(remarks, ''), transacting_party_id, bank_account_id, datetime, delivery_date
		FROM finance_invoices.quotation_invoices WHERE id = $1`, id).
		Scan(&num, &status, &refs, &rem, &cid, &bankAcctID, &dt, &delivDate)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "quotationEditForm query", err)
		return
	}
	lines, err := loadInvoiceEditLines(r.Context(), pool, "quotation", id)
	if err != nil {
		internalError(w, "quotationEditForm lines", err)
		return
	}
	paymentTermJSON, err := loadUnpostedPaymentTermJSON(r.Context(), pool, "quotation", id)
	if err != nil {
		internalError(w, "quotationEditForm payment_term", err)
		return
	}
	linesJSON, _ := json.Marshal(lines)
	var baIDStr, baDisp string
	if bankAcctID != nil && *bankAcctID > 0 {
		baIDStr = strconv.FormatInt(*bankAcctID, 10)
		baDisp = financecommon.BankAccountLabel(r.Context(), pool, *bankAcctID)
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Quotation",
		Sidebar: invoiceSidebarNumbered(app, KindQuotation, id, num),
		Modal:   true,
		Main: fragments.InvoiceForm(fragments.InvoiceFormView{
			Title:                   "Edit Quotation",
			Action:                  routePath(app, nameQuotationEditSub, "id", idStr),
			Submit:                  "Save",
			DeleteHref:              routePath(app, nameQuotationDelete, "id", idStr),
			TransactingPartyID:      strconv.FormatInt(cid, 10),
			TransactingPartyDisplay: transactingPartyLabel(app, r.Context(), cid),
			TransactingPartyPicker:  "/dashboard/transacting-parties/pick?for=transacting_party",
			BankAccountID:           baIDStr,
			BankAccountDisplay:      baDisp,
			Number:                  num,
			Status:                  status,
			Statuses:                invoiceStatusOptions(status),
			ReferencesJSON:          financecommon.MarshalReferencesJSON(refs),
			Datetime:                financecommon.FormatDatetimeLocal(dt, usersLib.Location(app, r.Context())),
			DeliveryDate:            financecommon.FormatOptionalDate(delivDate),
			Remarks:                 rem,
			PaymentTermJSON:         paymentTermJSON,
			LinesJSON:               string(linesJSON),
		}),
	})
}

func quotationEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	_ = financecommon.ParseRequestForm(r)
	cid := parsePositiveInt64(r.FormValue("transacting_party_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	delivStr := strings.TrimSpace(r.FormValue("delivery_date"))
	paymentTermRaw := strings.TrimSpace(r.FormValue("payment_term"))
	if paymentTermRaw == "" {
		paymentTermRaw = "[]"
	}
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Quotation",
			Sidebar: invoiceSidebarNumbered(app, KindQuotation, id, r.FormValue("number")),
			Main: fragments.InvoiceForm(fragments.InvoiceFormView{
				Title:                   "Edit Quotation",
				Action:                  routePath(app, nameQuotationEditSub, "id", idStr),
				Submit:                  "Save",
				DeleteHref:              routePath(app, nameQuotationDelete, "id", idStr),
				Error:                   msg,
				TransactingPartyID:      r.FormValue("transacting_party_id"),
				TransactingPartyDisplay: transactingPartyLabel(app, r.Context(), cid),
				TransactingPartyPicker:  "/dashboard/transacting-parties/pick?for=transacting_party",
				BankAccountID:           r.FormValue("bank_account_id"),
				BankAccountDisplay:      bankAccountDisplay(r.Context(), app, parsePositiveInt64(r.FormValue("bank_account_id"))),
				Number:                  r.FormValue("number"),
				Status:                  normalizeInvoiceStatus(r.FormValue("status")),
				Statuses:                invoiceStatusOptions(r.FormValue("status")),
				ReferencesJSON:          r.FormValue("references"),
				Datetime:                dtStr,
				DeliveryDate:            delivStr,
				Remarks:                 r.FormValue("remarks"),
				PaymentTermJSON:         paymentTermRaw,
				LinesJSON:               linesRaw,
			}),
		})
	}
	if cid <= 0 {
		renderErr("Customer is required.")
		return
	}
	dt, err := financecommon.ParseDatetime(dtStr, usersLib.Location(app, r.Context()))
	if err != nil {
		renderErr("Date & Time must be valid.")
		return
	}
	delivDate, err := financecommon.ParseOptionalDate(delivStr)
	if err != nil {
		renderErr("Delivery Date must be valid YYYY-MM-DD.")
		return
	}
	var lines []LineInput
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil || len(lines) == 0 {
		renderErr("At least one valid line is required.")
		return
	}
	refs, err := financecommon.ParseReferencesJSON(r.FormValue("references"))
	if err != nil {
		renderErr("References must be valid JSON.")
		return
	}
	paymentTerm, err := parsePaymentTermJSON(paymentTermRaw)
	if err != nil {
		renderErr(err.Error())
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "quotationEditSubmit pool", err)
		return
	}
	if err := updateInvoiceDoc(r.Context(), app, pool, "quotation", id, InvoiceInput{
		TransactingPartyID: cid,
		BankAccountID:      optInt64Ptr(parsePositiveInt64(r.FormValue("bank_account_id"))),
		Datetime:           dt,
		DeliveryDate:       delivDate,
		Number:             r.FormValue("number"),
		Status:             normalizeInvoiceStatus(r.FormValue("status")),
		References:         refs,
		Remarks:            r.FormValue("remarks"),
		Lines:              lines,
		PaymentTerm:        paymentTerm,
	}); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameQuotationDetail, "id", idStr), http.StatusSeeOther)
}

func quotationDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Quotation",
		Sidebar: invoiceSidebar(app, KindQuotation, parsePositiveInt64(idStr)),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Delete Quotation",
			Message: "Delete this quotation?",
			Action:  routePath(app, nameQuotationDeleteSub, "id", idStr),
			Submit:  "Delete",
			Cancel:  routePath(app, nameQuotationDetail, "id", idStr),
			Variant: "error",
		}),
	})
}

func quotationDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "quotationDeleteSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	if err := deleteQuotationInvoice(r.Context(), pool, id); err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Quotation",
			Sidebar: invoiceSidebar(app, KindQuotation, id),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Delete Quotation",
				Message: "Delete this quotation?",
				Action:  routePath(app, nameQuotationDeleteSub, "id", r.PathValue("id")),
				Submit:  "Delete",
				Cancel:  routePath(app, nameQuotationDetail, "id", r.PathValue("id")),
				Variant: "error",
				Error:   err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameQuotationsList), http.StatusSeeOther)
}

func quotationToDraftForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Create Draft Invoice",
		Sidebar: invoiceSidebar(app, KindQuotation, parsePositiveInt64(idStr)),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Create Draft Invoice",
			Message: "Create a draft invoice from this quotation?",
			Action:  routePath(app, nameQuotationToDraftSub, "id", idStr),
			Submit:  "Create Draft",
			Cancel:  routePath(app, nameQuotationDetail, "id", idStr),
			Variant: "primary",
		}),
	})
}

func quotationToDraftSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "quotationToDraftSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	draftID, err := createDraftFromQuotation(r.Context(), app, pool, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Create Draft Invoice",
			Sidebar: invoiceSidebar(app, KindQuotation, id),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Create Draft Invoice",
				Message: "Create a draft invoice from this quotation?",
				Action:  routePath(app, nameQuotationToDraftSub, "id", r.PathValue("id")),
				Submit:  "Create Draft",
				Cancel:  routePath(app, nameQuotationDetail, "id", r.PathValue("id")),
				Variant: "primary",
				Error:   err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameDraftDetail, "id", strconv.FormatInt(draftID, 10)), http.StatusSeeOther)
}

// newDraftFromIssuedForm renders the confirmation modal for creating a draft invoice from
// a posted or cancelled invoice.
func newDraftFromIssuedForm(app *core.App, w http.ResponseWriter, r *http.Request, kind DetailKind, submitName, detailName string) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "New Draft Invoice",
		Sidebar: invoiceSidebar(app, kind, parsePositiveInt64(idStr)),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "New Draft Invoice",
			Message: fmt.Sprintf("Create a new draft invoice from this %s invoice? The %s invoice is left unchanged.", kind, kind),
			Action:  routePath(app, submitName, "id", idStr),
			Submit:  "Create Draft",
			Cancel:  routePath(app, detailName, "id", idStr),
			Variant: "primary",
		}),
	})
}

func newDraftFromIssuedSubmit(app *core.App, w http.ResponseWriter, r *http.Request, kind DetailKind, submitName, detailName string) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "newDraftFromIssuedSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	draftID, err := createDraftFromIssued(r.Context(), app, pool, kind, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Draft Invoice",
			Sidebar: invoiceSidebar(app, kind, id),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "New Draft Invoice",
				Message: fmt.Sprintf("Create a new draft invoice from this %s invoice?", kind),
				Action:  routePath(app, submitName, "id", r.PathValue("id")),
				Submit:  "Create Draft",
				Cancel:  routePath(app, detailName, "id", r.PathValue("id")),
				Variant: "primary",
				Error:   err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameDraftDetail, "id", strconv.FormatInt(draftID, 10)), http.StatusSeeOther)
}

func postedNewDraftForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	newDraftFromIssuedForm(app, w, r, KindPosted, namePostedNewDraftSub, namePostedDetail)
}

func postedNewDraftSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	newDraftFromIssuedSubmit(app, w, r, KindPosted, namePostedNewDraftSub, namePostedDetail)
}

func cancelledNewDraftForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	newDraftFromIssuedForm(app, w, r, KindCancelled, nameCancelledNewDraftSub, nameCancelledDetail)
}

func cancelledNewDraftSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	newDraftFromIssuedSubmit(app, w, r, KindCancelled, nameCancelledNewDraftSub, nameCancelledDetail)
}

func draftDuplicateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftDuplicateSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	newID, err := duplicateUnpostedInvoice(r.Context(), pool, KindDraft, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "draftDuplicateSubmit", err)
		return
	}
	http.Redirect(w, r, routePath(app, nameDraftDetail, "id", strconv.FormatInt(newID, 10)), http.StatusSeeOther)
}

func paymentDisplayLabel(ctx context.Context, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, paymentID int64) string {
	if paymentID <= 0 {
		return ""
	}
	var num string
	var amt formula.Decimal
	if err := pool.QueryRow(ctx, `SELECT COALESCE(number, ''), amount FROM finance_payments.payments WHERE id = $1`, paymentID).Scan(&num, &amt); err != nil {
		return ""
	}
	if num == "" {
		num = "#" + strconv.FormatInt(paymentID, 10)
	}
	return fmt.Sprintf("%s (%s)", num, amt.FormatFixed(2))
}

func paymentPickerURL(app *core.App, forID string, partyID int64) string {
	base := financecommon.RoutePath(app, "finance_payments", "select")
	if base == "" {
		base = "/dashboard/finance-payments/payments/select"
	}
	q := url.Values{}
	q.Set("for", forID)
	if partyID > 0 {
		q.Set("transacting_party_id", strconv.FormatInt(partyID, 10))
	}
	return base + "?" + q.Encode()
}

func postedPartialPaidForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPartialPaidForm pool", err)
		return
	}
	idStr := r.PathValue("id")
	id := parsePositiveInt64(idStr)
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	var num string
	var partyID int64
	err = pool.QueryRow(r.Context(), `SELECT number, transacting_party_id FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num, &partyID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "postedPartialPaidForm query", err)
		return
	}
	total, err := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	if err != nil {
		internalError(w, "postedPartialPaidForm total", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Mark Partially Paid",
		Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, num, "Partially Paid"),
		Sidebar: invoiceSidebarNumbered(app, KindPosted, id, num),
		Modal:   true,
		Main: fragments.PartiallyPaidForm(fragments.PartiallyPaidFormView{
			Title:         "Mark Partially Paid",
			Action:        routePath(app, namePostedPartialPaidSub, "id", idStr),
			Cancel:        routePath(app, namePostedDetail, "id", idStr),
			InvoiceNumber: num,
			InvoiceTotal:  total.FormatFixed(2),
			PaymentPicker: paymentPickerURL(app, "partial_payment", partyID),
		}),
	})
}

func postedPartialPaidSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id := parsePositiveInt64(idStr)
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPartialPaidSubmit pool", err)
		return
	}
	_ = financecommon.ParseRequestForm(r)
	amtStr := strings.TrimSpace(r.FormValue("amount"))
	payIDStr := strings.TrimSpace(r.FormValue("payment_id"))
	payID := parsePositiveInt64(payIDStr)

	var num string
	var partyID int64
	if qErr := pool.QueryRow(r.Context(), `SELECT number, transacting_party_id FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num, &partyID); errors.Is(qErr, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if qErr != nil {
		internalError(w, "postedPartialPaidSubmit query", qErr)
		return
	}
	total, _ := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	renderErr := func(msg string) {
		payDisp := ""
		if payID > 0 {
			payDisp = paymentDisplayLabel(r.Context(), pool, payID)
		}
		renderFormError(app, w, r, fragments.Page{
			Title:   "Mark Partially Paid",
			Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, num, "Partially Paid"),
			Sidebar: invoiceSidebarNumbered(app, KindPosted, id, num),
			Main: fragments.PartiallyPaidForm(fragments.PartiallyPaidFormView{
				Title:          "Mark Partially Paid",
				Action:         routePath(app, namePostedPartialPaidSub, "id", idStr),
				Cancel:         routePath(app, namePostedDetail, "id", idStr),
				Error:          msg,
				InvoiceNumber:  num,
				InvoiceTotal:   total.FormatFixed(2),
				PaymentID:      payIDStr,
				PaymentDisplay: payDisp,
				PaymentPicker:  paymentPickerURL(app, "partial_payment", partyID),
				Amount:         amtStr,
			}),
		})
	}
	if payID <= 0 {
		renderErr("Payment is required.")
		return
	}
	amt, err := formula.ParseDecimal(amtStr)
	if err != nil || amt.Sign() <= 0 {
		renderErr("Paid amount must be a positive decimal.")
		return
	}
	if err := setPostedInvoicePartiallyPaid(r.Context(), pool, id, payID, amt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, namePostedDetail, "id", idStr), http.StatusSeeOther)
}

func postedPaymentsPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id := parsePositiveInt64(idStr)
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPaymentsPage pool", err)
		return
	}
	var num, status string
	if err := pool.QueryRow(r.Context(), `SELECT number, status::text FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num, &status); errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		internalError(w, "postedPaymentsPage query", err)
		return
	}
	total, err := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	if err != nil {
		internalError(w, "postedPaymentsPage total", err)
		return
	}
	paidAmounts, paidSum, err := loadInvoicePaidAmounts(r.Context(), pool, id)
	if err != nil {
		internalError(w, "postedPaymentsPage paid amounts", err)
		return
	}
	loc := usersLib.Location(app, r.Context())
	rows := make([]fragments.PostedPaymentRow, 0, len(paidAmounts))
	for _, rec := range paidAmounts {
		rowIDStr := strconv.FormatInt(rec.ID, 10)
		payNum := rec.PaymentNo
		if payNum == "" {
			payNum = "#" + strconv.FormatInt(rec.PaymentID, 10)
		}
		payHref := financecommon.RoutePath(app, "finance_payments", "detail", "id", strconv.FormatInt(rec.PaymentID, 10))
		if payHref == "" {
			payHref = fmt.Sprintf("/dashboard/finance-payments/payments/%d", rec.PaymentID)
		}
		rows = append(rows, fragments.PostedPaymentRow{
			ID:            rowIDStr,
			Amount:        rec.Amount.FormatFixed(2),
			PaymentNumber: payNum,
			PaymentHref:   payHref,
			CreatedAt:     rec.CreatedAt.In(loc).Format("2006-01-02 15:04"),
			EditHref:      routePath(app, namePostedPaymentEdit, "id", idStr, "paymentRowID", rowIDStr),
			DeleteHref:    routePath(app, namePostedPaymentDelete, "id", idStr, "paymentRowID", rowIDStr),
		})
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Payments — " + num,
		Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, num, "Payments"),
		Sidebar: invoiceSidebarPayments(app, id, num),
		Main: fragments.PostedPaymentsPage(fragments.PostedPaymentsView{
			Title:            "Payments for " + num,
			InvoiceNumber:    num,
			Status:           status,
			StatusColor:      invoiceStatusColor(status),
			Total:            total.FormatFixed(2),
			PaidAmount:       paidSum.FormatFixed(2),
			RemainingBalance: total.Sub(paidSum).FormatFixed(2),
			CreateHref:       routePath(app, namePostedPaymentCreate, "id", idStr),
			Rows:             rows,
		}),
	})
}

func postedPaymentCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id := parsePositiveInt64(idStr)
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPaymentCreateForm pool", err)
		return
	}
	var num string
	var partyID int64
	if err := pool.QueryRow(r.Context(), `SELECT number, transacting_party_id FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num, &partyID); errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		internalError(w, "postedPaymentCreateForm query", err)
		return
	}
	total, _ := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	renderPage(app, w, r, fragments.Page{
		Title:   "Add Payment",
		Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, num, "Add Payment"),
		Sidebar: invoiceSidebarPayments(app, id, num),
		Modal:   true,
		Main: fragments.PartiallyPaidForm(fragments.PartiallyPaidFormView{
			Title:         "Add Payment",
			Action:        routePath(app, namePostedPaymentCreateSub, "id", idStr),
			SubmitLabel:   "Add Payment",
			Cancel:        routePath(app, namePostedPayments, "id", idStr),
			InvoiceNumber: num,
			InvoiceTotal:  total.FormatFixed(2),
			PaymentPicker: paymentPickerURL(app, "partial_payment", partyID),
		}),
	})
}

func postedPaymentCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id := parsePositiveInt64(idStr)
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPaymentCreateSubmit pool", err)
		return
	}
	_ = financecommon.ParseRequestForm(r)
	amtStr := strings.TrimSpace(r.FormValue("amount"))
	payIDStr := strings.TrimSpace(r.FormValue("payment_id"))
	payID := parsePositiveInt64(payIDStr)

	var num string
	var partyID int64
	if qErr := pool.QueryRow(r.Context(), `SELECT number, transacting_party_id FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num, &partyID); errors.Is(qErr, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if qErr != nil {
		internalError(w, "postedPaymentCreateSubmit query", qErr)
		return
	}
	total, _ := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Add Payment",
			Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, num, "Add Payment"),
			Sidebar: invoiceSidebarPayments(app, id, num),
			Main: fragments.PartiallyPaidForm(fragments.PartiallyPaidFormView{
				Title:          "Add Payment",
				Action:         routePath(app, namePostedPaymentCreateSub, "id", idStr),
				SubmitLabel:    "Add Payment",
				Cancel:         routePath(app, namePostedPayments, "id", idStr),
				Error:          msg,
				InvoiceNumber:  num,
				InvoiceTotal:   total.FormatFixed(2),
				PaymentID:      payIDStr,
				PaymentDisplay: paymentDisplayLabel(r.Context(), pool, payID),
				PaymentPicker:  paymentPickerURL(app, "partial_payment", partyID),
				Amount:         amtStr,
			}),
		})
	}
	if payID <= 0 {
		renderErr("Payment is required.")
		return
	}
	amt, err := formula.ParseDecimal(amtStr)
	if err != nil || amt.Sign() <= 0 {
		renderErr("Paid amount must be a positive decimal.")
		return
	}
	if _, err := createInvoicePaidAmount(r.Context(), pool, id, payID, amt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, namePostedPayments, "id", idStr), http.StatusSeeOther)
}

func postedPaymentEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	rowIDStr := r.PathValue("paymentRowID")
	id := parsePositiveInt64(idStr)
	rowID := parsePositiveInt64(rowIDStr)
	if id <= 0 || rowID <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPaymentEditForm pool", err)
		return
	}
	var num string
	var partyID int64
	if err := pool.QueryRow(r.Context(), `SELECT number, transacting_party_id FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num, &partyID); errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		internalError(w, "postedPaymentEditForm query", err)
		return
	}
	rec, err := getInvoicePaidAmount(r.Context(), pool, id, rowID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "postedPaymentEditForm row", err)
		return
	}
	total, _ := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Payment",
		Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, num, "Edit Payment"),
		Sidebar: invoiceSidebarPayments(app, id, num),
		Modal:   true,
		Main: fragments.PartiallyPaidForm(fragments.PartiallyPaidFormView{
			Title:          "Edit Payment",
			Action:         routePath(app, namePostedPaymentEditSub, "id", idStr, "paymentRowID", rowIDStr),
			SubmitLabel:    "Save",
			Cancel:         routePath(app, namePostedPayments, "id", idStr),
			DeleteHref:     routePath(app, namePostedPaymentDelete, "id", idStr, "paymentRowID", rowIDStr),
			InvoiceNumber:  num,
			InvoiceTotal:   total.FormatFixed(2),
			PaymentID:      strconv.FormatInt(rec.PaymentID, 10),
			PaymentDisplay: paymentDisplayLabel(r.Context(), pool, rec.PaymentID),
			PaymentPicker:  paymentPickerURL(app, "partial_payment", partyID),
			Amount:         rec.Amount.FormatFixed(2),
		}),
	})
}

func postedPaymentEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	rowIDStr := r.PathValue("paymentRowID")
	id := parsePositiveInt64(idStr)
	rowID := parsePositiveInt64(rowIDStr)
	if id <= 0 || rowID <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPaymentEditSubmit pool", err)
		return
	}
	_ = financecommon.ParseRequestForm(r)
	amtStr := strings.TrimSpace(r.FormValue("amount"))
	payIDStr := strings.TrimSpace(r.FormValue("payment_id"))
	payID := parsePositiveInt64(payIDStr)

	var num string
	var partyID int64
	if qErr := pool.QueryRow(r.Context(), `SELECT number, transacting_party_id FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num, &partyID); errors.Is(qErr, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if qErr != nil {
		internalError(w, "postedPaymentEditSubmit query", qErr)
		return
	}
	total, _ := financecommon.ComputeDocumentGrandTotal(
		r.Context(), pool, id,
		"finance_invoices.posted_invoice_lines", "posted_invoice_id",
		"finance_invoices.posted_invoice_line_taxes", "posted_invoice_line_id",
		"finance_invoices.posted_invoice_taxes", "posted_invoice_id",
	)
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Payment",
			Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, num, "Edit Payment"),
			Sidebar: invoiceSidebarPayments(app, id, num),
			Main: fragments.PartiallyPaidForm(fragments.PartiallyPaidFormView{
				Title:          "Edit Payment",
				Action:         routePath(app, namePostedPaymentEditSub, "id", idStr, "paymentRowID", rowIDStr),
				SubmitLabel:    "Save",
				Cancel:         routePath(app, namePostedPayments, "id", idStr),
				DeleteHref:     routePath(app, namePostedPaymentDelete, "id", idStr, "paymentRowID", rowIDStr),
				Error:          msg,
				InvoiceNumber:  num,
				InvoiceTotal:   total.FormatFixed(2),
				PaymentID:      payIDStr,
				PaymentDisplay: paymentDisplayLabel(r.Context(), pool, payID),
				PaymentPicker:  paymentPickerURL(app, "partial_payment", partyID),
				Amount:         amtStr,
			}),
		})
	}
	if payID <= 0 {
		renderErr("Payment is required.")
		return
	}
	amt, err := formula.ParseDecimal(amtStr)
	if err != nil || amt.Sign() <= 0 {
		renderErr("Paid amount must be a positive decimal.")
		return
	}
	if err := updateInvoicePaidAmount(r.Context(), pool, id, rowID, payID, amt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, namePostedPayments, "id", idStr), http.StatusSeeOther)
}

func postedPaymentDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	rowIDStr := r.PathValue("paymentRowID")
	id := parsePositiveInt64(idStr)
	rowID := parsePositiveInt64(rowIDStr)
	if id <= 0 || rowID <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPaymentDeleteForm pool", err)
		return
	}
	var num string
	if err := pool.QueryRow(r.Context(), `SELECT number FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num); errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		internalError(w, "postedPaymentDeleteForm query", err)
		return
	}
	if _, err := getInvoicePaidAmount(r.Context(), pool, id, rowID); errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		internalError(w, "postedPaymentDeleteForm row", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Delete Payment Link",
		Crumbs:  invoiceSectionCrumbs(app, KindPosted, id, num, "Delete Payment"),
		Sidebar: invoiceSidebarPayments(app, id, num),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Delete Payment Link",
			Message: "Remove this payment allocation from the invoice? The underlying payment record will not be deleted, and the invoice status will be recalculated.",
			Action:  routePath(app, namePostedPaymentDeleteSub, "id", idStr, "paymentRowID", rowIDStr),
			Submit:  "Delete",
			Cancel:  routePath(app, namePostedPayments, "id", idStr),
			Variant: "error",
		}),
	})
}

func postedPaymentDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	rowIDStr := r.PathValue("paymentRowID")
	id := parsePositiveInt64(idStr)
	rowID := parsePositiveInt64(rowIDStr)
	if id <= 0 || rowID <= 0 {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPaymentDeleteSubmit pool", err)
		return
	}
	if err := deleteInvoicePaidAmount(r.Context(), pool, id, rowID); errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Delete Payment Link",
			Sidebar: invoiceSidebarPayments(app, id, ""),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Delete Payment Link",
				Message: "Remove this payment allocation from the invoice?",
				Action:  routePath(app, namePostedPaymentDeleteSub, "id", idStr, "paymentRowID", rowIDStr),
				Submit:  "Delete",
				Cancel:  routePath(app, namePostedPayments, "id", idStr),
				Variant: "error",
				Error:   err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, namePostedPayments, "id", idStr), http.StatusSeeOther)
}

func invoiceStatusActions(app *core.App, kind DetailKind, idStr, currentStatus string) []fragments.StatusAction {
	var routeName string
	switch kind {
	case KindQuotation:
		routeName = nameQuotationStatus
	case KindPosted:
		routeName = namePostedStatus
	case KindCancelled:
		routeName = nameCancelledStatus
	default:
		routeName = nameDraftStatus
	}
	defs := invoiceStatusesForKind(kind)
	actions := make([]fragments.StatusAction, 0, len(defs))
	for _, s := range defs {
		if s.Value == currentStatus {
			continue
		}
		action := fragments.StatusAction{
			Label:   s.Value,
			Variant: "outline",
			Color:   s.Color,
			Action:  routePath(app, routeName, "id", idStr, "slug", s.Slug),
		}
		if kind == KindPosted && s.Value == StatusPartiallyPaid {
			action.Modal = true
			action.Action = routePath(app, namePostedPartialPaid, "id", idStr)
		}
		actions = append(actions, action)
	}
	return actions
}

func invoiceStatusSubmit(app *core.App, w http.ResponseWriter, r *http.Request, kind DetailKind, detailRoute string) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "invoiceStatusSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	status, ok := invoiceStatusFromSlug(r.PathValue("slug"))
	if !ok || !invoiceStatusAllowedForKind(kind, status) {
		http.NotFound(w, r)
		return
	}
	if kind == KindPosted && status == StatusPartiallyPaid {
		http.Error(w, "use the partially paid form to enter a paid amount", http.StatusBadRequest)
		return
	}
	if kind == KindPosted {
		if err := transitionPostedInvoiceStatusTx(r.Context(), pool, id, status); errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		} else if err != nil {
			internalError(w, "invoiceStatusSubmit", err)
			return
		}
	} else if err := updateInvoiceStatus(r.Context(), pool, kind, id, status); errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		internalError(w, "invoiceStatusSubmit", err)
		return
	}
	http.Redirect(w, r, routePath(app, detailRoute, "id", strconv.FormatInt(id, 10)), http.StatusSeeOther)
}

func draftStatusSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	invoiceStatusSubmit(app, w, r, KindDraft, nameDraftDetail)
}

func quotationStatusSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	invoiceStatusSubmit(app, w, r, KindQuotation, nameQuotationDetail)
}

func postedStatusSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	invoiceStatusSubmit(app, w, r, KindPosted, namePostedDetail)
}

func cancelledStatusSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	invoiceStatusSubmit(app, w, r, KindCancelled, nameCancelledDetail)
}

func postedResetDraftForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Reset to Draft",
		Sidebar: invoiceSidebar(app, KindPosted, parsePositiveInt64(idStr)),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Reset to Draft",
			Message: "Reset this posted invoice back to a draft invoice? Its journal entry will be removed if its journal is mutable.",
			Action:  routePath(app, namePostedResetDraftSub, "id", idStr),
			Submit:  "Reset to Draft",
			Cancel:  routePath(app, namePostedDetail, "id", idStr),
			Variant: "primary",
		}),
	})
}

func postedResetDraftSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedResetDraftSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	draftID, err := resetPostedToDraft(r.Context(), app, pool, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Reset to Draft",
			Sidebar: invoiceSidebar(app, KindPosted, id),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Reset to Draft",
				Message: "Reset this posted invoice back to a draft invoice?",
				Action:  routePath(app, namePostedResetDraftSub, "id", r.PathValue("id")),
				Submit:  "Reset to Draft",
				Cancel:  routePath(app, namePostedDetail, "id", r.PathValue("id")),
				Variant: "primary",
				Error:   err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameDraftDetail, "id", strconv.FormatInt(draftID, 10)), http.StatusSeeOther)
}

func renderInvoicePDFModal(app *core.App, w http.ResponseWriter, r *http.Request, kind DetailKind, tab, title string) {
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	source, num, assets, err := buildInvoicePDFSource(r, app, tab, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "invoice pdf", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   title,
		Sidebar: invoiceSidebarNumbered(app, kind, id, num),
		Modal:   true,
		Main: fragments.PDFPreview(fragments.PDFDoc{
			Title: title, Filename: pdfFilename(num) + ".pdf", Source: source, Assets: assets,
		}),
	})
}

func draftPDFModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderInvoicePDFModal(app, w, r, KindDraft, "drafts", "Draft Invoice PDF")
}

func quotationPDFModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderInvoicePDFModal(app, w, r, KindQuotation, "quotations", "Quotation PDF")
}

func postedPDFModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderInvoicePDFModal(app, w, r, KindPosted, "posted", "Invoice PDF")
}

func cancelledPDFModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderInvoicePDFModal(app, w, r, KindCancelled, "cancelled", "Cancelled Invoice PDF")
}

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
