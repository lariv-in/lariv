package lib

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_purchases/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func hubPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "hubPage pool", err)
		return
	}
	tab := strings.TrimSpace(r.URL.Query().Get("tab"))
	if tab != "posted" && tab != "cancelled" {
		tab = "drafts"
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	summaries, err := searchPurchases(r.Context(), pool, tab, q, 50)
	if err != nil {
		internalError(w, "hubPage query", err)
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
		rows = append(rows, fragments.HubRow{
			IDText: idStr,
			Href:   href,
			Number: s.Number,
			Vendor: fmt.Sprintf("Vendor #%d", s.VendorID),
			Date:   s.Datetime.Format("2006-01-02"),
			Total:  s.Total.FormatFixed(2),
		})
	}
	base := routePath(app, nameHub)
	renderPage(app, w, r, fragments.Page{
		Title:   "Purchases",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Purchases"}},
		Sidebar: accountingSidebar(app),
		Main: fragments.HubPage(fragments.HubView{
			Tab:        tab,
			DraftsHref: base + "?tab=drafts",
			PostedHref: base + "?tab=posted",
			CancelHref: base + "?tab=cancelled",
			CreateHref: routePath(app, nameDraftCreate),
			Action:     base,
			Query:      q,
			Rows:       rows,
		}),
	})
}

func draftCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Draft Purchase",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
		Main: fragments.DraftForm(fragments.DraftFormView{
			Title:        "New Draft Purchase",
			Action:       routePath(app, nameDraftCreateSub),
			Submit:       "Create Draft",
			Cancel:       routePath(app, nameHub),
			VendorPicker: routePath(app, nameVendorSelect),
			Datetime:     time.Now().UTC().Format(time.RFC3339),
			LinesJSON:    "[]",
		}),
	})
}

func draftCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	vid := parsePositiveInt64(r.FormValue("vendor_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Draft Purchase",
			Sidebar: accountingSidebar(app),
			Main: fragments.DraftForm(fragments.DraftFormView{
				Title:        "New Draft Purchase",
				Action:       routePath(app, nameDraftCreateSub),
				Submit:       "Create Draft",
				Cancel:       routePath(app, nameHub),
				Error:        msg,
				VendorID:     r.FormValue("vendor_id"),
				VendorPicker: routePath(app, nameVendorSelect),
				Number:       r.FormValue("number"),
				Reference:    r.FormValue("reference"),
				Datetime:     dtStr,
				Remarks:      r.FormValue("remarks"),
				LinesJSON:    linesRaw,
			}),
		})
	}
	if vid <= 0 {
		renderErr("Vendor is required.")
		return
	}
	dt, err := time.Parse(time.RFC3339, dtStr)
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
	id, err := createDraftPurchase(r.Context(), app, pool, DraftPurchaseInput{
		VendorID:  vid,
		Datetime:  dt,
		Number:    r.FormValue("number"),
		Reference: r.FormValue("reference"),
		Remarks:   r.FormValue("remarks"),
		Lines:     lines,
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
	var total formula.Decimal
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(d.number, '#' || d.id::text), COALESCE(d.reference, ''), COALESCE(d.remarks, ''), d.vendor_id, d.datetime,
		       COALESCE((SELECT SUM(pre_tax_amount) FROM finance_purchases.draft_purchase_lines WHERE draft_purchase_id = d.id), 0)
		FROM finance_purchases.draft_purchases d WHERE d.id = $1`, id).
		Scan(&num, &ref, &rem, &vid, &dt, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "draftDetailPage query", err)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   num,
		Crumbs:  []fragments.Crumb{{Label: "Purchases", Href: routePath(app, nameHub)}, {Label: num}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:      num,
			Number:     num,
			Vendor:     fmt.Sprintf("Vendor #%d", vid),
			Date:       dt.Format("2006-01-02 15:04"),
			Reference:  ref,
			Remarks:    rem,
			Total:      total.FormatFixed(2),
			PDFHref:    routePath(app, nameDraftPDF, "id", idStr),
			EditHref:   routePath(app, nameDraftEdit, "id", idStr),
			PostHref:   routePath(app, nameDraftPost, "id", idStr),
			DeleteHref: routePath(app, nameDraftDelete, "id", idStr),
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
	var dt time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(number, ''), COALESCE(reference, ''), COALESCE(remarks, ''), vendor_id, datetime
		FROM finance_purchases.draft_purchases WHERE id = $1`, id).Scan(&num, &ref, &rem, &vid, &dt)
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
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   "Edit Draft Purchase",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
		Main: fragments.DraftForm(fragments.DraftFormView{
			Title:        "Edit Draft Purchase",
			Action:       routePath(app, nameDraftEditSub, "id", idStr),
			Submit:       "Save",
			Cancel:       routePath(app, nameDraftDetail, "id", idStr),
			VendorID:     strconv.FormatInt(vid, 10),
			VendorPicker: routePath(app, nameVendorSelect),
			Number:       num,
			Reference:    ref,
			Datetime:     dt.UTC().Format(time.RFC3339),
			Remarks:      rem,
			LinesJSON:    string(lb),
		}),
	})
}

func draftEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := strconv.FormatInt(id, 10)
	_ = r.ParseForm()
	vid := parsePositiveInt64(r.FormValue("vendor_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Draft Purchase",
			Sidebar: accountingSidebar(app),
			Main: fragments.DraftForm(fragments.DraftFormView{
				Title:        "Edit Draft Purchase",
				Action:       routePath(app, nameDraftEditSub, "id", idStr),
				Submit:       "Save",
				Cancel:       routePath(app, nameDraftDetail, "id", idStr),
				Error:        msg,
				VendorID:     r.FormValue("vendor_id"),
				VendorPicker: routePath(app, nameVendorSelect),
				Number:       r.FormValue("number"),
				Reference:    r.FormValue("reference"),
				Datetime:     dtStr,
				Remarks:      r.FormValue("remarks"),
				LinesJSON:    linesRaw,
			}),
		})
	}
	if vid <= 0 {
		renderErr("Vendor is required.")
		return
	}
	dt, err := time.Parse(time.RFC3339, dtStr)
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
	if err := updateDraftPurchase(r.Context(), app, pool, id, DraftPurchaseInput{
		VendorID:  vid,
		Datetime:  dt,
		Number:    r.FormValue("number"),
		Reference: r.FormValue("reference"),
		Remarks:   r.FormValue("remarks"),
		Lines:     lines,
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
		Modal:   !wantsDocument(r),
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
	http.Redirect(w, r, routePath(app, nameHub), http.StatusSeeOther)
}

func draftPostForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Post Purchase",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Post Purchase",
			Message: "Post this draft purchase to the General Ledger?",
			Action:  routePath(app, nameDraftPostSub, "id", idStr),
			Submit:  "Post Purchase",
			Cancel:  routePath(app, nameDraftDetail, "id", idStr),
			Variant: "primary",
		}),
	})
}

func draftPostSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftPostSubmit pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	postedID, err := postDraftPurchase(r.Context(), app, pool, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Post Purchase",
			Sidebar: accountingSidebar(app),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Post Purchase",
				Message: "Post this draft purchase to the General Ledger?",
				Action:  routePath(app, nameDraftPostSub, "id", r.PathValue("id")),
				Submit:  "Post Purchase",
				Cancel:  routePath(app, nameDraftDetail, "id", r.PathValue("id")),
				Variant: "primary",
				Error:   err.Error(),
			}),
		})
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
	var total formula.Decimal
	err = pool.QueryRow(r.Context(), `
		SELECT p.number, COALESCE(p.reference, ''), COALESCE(p.remarks, ''), p.vendor_id, p.datetime, p.journal_entry_id,
		       COALESCE((SELECT SUM(pre_tax_amount) FROM finance_purchases.posted_purchase_lines WHERE posted_purchase_id = p.id), 0)
		FROM finance_purchases.posted_purchases p WHERE p.id = $1`, id).
		Scan(&num, &ref, &rem, &vid, &dt, &jeID, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "postedDetailPage query", err)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   num,
		Crumbs:  []fragments.Crumb{{Label: "Purchases", Href: routePath(app, nameHub) + "?tab=posted"}, {Label: num}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:      num,
			Number:     num,
			Vendor:     fmt.Sprintf("Vendor #%d", vid),
			Date:       dt.Format("2006-01-02 15:04"),
			Reference:  ref,
			Remarks:    rem,
			Total:      total.FormatFixed(2),
			PDFHref:    routePath(app, namePostedPDF, "id", idStr),
			CancelHref: routePath(app, namePostedCancel, "id", idStr),
			EntryHref:  fmt.Sprintf("/dashboard/finance/journal-entries/%d", jeID),
			EntryID:    strconv.FormatInt(jeID, 10),
		}),
	})
}

func postedCancelForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Cancel Purchase",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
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
	_ = r.ParseForm()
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
	var total formula.Decimal
	err = pool.QueryRow(r.Context(), `
		SELECT c.number, COALESCE(c.reference, ''), COALESCE(c.reason, ''), c.vendor_id, c.datetime, c.reversed_journal_entry_id,
		       COALESCE((SELECT SUM(pre_tax_amount) FROM finance_purchases.cancelled_purchase_lines WHERE cancelled_purchase_id = c.id), 0)
		FROM finance_purchases.cancelled_purchases c WHERE c.id = $1`, id).
		Scan(&num, &ref, &rem, &vid, &dt, &revID, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "cancelledDetailPage query", err)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   num + " (Cancelled)",
		Crumbs:  []fragments.Crumb{{Label: "Purchases", Href: routePath(app, nameHub) + "?tab=cancelled"}, {Label: num}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:     num + " (Cancelled)",
			Number:    num,
			Vendor:    fmt.Sprintf("Vendor #%d", vid),
			Date:      dt.Format("2006-01-02 15:04"),
			Reference: ref,
			Remarks:   rem,
			Total:     total.FormatFixed(2),
			PDFHref:   routePath(app, nameCancelledPDF, "id", idStr),
			EntryHref: fmt.Sprintf("/dashboard/finance/journal-entries/%d", revID),
			EntryID:   strconv.FormatInt(revID, 10),
		}),
	})
}

func draftPDF(app *core.App, w http.ResponseWriter, r *http.Request) {
	servePurchasePDF(app, w, r, "drafts", parsePositiveInt64(r.PathValue("id")))
}

func postedPDF(app *core.App, w http.ResponseWriter, r *http.Request) {
	servePurchasePDF(app, w, r, "posted", parsePositiveInt64(r.PathValue("id")))
}

func cancelledPDF(app *core.App, w http.ResponseWriter, r *http.Request) {
	servePurchasePDF(app, w, r, "cancelled", parsePositiveInt64(r.PathValue("id")))
}

