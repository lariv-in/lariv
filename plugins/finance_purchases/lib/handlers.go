package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_purchases/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func transactingPartyLabel(app *core.App, r *http.Request, id int64) string {
	if fn, ok := app.GetItem[party.TransactingPartyDisplayNameFunc]("transacting_party", "services", "display_name"); ok && fn != nil {
		if name := fn(r.Context(), id); name != "" {
			return name
		}
	}
	return fmt.Sprintf("Transacting party #%d", id)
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

func renderPurchaseListPage(app *core.App, w http.ResponseWriter, r *http.Request, tab string) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "renderPurchaseListPage pool", err)
		return
	}
	title := "Draft Purchases"
	activeKey := "purchases-drafts"
	action := routePath(app, nameDraftsList)
	createHref := routePath(app, nameDraftCreate)
	createLabel := "New draft purchase"
	emptyText := "No draft purchases found."
	switch tab {
	case "posted":
		title = "Posted Purchases"
		activeKey = "purchases-posted"
		action = routePath(app, namePostedList)
		createHref = ""
		createLabel = ""
		emptyText = "No posted purchases found."
	case "cancelled":
		title = "Cancelled Purchases"
		activeKey = "purchases-cancelled"
		action = routePath(app, nameCancelledList)
		createHref = ""
		createLabel = ""
		emptyText = "No cancelled purchases found."
	}
	vals := financecommon.RequestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sortKey, _, sortDir := financecommon.ParseSort(vals.Get("sort"), map[string]string{
		"id":                "id",
		"number":            "number",
		"transacting_party": "transacting_party",
		"date":              "date",
		"delivery_date":     "delivery_date",
		"reference":         "reference",
		"payment_reference": "payment_reference",
		"bank_account":      "bank_account",
		"remarks":           "remarks",
		"total":             "total",
	}, "id", "desc")
	cols, enabledCols, _ := webcomponents.ParseColumns(vals.Get("columns"), []webcomponents.ColumnSpec{
		{Key: "number", Label: "Number"},
		{Key: "transacting_party", Label: "Transacting party"},
		{Key: "date", Label: "Date"},
		{Key: "delivery_date", Label: "Delivery Date"},
		{Key: "reference", Label: "Reference"},
		{Key: "payment_reference", Label: "Payment Ref"},
		{Key: "bank_account", Label: "Bank Account"},
		{Key: "remarks", Label: "Remarks"},
		{Key: "total", Label: "Total"},
	})
	summaries, err := searchPurchasesSorted(r.Context(), pool, tab, q, sortKey, sortDir, 50)
	if err != nil {
		internalError(w, "renderPurchaseListPage query", err)
		return
	}

	var rows []fragments.HubRow
	for _, s := range summaries {
		var href string
		idStr := strconv.FormatInt(s.ID, 10)
		switch tab {
		case "posted":
			href = routePath(app, namePostedDetail, "id", idStr)
		case "cancelled":
			href = routePath(app, nameCancelledDetail, "id", idStr)
		default:
			href = routePath(app, nameDraftDetail, "id", idStr)
		}
		delivDate := ""
		if s.DeliveryDate != nil {
			delivDate = s.DeliveryDate.Format("2006-01-02")
		}
		rows = append(rows, fragments.HubRow{
			IDText:           idStr,
			Href:             href,
			Number:           s.Number,
			TransactingParty: transactingPartyLabel(app, r, s.TransactingPartyID),
			Date:             s.Datetime.Format("2006-01-02"),
			DeliveryDate:     delivDate,
			Reference:        s.Reference,
			PaymentReference: s.PaymentReference,
			BankAccount:      s.BankAccount,
			Remarks:          s.Remarks,
			Total:            s.Total.FormatFixed(2),
		})
	}
	renderPage(app, w, r, fragments.Page{
		Title:   title,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: title}},
		Sidebar: accountingSidebar(app, activeKey),
		Main: fragments.HubPage(fragments.HubView{
			Title:                title,
			StorageKey:           "finance-purchases-" + tab,
			CreateHref:           createHref,
			CreateLabel:          createLabel,
			Action:               action,
			Query:                q,
			EmptyText:            emptyText,
			Columns:              cols,
			Enabled:              enabledCols,
			Rows:                 rows,
			SortNumber:           financecommon.BuildSortHeader(action, vals, "Number", "number", sortKey, sortDir),
			SortTransactingParty: financecommon.BuildSortHeader(action, vals, "Transacting party", "transacting_party", sortKey, sortDir),
			SortDate:             financecommon.BuildSortHeader(action, vals, "Date", "date", sortKey, sortDir),
			SortDeliveryDate:     financecommon.BuildSortHeader(action, vals, "Delivery Date", "delivery_date", sortKey, sortDir),
			SortReference:        financecommon.BuildSortHeader(action, vals, "Reference", "reference", sortKey, sortDir),
			SortPaymentReference: financecommon.BuildSortHeader(action, vals, "Payment Ref", "payment_reference", sortKey, sortDir),
			SortBankAccount:      financecommon.BuildSortHeader(action, vals, "Bank Account", "bank_account", sortKey, sortDir),
			SortRemarks:          financecommon.BuildSortHeader(action, vals, "Remarks", "remarks", sortKey, sortDir),
			SortTotal:            financecommon.BuildSortHeader(action, vals, "Total", "total", sortKey, sortDir),
		}),
	})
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
			Action:                 routePath(app, nameDraftCreateSub),
			Submit:                 "Create Draft",
			Cancel:                 routePath(app, nameDraftsList),
			TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
			BankAccountID:          baID,
			BankAccountDisplay:     baDisp,
			Datetime:               financecommon.FormatDatetimeLocal(time.Now()),
			LinesJSON:              "[]",
		}),
	})
}

func draftCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	_ = financecommon.ParseRequestForm(r)
	vid := parsePositiveInt64(r.FormValue("transacting_party_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Draft Purchase",
			Sidebar: accountingSidebar(app),
			Main: fragments.DraftForm(fragments.DraftFormView{
				Title:                  "New Draft Purchase",
				Action:                 routePath(app, nameDraftCreateSub),
				Submit:                 "Create Draft",
				Cancel:                 routePath(app, nameDraftsList),
				Error:                  msg,
				TransactingPartyID:     r.FormValue("transacting_party_id"),
				TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
				Number:                 r.FormValue("number"),
				Reference:              r.FormValue("reference"),
				Datetime:               dtStr,
				Remarks:                r.FormValue("remarks"),
				LinesJSON:              linesRaw,
			}),
		})
	}
	if vid <= 0 {
		renderErr("Transacting party is required.")
		return
	}
	dt, err := financecommon.ParseDatetime(dtStr)
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	var lines []LineInput
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil || len(lines) == 0 {
		renderErr("At least one valid purchase line JSON is required.")
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftCreateSubmit pool", err)
		return
	}
	baID := parsePositiveInt64(r.FormValue("bank_account_id"))
	id, err := createDraftPurchase(r.Context(), app, pool, DraftPurchaseInput{
		TransactingPartyID: vid,
		BankAccountID:      optInt64Ptr(baID),
		Datetime:           dt,
		Number:             r.FormValue("number"),
		Reference:          r.FormValue("reference"),
		Remarks:            r.FormValue("remarks"),
		Lines:              lines,
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameDraftDetail, "id", strconv.FormatInt(id, 10)), http.StatusSeeOther)
}

func draftDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var num, ref, rem string
	var vid int64
	var dt time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(d.number, '#' || d.id::text), COALESCE(d.reference, ''), COALESCE(d.remarks, ''), d.transacting_party_id, d.datetime
		FROM finance_purchases.draft_purchases d WHERE d.id = $1`, id).
		Scan(&num, &ref, &rem, &vid, &dt)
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
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   num,
		Crumbs:  []fragments.Crumb{{Label: "Purchases", Href: routePath(app, nameDraftsList)}, {Label: num}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:            num,
			Number:           num,
			TransactingParty: transactingPartyLabel(app, r, vid),
			Date:             dt.Format("2006-01-02 15:04"),
			Reference:        ref,
			Remarks:          rem,
			Total:            total.FormatFixed(2),
			PDFHref:          routePath(app, nameDraftPDFModal, "id", idStr),
			EditHref:         routePath(app, nameDraftEdit, "id", idStr),
			PostHref:         routePath(app, nameDraftPost, "id", idStr),
			DeleteHref:       routePath(app, nameDraftDelete, "id", idStr),
		}),
	})
}

func draftEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftEditForm pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var num, ref, rem string
	var vid int64
	var bankAcctID *int64
	var dt time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(number, ''), COALESCE(reference, ''), COALESCE(remarks, ''), transacting_party_id, bank_account_id, datetime
		FROM finance_purchases.draft_purchases WHERE id = $1`, id).Scan(&num, &ref, &rem, &vid, &bankAcctID, &dt)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "draftEditForm query", err)
		return
	}
	rows, _ := pool.Query(r.Context(), `SELECT product_id, rate, quantity, variable_values, COALESCE(remarks, '') FROM finance_purchases.draft_purchase_lines WHERE draft_purchase_id = $1 ORDER BY id`, id)
	var lines []LineInput
	for rows.Next() {
		var l LineInput
		if err := rows.Scan(&l.ProductID, &l.Rate, &l.Quantity, &l.VariableValues, &l.Remarks); err == nil {
			lines = append(lines, l)
		}
	}
	rows.Close()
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
		Title:   "Edit Draft Purchase",
		Sidebar: accountingSidebar(app),
		Modal:   true,
		Main: fragments.DraftForm(fragments.DraftFormView{
			Title:                  "Edit Draft Purchase",
			Action:                 routePath(app, nameDraftEditSub, "id", idStr),
			Submit:                 "Save",
			Cancel:                 routePath(app, nameDraftDetail, "id", idStr),
			TransactingPartyID:     strconv.FormatInt(vid, 10),
			TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
			BankAccountID:          baIDStr,
			BankAccountDisplay:     baDisp,
			Number:                 num,
			Reference:              ref,
			Datetime:               financecommon.FormatDatetimeLocal(dt),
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
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Draft Purchase",
			Sidebar: accountingSidebar(app),
			Main: fragments.DraftForm(fragments.DraftFormView{
				Title:                  "Edit Draft Purchase",
				Action:                 routePath(app, nameDraftEditSub, "id", idStr),
				Submit:                 "Save",
				Cancel:                 routePath(app, nameDraftDetail, "id", idStr),
				Error:                  msg,
				TransactingPartyID:     r.FormValue("transacting_party_id"),
				TransactingPartyPicker: "/dashboard/transacting-parties/pick?for=transacting_party",
				Number:                 r.FormValue("number"),
				Reference:              r.FormValue("reference"),
				Datetime:               dtStr,
				Remarks:                r.FormValue("remarks"),
				LinesJSON:              linesRaw,
			}),
		})
	}
	if vid <= 0 {
		renderErr("Transacting party is required.")
		return
	}
	dt, err := financecommon.ParseDatetime(dtStr)
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	var lines []LineInput
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil || len(lines) == 0 {
		renderErr("At least one valid purchase line JSON is required.")
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftEditSubmit pool", err)
		return
	}
	baID := parsePositiveInt64(r.FormValue("bank_account_id"))
	if err := updateDraftPurchase(r.Context(), app, pool, id, DraftPurchaseInput{
		TransactingPartyID: vid,
		BankAccountID:      optInt64Ptr(baID),
		Datetime:           dt,
		Number:             r.FormValue("number"),
		Reference:          r.FormValue("reference"),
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
		Sidebar: accountingSidebar(app),
		Modal:   true,
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Delete Draft Purchase",
			Message: "Delete this draft purchase?",
			Action:  routePath(app, nameDraftDeleteSub, "id", idStr),
			Submit:  "Delete",
			Cancel:  routePath(app, nameDraftDetail, "id", idStr),
			Variant: "danger",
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
			Sidebar: accountingSidebar(app),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Delete Draft Purchase",
				Message: "Delete this draft purchase?",
				Action:  routePath(app, nameDraftDeleteSub, "id", r.PathValue("id")),
				Submit:  "Delete",
				Cancel:  routePath(app, nameDraftDetail, "id", r.PathValue("id")),
				Variant: "danger",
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
		Sidebar: accountingSidebar(app),
		Modal:   true,
		Main: fragments.PostForm(fragments.PostFormView{
			Title:          "Post Purchase",
			Action:         routePath(app, nameDraftPostSub, "id", idStr),
			Submit:         "Post Purchase",
			Cancel:         routePath(app, nameDraftDetail, "id", idStr),
			Error:          errMsg,
			JournalID:      jidStr,
			JournalDisplay: jDisp,
			Datetime:       financecommon.FormatDatetimeLocal(dt),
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
			linesJSON = rawLines
		}
		renderFormError(app, w, r, fragments.Page{
			Title:   "Post Purchase",
			Sidebar: accountingSidebar(app),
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
	var num, ref, rem string
	var vid, jeID int64
	var dt time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT p.number, COALESCE(p.reference, ''), COALESCE(p.remarks, ''), p.transacting_party_id, p.datetime, p.journal_entry_id
		FROM finance_purchases.posted_purchases p WHERE p.id = $1`, id).
		Scan(&num, &ref, &rem, &vid, &dt, &jeID)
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
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   num,
		Crumbs:  []fragments.Crumb{{Label: "Purchases", Href: routePath(app, namePostedList)}, {Label: num}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:            num,
			Number:           num,
			TransactingParty: transactingPartyLabel(app, r, vid),
			Date:             dt.Format("2006-01-02 15:04"),
			Reference:        ref,
			Remarks:          rem,
			Total:            total.FormatFixed(2),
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
		Sidebar: accountingSidebar(app),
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
			Sidebar: accountingSidebar(app),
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
	var num, ref, rem string
	var vid, revID int64
	var dt time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT c.number, COALESCE(c.reference, ''), COALESCE(c.reason, ''), c.transacting_party_id, c.datetime, c.reversed_journal_entry_id
		FROM finance_purchases.cancelled_purchases c WHERE c.id = $1`, id).
		Scan(&num, &ref, &rem, &vid, &dt, &revID)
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
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   num + " (Cancelled)",
		Crumbs:  []fragments.Crumb{{Label: "Purchases", Href: routePath(app, nameCancelledList)}, {Label: num}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:            num + " (Cancelled)",
			Number:           num,
			TransactingParty: transactingPartyLabel(app, r, vid),
			Date:             dt.Format("2006-01-02 15:04"),
			Reference:        ref,
			Remarks:          rem,
			Total:            total.FormatFixed(2),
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
		source, num, err := buildPurchasePDFSource(r, app, tab, id)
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

func buildPurchasePDFSource(r *http.Request, app *core.App, tab string, id int64) (string, string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", "", err
	}
	var tmplSrc string
	_ = pool.QueryRow(r.Context(), `SELECT COALESCE(purchase_pdf_template, '') FROM finance_purchases.purchase_preferences WHERE id = 1`).Scan(&tmplSrc)

	var headerSQL, linesSQL, headerTaxTable, headerTaxCol, title, docHeading string
	switch tab {
	case "posted":
		title = "Purchase"
		docHeading = "TAX INVOICE"
		headerSQL = `SELECT number, datetime, transacting_party_id, COALESCE(reference, ''), COALESCE(remarks, '') FROM finance_purchases.posted_purchases WHERE id = $1`
		linesSQL = `SELECT l.product_name, COALESCE(p.hsn_code::text, ''), l.quantity, l.rate, l.pre_tax_amount, COALESCE(l.remarks, '') FROM finance_purchases.posted_purchase_lines l LEFT JOIN finance_products.products p ON p.id = l.product_id WHERE l.posted_purchase_id = $1 ORDER BY l.id`
		headerTaxTable = "finance_purchases.posted_purchase_taxes"
		headerTaxCol = "posted_purchase_id"
	case "cancelled":
		title = "Cancelled Purchase"
		docHeading = "CANCELLED PURCHASE"
		headerSQL = `SELECT number, datetime, transacting_party_id, COALESCE(reference, ''), COALESCE(remarks, '') FROM finance_purchases.cancelled_purchases WHERE id = $1`
		linesSQL = `SELECT l.product_name, COALESCE(p.hsn_code::text, ''), l.quantity, l.rate, l.pre_tax_amount, COALESCE(l.remarks, '') FROM finance_purchases.cancelled_purchase_lines l LEFT JOIN finance_products.products p ON p.id = l.product_id WHERE l.cancelled_purchase_id = $1 ORDER BY l.id`
		headerTaxTable = "finance_purchases.cancelled_purchase_taxes"
		headerTaxCol = "cancelled_purchase_id"
	default:
		title = "Draft Purchase"
		docHeading = "DRAFT PURCHASE"
		headerSQL = `SELECT COALESCE(number, '#' || id::text), datetime, transacting_party_id, COALESCE(reference, ''), COALESCE(remarks, '') FROM finance_purchases.draft_purchases WHERE id = $1`
		linesSQL = `SELECT p.name, COALESCE(p.hsn_code::text, ''), l.quantity, l.rate, l.pre_tax_amount, COALESCE(l.remarks, '') FROM finance_purchases.draft_purchase_lines l JOIN finance_products.products p ON p.id = l.product_id WHERE l.draft_purchase_id = $1 ORDER BY l.id`
		headerTaxTable = "finance_purchases.draft_purchase_taxes"
		headerTaxCol = "draft_purchase_id"
	}

	var num, ref, remarks string
	var dt time.Time
	var vid int64
	if err := pool.QueryRow(r.Context(), headerSQL, id).Scan(&num, &dt, &vid, &ref, &remarks); err != nil {
		return "", "", err
	}

	var curSym string
	_ = pool.QueryRow(r.Context(), `
		SELECT COALESCE(c.symbol, '')
		FROM finance_accounts.accounting_preferences p
		JOIN finance_accounts.currencies c ON c.id = p.default_currency_id
		WHERE p.id = 1`).Scan(&curSym)

	rows, err := pool.Query(r.Context(), linesSQL, id)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	var lines []pdfLine
	sub := formula.Zero
	for rows.Next() {
		var name, hsn, lineRem string
		var qty, rate, pre formula.Decimal
		if err := rows.Scan(&name, &hsn, &qty, &rate, &pre, &lineRem); err != nil {
			return "", "", err
		}
		sub = sub.Add(pre)
		lines = append(lines, pdfLine{
			Name:     name,
			Remarks:  lineRem,
			HSN:      hsn,
			Quantity: qty.String(),
			Rate:     rate.String(),
			PreTax:   pre.FormatFixed(2),
		})
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	rows.Close()

	var headerTaxes []pdfTax
	if htRows, err := pool.Query(r.Context(), fmt.Sprintf(`
		SELECT t.name, t.percentage::text, t.tax_type::text
		FROM %s ht
		JOIN finance_taxes.taxes t ON t.id = ht.tax_id
		WHERE ht.%s = $1
		ORDER BY t.id`, headerTaxTable, headerTaxCol), id); err == nil {
		defer htRows.Close()
		for htRows.Next() {
			var t pdfTax
			if htRows.Scan(&t.Name, &t.Percentage, &t.TaxType) == nil {
				headerTaxes = append(headerTaxes, t)
			}
		}
	}

	taxTotal := formula.Zero
	for _, t := range headerTaxes {
		pctDec, _ := formula.ParseDecimal(t.Percentage)
		taxTotal = taxTotal.Add(financecommon.TaxAmount(sub, pctDec, t.TaxType))
	}
	grandTotal := sub.Add(taxTotal)

	pdf, err := renderPurchasePDF(tmplSrc, pdfData{
		Title:            title,
		DocHeading:       docHeading,
		Number:           num,
		Date:             dt.Format("2006-01-02"),
		TransactingParty: transactingPartyLabel(app, r, vid),
		Reference:        ref,
		Remarks:          remarks,
		CurrencySymbol:   curSym,
		Lines:            lines,
		Taxes:            headerTaxes,
		Subtotal:         sub.FormatFixed(2),
		TaxTotal:         taxTotal.FormatFixed(2),
		GrandTotal:       grandTotal.FormatFixed(2),
		GrandTotalWords:  formatGrandTotalWords(grandTotal),
	})
	return pdf, num, err
}

func renderPurchasePDFModal(app *core.App, w http.ResponseWriter, r *http.Request, activeKey, tab, title string) {
	id := parsePositiveInt64(r.PathValue("id"))
	if id <= 0 {
		http.NotFound(w, r)
		return
	}
	source, num, err := buildPurchasePDFSource(r, app, tab, id)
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
		Sidebar: accountingSidebar(app, activeKey),
		Modal:   true,
		Main: fragments.PDFPreview(fragments.PDFDoc{
			Title: title, Filename: pdfFilename(num) + ".pdf", Source: source,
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