func servePurchasePDF(app *core.App, w http.ResponseWriter, r *http.Request, tab string, id int64) {
	pdf, num, err := buildPurchasePDFBytes(r, app, tab, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "servePurchasePDF", err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s.pdf"`, num))
	_, _ = w.Write(pdf)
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
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, id := range ids {
		pdf, num, err := buildPurchasePDFBytes(r, app, tab, id)
		if err != nil {
			internalError(w, "bulkPDFs", err)
			return
		}
		f, err := zw.Create(fmt.Sprintf("%s_%d.pdf", num, id))
		if err != nil {
			internalError(w, "bulkPDFs zip", err)
			return
		}
		if _, err := f.Write(pdf); err != nil {
			internalError(w, "bulkPDFs write", err)
			return
		}
	}
	if err := zw.Close(); err != nil {
		internalError(w, "bulkPDFs close", err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="purchases-%s.zip"`, tab))
	_, _ = w.Write(buf.Bytes())
}

func buildPurchasePDFBytes(r *http.Request, app *core.App, tab string, id int64) ([]byte, string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return nil, "", err
	}
	var tmplSrc string
	_ = pool.QueryRow(r.Context(), `SELECT COALESCE(purchase_pdf_template, '') FROM finance_purchases.purchase_preferences WHERE id = 1`).Scan(&tmplSrc)

	var headerSQL, linesSQL, title string
	switch tab {
	case "posted":
		title = "Purchase"
		headerSQL = `SELECT number, datetime, vendor_id, COALESCE(reference, '') FROM finance_purchases.posted_purchases WHERE id = $1`
		linesSQL = `SELECT product_name, quantity, rate, pre_tax_amount FROM finance_purchases.posted_purchase_lines WHERE posted_purchase_id = $1 ORDER BY id`
	case "cancelled":
		title = "Cancelled Purchase"
		headerSQL = `SELECT number, datetime, vendor_id, COALESCE(reference, '') FROM finance_purchases.cancelled_purchases WHERE id = $1`
		linesSQL = `SELECT product_name, quantity, rate, pre_tax_amount FROM finance_purchases.cancelled_purchase_lines WHERE cancelled_purchase_id = $1 ORDER BY id`
	default:
		title = "Draft Purchase"
		headerSQL = `SELECT COALESCE(number, '#' || id::text), datetime, vendor_id, COALESCE(reference, '') FROM finance_purchases.draft_purchases WHERE id = $1`
		linesSQL = `SELECT p.name, l.quantity, l.rate, l.pre_tax_amount FROM finance_purchases.draft_purchase_lines l JOIN finance_products.products p ON p.id = l.product_id WHERE l.draft_purchase_id = $1 ORDER BY l.id`
	}

	var num, ref string
	var dt time.Time
	var vid int64
	if err := pool.QueryRow(r.Context(), headerSQL, id).Scan(&num, &dt, &vid, &ref); err != nil {
		return nil, "", err
	}
	rows, err := pool.Query(r.Context(), linesSQL, id)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var lines []pdfLine
	sub := formula.Zero
	for rows.Next() {
		var name string
		var qty, rate, pre formula.Decimal
		if err := rows.Scan(&name, &qty, &rate, &pre); err != nil {
			return nil, "", err
		}
		sub = sub.Add(pre)
		lines = append(lines, pdfLine{Name: name, Quantity: qty.String(), Rate: rate.FormatFixed(2), PreTax: pre.FormatFixed(2)})
	}
	pdf, err := renderPurchasePDF(r.Context(), tmplSrc, pdfData{
		Title:           title,
		Number:          num,
		Date:            dt.Format("2006-01-02"),
		Vendor:          fmt.Sprintf("Vendor #%d", vid),
		Reference:       ref,
		Lines:           lines,
		Subtotal:        sub.FormatFixed(2),
		TaxTotal:        "0.00",
		GrandTotal:      sub.FormatFixed(2),
		GrandTotalWords: formatGrandTotalWords(sub),
	})
	return pdf, num, err
}

func vendorSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "vendorSelectPage pool", err)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := pool.Query(r.Context(), `
		SELECT v.id,
		       CASE WHEN v.is_individual THEN COALESCE(ct.name, 'Contact #' || v.individual_id::text)
		            ELSE COALESCE(co.name, 'Company #' || v.company_id::text) END,
		       CASE WHEN v.is_individual THEN 'Individual' ELSE 'Company' END
		FROM finance_purchases.purchase_vendors v
		LEFT JOIN companies.companies co ON co.id = v.company_id
		LEFT JOIN contacts.contacts ct ON ct.id = v.individual_id
		WHERE ($1 = '' OR lower(COALESCE(co.name, ct.name, '')) LIKE '%' || lower($1) || '%')
		ORDER BY v.id DESC LIMIT 50`, q)
	if err != nil {
		internalError(w, "vendorSelectPage query", err)
		return
	}
	defer rows.Close()
	var vRows []fragments.VendorRow
	for rows.Next() {
		var id int64
		var name, kind string
		if err := rows.Scan(&id, &name, &kind); err != nil {
			internalError(w, "vendorSelectPage scan", err)
			return
		}
		vRows = append(vRows, fragments.VendorRow{IDText: strconv.FormatInt(id, 10), Name: name, Kind: kind})
	}
	renderPage(app, w, r, fragments.Page{
		Title: "Select Vendor",
		Main: fragments.VendorPicker(fragments.VendorPickerView{
			Action:     routePath(app, nameVendorSelect),
			ForID:      r.URL.Query().Get("for"),
			Query:      q,
			CreateHref: routePath(app, nameVendorCreate),
			Rows:       vRows,
		}),
	})
}

func vendorCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Vendor",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
		Main: fragments.VendorForm(fragments.VendorFormView{
			Action:        routePath(app, nameVendorCreateSub),
			Cancel:        routePath(app, nameHub),
			CompanyPicker: "/dashboard/companies/pick",
			ContactPicker: "/dashboard/contacts/pick",
		}),
	})
}

func vendorCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	compID := parsePositiveInt64(r.FormValue("company_id"))
	contID := parsePositiveInt64(r.FormValue("individual_id"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Vendor",
			Sidebar: accountingSidebar(app),
			Main: fragments.VendorForm(fragments.VendorFormView{
				Action:        routePath(app, nameVendorCreateSub),
				Cancel:        routePath(app, nameHub),
				Error:         msg,
				CompanyID:     r.FormValue("company_id"),
				CompanyPicker: "/dashboard/companies/pick",
				ContactID:     r.FormValue("individual_id"),
				ContactPicker: "/dashboard/contacts/pick",
			}),
		})
	}
	if (compID > 0) == (contID > 0) {
		renderErr("Select exactly one of Company or Contact.")
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "vendorCreateSubmit pool", err)
		return
	}
	var id int64
	if compID > 0 {
		err = pool.QueryRow(r.Context(), `
			INSERT INTO finance_purchases.purchase_vendors (created_at, updated_at, is_individual, company_id)
			VALUES (now(), now(), false, $1)
			ON CONFLICT (company_id) WHERE NOT is_individual DO UPDATE SET updated_at = now()
			RETURNING id`, compID).Scan(&id)
	} else {
		err = pool.QueryRow(r.Context(), `
			INSERT INTO finance_purchases.purchase_vendors (created_at, updated_at, is_individual, individual_id)
			VALUES (now(), now(), true, $1)
			ON CONFLICT (individual_id) WHERE is_individual DO UPDATE SET updated_at = now()
			RETURNING id`, contID).Scan(&id)
	}
	if err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, nameHub), http.StatusSeeOther)
}
