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
	customer "github.com/lariv-in/lariv/plugins/customer/lib"
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func hubPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "hubPage pool", err)
		return
	}
	tab := strings.TrimSpace(r.URL.Query().Get("tab"))
	if tab != "quotations" && tab != "posted" && tab != "cancelled" {
		tab = "drafts"
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	summaries, err := searchInvoices(r.Context(), pool, tab, q, 50)
	if err != nil {
		internalError(w, "hubPage query", err)
		return
	}
	var rows []fragments.HubRow
	for _, s := range summaries {
		idStr := strconv.FormatInt(s.ID, 10)
		var href string
		switch tab {
		case "quotations":
			href = routePath(app, nameQuotationDetail, "id", idStr)
		case "posted":
			href = routePath(app, namePostedDetail, "id", idStr)
		case "cancelled":
			href = routePath(app, nameCancelledDetail, "id", idStr)
		default:
			href = routePath(app, nameDraftDetail, "id", idStr)
		}
		rows = append(rows, fragments.HubRow{
			IDText:   idStr,
			Href:     href,
			Number:   s.Number,
			Customer: customerLabel(app, r, s.CustomerID),
			Date:     s.Datetime.Format("2006-01-02"),
			Total:    s.Total.FormatFixed(2),
		})
	}
	base := routePath(app, nameHub)
	renderPage(app, w, r, fragments.Page{
		Title:   "Invoices",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Invoices"}},
		Sidebar: invoiceSidebar(app, "", 0),
		Main: fragments.HubPage(fragments.HubView{
			Tab:            tab,
			QuotHref:       base + "?tab=quotations",
			DraftsHref:     base + "?tab=drafts",
			PostedHref:     base + "?tab=posted",
			CancelHref:     base + "?tab=cancelled",
			CreateHref:     routePath(app, nameDraftCreate),
			CreateQuotHref: routePath(app, nameQuotationCreate),
			Action:         base,
			Query:          q,
			Rows:           rows,
		}),
	})
}

func customerLabel(app *core.App, r *http.Request, cid int64) string {
	if fn, ok := app.GetItem[customer.CustomerDisplayNameFunc]("customer", "services", "display_name"); ok && fn != nil {
		if name := fn(r.Context(), cid); name != "" {
			return name
		}
	}
	return fmt.Sprintf("Customer #%d", cid)
}

func draftCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Draft Invoice",
		Sidebar: invoiceSidebar(app, "", 0),
		Modal:   !wantsDocument(r),
		Main: fragments.InvoiceForm(fragments.InvoiceFormView{
			Title:          "New Draft Invoice",
			Action:         routePath(app, nameDraftCreateSub),
			Submit:         "Create Draft",
			Cancel:         routePath(app, nameHub),
			CustomerPicker: "/dashboard/customers/pick",
			Datetime:       time.Now().UTC().Format(time.RFC3339),
			LinesJSON:      "[]",
		}),
	})
}

func draftCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	handleDocCreate(app, w, r, "draft")
}

func quotationCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Quotation",
		Sidebar: invoiceSidebar(app, "", 0),
		Modal:   !wantsDocument(r),
		Main: fragments.InvoiceForm(fragments.InvoiceFormView{
			Title:          "New Quotation",
			Action:         routePath(app, nameQuotationCreateSub),
			Submit:         "Create Quotation",
			Cancel:         routePath(app, nameHub) + "?tab=quotations",
			CustomerPicker: "/dashboard/customers/pick",
			Datetime:       time.Now().UTC().Format(time.RFC3339),
			LinesJSON:      "[]",
		}),
	})
}

func quotationCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	handleDocCreate(app, w, r, "quotation")
}

func handleDocCreate(app *core.App, w http.ResponseWriter, r *http.Request, kind string) {
	_ = r.ParseForm()
	cid := parsePositiveInt64(r.FormValue("customer_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	action := routePath(app, nameDraftCreateSub)
	cancel := routePath(app, nameHub)
	title := "New Draft Invoice"
	if kind == "quotation" {
		action = routePath(app, nameQuotationCreateSub)
		cancel = routePath(app, nameHub) + "?tab=quotations"
		title = "New Quotation"
	}
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   title,
			Sidebar: invoiceSidebar(app, "", 0),
			Main: fragments.InvoiceForm(fragments.InvoiceFormView{
				Title:          title,
				Action:         action,
				Submit:         "Create",
				Cancel:         cancel,
				Error:          msg,
				CustomerID:     r.FormValue("customer_id"),
				CustomerPicker: "/dashboard/customers/pick",
				Number:         r.FormValue("number"),
				Reference:      r.FormValue("reference"),
				Datetime:       dtStr,
				Remarks:        r.FormValue("remarks"),
				LinesJSON:      linesRaw,
			}),
		})
	}
	if cid <= 0 {
		renderErr("Customer is required.")
		return
	}
	dt, err := time.Parse(time.RFC3339, dtStr)
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	var lines []LineInput
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil || len(lines) == 0 {
		renderErr("At least one valid line JSON is required.")
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "handleDocCreate pool", err)
		return
	}
	id, err := createInvoiceDoc(r.Context(), app, pool, kind, InvoiceInput{
		CustomerID: cid,
		Datetime:   dt,
		Number:     r.FormValue("number"),
		Reference:  r.FormValue("reference"),
		Remarks:    r.FormValue("remarks"),
		Lines:      lines,
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	dest := routePath(app, nameDraftDetail, "id", strconv.FormatInt(id, 10))
	if kind == "quotation" {
		dest = routePath(app, nameQuotationDetail, "id", strconv.FormatInt(id, 10))
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

func draftDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var num, ref, rem string
	var cid int64
	var dt time.Time
	var total formula.Decimal
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(d.number, '#' || d.id::text), COALESCE(d.reference, ''), COALESCE(d.remarks, ''), d.customer_id, d.datetime,
		       COALESCE((SELECT SUM(pre_tax_amount) FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = d.id), 0)
		FROM finance_invoices.draft_invoices d WHERE d.id = $1`, id).
		Scan(&num, &ref, &rem, &cid, &dt, &total)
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
		Crumbs:  []fragments.Crumb{{Label: "Invoices", Href: routePath(app, nameHub)}, {Label: num}},
		Sidebar: invoiceSidebar(app, KindDraft, id),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:      num,
			Number:     num,
			Customer:   customerLabel(app, r, cid),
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

func quotationDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "quotationDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var num, ref, rem string
	var cid int64
	var dt time.Time
	var total formula.Decimal
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(q.number, '#' || q.id::text), COALESCE(q.reference, ''), COALESCE(q.remarks, ''), q.customer_id, q.datetime,
		       COALESCE((SELECT SUM(pre_tax_amount) FROM finance_invoices.quotation_invoice_lines WHERE quotation_invoice_id = q.id), 0)
		FROM finance_invoices.quotation_invoices q WHERE q.id = $1`, id).
		Scan(&num, &ref, &rem, &cid, &dt, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "quotationDetailPage query", err)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title:   num,
		Crumbs:  []fragments.Crumb{{Label: "Invoices", Href: routePath(app, nameHub) + "?tab=quotations"}, {Label: num}},
		Sidebar: invoiceSidebar(app, KindQuotation, id),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:     num,
			Number:    num,
			Customer:  customerLabel(app, r, cid),
			Date:      dt.Format("2006-01-02 15:04"),
			Reference: ref,
			Remarks:   rem,
			Total:     total.FormatFixed(2),
			PDFHref:   routePath(app, nameQuotationPDF, "id", idStr),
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
	var cid int64
	var dt time.Time
	err = pool.QueryRow(r.Context(), `
		SELECT COALESCE(number, ''), COALESCE(reference, ''), COALESCE(remarks, ''), customer_id, datetime
		FROM finance_invoices.draft_invoices WHERE id = $1`, id).Scan(&num, &ref, &rem, &cid, &dt)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "draftEditForm query", err)
		return
	}
	rows, _ := pool.Query(r.Context(), `SELECT COALESCE(product_id, 0), rate, quantity, variable_values, COALESCE(remarks, '') FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = $1 ORDER BY id`, id)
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
		Title:   "Edit Draft Invoice",
		Sidebar: invoiceSidebar(app, KindDraft, id),
		Modal:   !wantsDocument(r),
		Main: fragments.InvoiceForm(fragments.InvoiceFormView{
			Title:          "Edit Draft Invoice",
			Action:         routePath(app, nameDraftEditSub, "id", idStr),
			Submit:         "Save",
			Cancel:         routePath(app, nameDraftDetail, "id", idStr),
			CustomerID:     strconv.FormatInt(cid, 10),
			CustomerPicker: "/dashboard/customers/pick",
			Number:         num,
			Reference:      ref,
			Datetime:       dt.UTC().Format(time.RFC3339),
			Remarks:        rem,
			LinesJSON:      string(lb),
		}),
	})
}

func draftEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := strconv.FormatInt(id, 10)
	_ = r.ParseForm()
	cid := parsePositiveInt64(r.FormValue("customer_id"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Edit Draft Invoice",
			Sidebar: invoiceSidebar(app, KindDraft, id),
			Main: fragments.InvoiceForm(fragments.InvoiceFormView{
				Title:          "Edit Draft Invoice",
				Action:         routePath(app, nameDraftEditSub, "id", idStr),
				Submit:         "Save",
				Cancel:         routePath(app, nameDraftDetail, "id", idStr),
				Error:          msg,
				CustomerID:     r.FormValue("customer_id"),
				CustomerPicker: "/dashboard/customers/pick",
				Number:         r.FormValue("number"),
				Reference:      r.FormValue("reference"),
				Datetime:       dtStr,
				Remarks:        r.FormValue("remarks"),
				LinesJSON:      linesRaw,
			}),
		})
	}
	if cid <= 0 {
		renderErr("Customer is required.")
		return
	}
	dt, err := time.Parse(time.RFC3339, dtStr)
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	var lines []LineInput
	if err := json.Unmarshal([]byte(linesRaw), &lines); err != nil || len(lines) == 0 {
		renderErr("At least one valid line JSON is required.")
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "draftEditSubmit pool", err)
		return
	}
	if err := updateInvoiceDoc(r.Context(), app, pool, "draft", id, InvoiceInput{
		CustomerID: cid,
		Datetime:   dt,
		Number:     r.FormValue("number"),
		Reference:  r.FormValue("reference"),
		Remarks:    r.FormValue("remarks"),
		Lines:      lines,
	}); err != nil {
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
		Modal:   !wantsDocument(r),
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Delete Draft Invoice",
			Message: "Delete this draft invoice?",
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
		Title:   "Post Invoice",
		Sidebar: invoiceSidebar(app, KindDraft, parsePositiveInt64(idStr)),
		Modal:   !wantsDocument(r),
		Main: fragments.ConfirmForm(fragments.ConfirmFormView{
			Title:   "Post Invoice",
			Message: "Post this draft invoice to the General Ledger?",
			Action:  routePath(app, nameDraftPostSub, "id", idStr),
			Submit:  "Post Invoice",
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
	postedID, err := postDraftInvoice(r.Context(), app, pool, id)
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Post Invoice",
			Sidebar: invoiceSidebar(app, KindDraft, id),
			Main: fragments.ConfirmForm(fragments.ConfirmFormView{
				Title:   "Post Invoice",
				Message: "Post this draft invoice to the General Ledger?",
				Action:  routePath(app, nameDraftPostSub, "id", r.PathValue("id")),
				Submit:  "Post Invoice",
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
	var cid, jeID int64
	var dt time.Time
	var total formula.Decimal
	err = pool.QueryRow(r.Context(), `
		SELECT p.number, COALESCE(p.reference, ''), COALESCE(p.remarks, ''), p.customer_id, p.datetime, p.journal_entry_id,
		       COALESCE((SELECT SUM(pre_tax_amount) FROM finance_invoices.posted_invoice_lines WHERE posted_invoice_id = p.id), 0)
		FROM finance_invoices.posted_invoices p WHERE p.id = $1`, id).
		Scan(&num, &ref, &rem, &cid, &dt, &jeID, &total)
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
		Crumbs:  []fragments.Crumb{{Label: "Invoices", Href: routePath(app, nameHub) + "?tab=posted"}, {Label: num}},
		Sidebar: invoiceSidebar(app, KindPosted, id),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:      num,
			Number:     num,
			Customer:   customerLabel(app, r, cid),
			Date:       dt.Format("2006-01-02 15:04"),
			Reference:  ref,
			Remarks:    rem,
			Total:      total.FormatFixed(2),
			PDFHref:    routePath(app, namePostedPDF, "id", idStr),
			PayHref:    routePath(app, namePostedPay, "id", idStr),
			CancelHref: routePath(app, namePostedCancel, "id", idStr),
			EntryHref:  fmt.Sprintf("/dashboard/finance/journal-entries/%d", jeID),
			EntryID:    strconv.FormatInt(jeID, 10),
		}),
	})
}

func postedCancelForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Cancel Invoice",
		Sidebar: invoiceSidebar(app, KindPosted, parsePositiveInt64(idStr)),
		Modal:   !wantsDocument(r),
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
	_ = r.ParseForm()
	id := parsePositiveInt64(r.PathValue("id"))
	cancelledID, err := cancelPostedInvoice(r.Context(), app, pool, id, r.FormValue("reason"))
	if err != nil {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Cancel Invoice",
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

func postedPayForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	renderPage(app, w, r, fragments.Page{
		Title:   "Record Payment",
		Sidebar: invoiceSidebar(app, KindPosted, parsePositiveInt64(idStr)),
		Modal:   !wantsDocument(r),
		Main: fragments.PayForm(fragments.PayFormView{
			Title:    "Record Payment",
			Action:   routePath(app, namePostedPaySub, "id", idStr),
			Cancel:   routePath(app, namePostedDetail, "id", idStr),
			Datetime: time.Now().UTC().Format(time.RFC3339),
		}),
	})
}

func postedPaySubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id := parsePositiveInt64(r.PathValue("id"))
	idStr := strconv.FormatInt(id, 10)
	_ = r.ParseForm()
	amtStr := strings.TrimSpace(r.FormValue("amount"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "Record Payment",
			Sidebar: invoiceSidebar(app, KindPosted, id),
			Main: fragments.PayForm(fragments.PayFormView{
				Title:    "Record Payment",
				Action:   routePath(app, namePostedPaySub, "id", idStr),
				Cancel:   routePath(app, namePostedDetail, "id", idStr),
				Error:    msg,
				Amount:   amtStr,
				Datetime: dtStr,
			}),
		})
	}
	amt, err := formula.ParseDecimal(amtStr)
	if err != nil || amt.Sign() <= 0 {
		renderErr("Amount must be a positive decimal.")
		return
	}
	dt, err := time.Parse(time.RFC3339, dtStr)
	if err != nil {
		renderErr("Date & Time must be valid RFC3339.")
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "postedPaySubmit pool", err)
		return
	}
	if _, err := payPostedInvoice(r.Context(), app, pool, id, amt, dt); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, routePath(app, namePostedDetail, "id", idStr), http.StatusSeeOther)
}

func cancelledDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "cancelledDetailPage pool", err)
		return
	}
	id := parsePositiveInt64(r.PathValue("id"))
	var num, ref, rem string
	var cid, cnID int64
	var dt time.Time
	var total formula.Decimal
	err = pool.QueryRow(r.Context(), `
		SELECT c.number, COALESCE(c.reference, ''), COALESCE(c.remarks, ''), c.customer_id, c.datetime, c.credit_note_id,
		       COALESCE((SELECT SUM(pre_tax_amount) FROM finance_invoices.cancelled_invoice_lines WHERE cancelled_invoice_id = c.id), 0)
		FROM finance_invoices.cancelled_invoices c WHERE c.id = $1`, id).
		Scan(&num, &ref, &rem, &cid, &dt, &cnID, &total)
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
		Crumbs:  []fragments.Crumb{{Label: "Invoices", Href: routePath(app, nameHub) + "?tab=cancelled"}, {Label: num}},
		Sidebar: invoiceSidebar(app, KindCancelled, id),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:      num + " (Cancelled)",
			Number:     num,
			Customer:   customerLabel(app, r, cid),
			Date:       dt.Format("2006-01-02 15:04"),
			Reference:  ref,
			Remarks:    rem,
			Total:      total.FormatFixed(2),
			PDFHref:    routePath(app, nameCancelledPDF, "id", idStr),
			CreditHref: fmt.Sprintf("/dashboard/finance-credit-notes/c/%d", cnID),
			CreditID:   strconv.FormatInt(cnID, 10),
		}),
	})
}

func draftPDF(app *core.App, w http.ResponseWriter, r *http.Request) {
	serveInvoicePDF(app, w, r, "drafts", parsePositiveInt64(r.PathValue("id")))
}

func quotationPDF(app *core.App, w http.ResponseWriter, r *http.Request) {
	serveInvoicePDF(app, w, r, "quotations", parsePositiveInt64(r.PathValue("id")))
}

func postedPDF(app *core.App, w http.ResponseWriter, r *http.Request) {
	serveInvoicePDF(app, w, r, "posted", parsePositiveInt64(r.PathValue("id")))
}

func cancelledPDF(app *core.App, w http.ResponseWriter, r *http.Request) {
	serveInvoicePDF(app, w, r, "cancelled", parsePositiveInt64(r.PathValue("id")))
}

func serveInvoicePDF(app *core.App, w http.ResponseWriter, r *http.Request, tab string, id int64) {
	pdf, num, err := buildInvoicePDFBytes(r, app, tab, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "serveInvoicePDF", err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s.pdf"`, num))
	_, _ = w.Write(pdf)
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
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, id := range ids {
		pdf, num, err := buildInvoicePDFBytes(r, app, tab, id)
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
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="invoices-%s.zip"`, tab))
	_, _ = w.Write(buf.Bytes())
}

func buildInvoicePDFBytes(r *http.Request, app *core.App, tab string, id int64) ([]byte, string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return nil, "", err
	}
	var tmplSrc string
	_ = pool.QueryRow(r.Context(), `SELECT COALESCE(invoice_pdf_template, '') FROM finance_invoices.invoice_preferences WHERE id = 1`).Scan(&tmplSrc)

	var headerSQL, linesSQL, title string
	switch tab {
	case "quotations":
		title = "Quotation"
		headerSQL = `SELECT COALESCE(number, '#' || id::text), datetime, customer_id, COALESCE(reference, '') FROM finance_invoices.quotation_invoices WHERE id = $1`
		linesSQL = `SELECT product_name, quantity, rate, pre_tax_amount FROM finance_invoices.quotation_invoice_lines WHERE quotation_invoice_id = $1 ORDER BY id`
	case "posted":
		title = "Invoice"
		headerSQL = `SELECT number, datetime, customer_id, COALESCE(reference, '') FROM finance_invoices.posted_invoices WHERE id = $1`
		linesSQL = `SELECT product_name, quantity, rate, pre_tax_amount FROM finance_invoices.posted_invoice_lines WHERE posted_invoice_id = $1 ORDER BY id`
	case "cancelled":
		title = "Cancelled Invoice"
		headerSQL = `SELECT number, datetime, customer_id, COALESCE(reference, '') FROM finance_invoices.cancelled_invoices WHERE id = $1`
		linesSQL = `SELECT product_name, quantity, rate, pre_tax_amount FROM finance_invoices.cancelled_invoice_lines WHERE cancelled_invoice_id = $1 ORDER BY id`
	default:
		title = "Draft Invoice"
		headerSQL = `SELECT COALESCE(number, '#' || id::text), datetime, customer_id, COALESCE(reference, '') FROM finance_invoices.draft_invoices WHERE id = $1`
		linesSQL = `SELECT product_name, quantity, rate, pre_tax_amount FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = $1 ORDER BY id`
	}

	var num, ref string
	var dt time.Time
	var cid int64
	if err := pool.QueryRow(r.Context(), headerSQL, id).Scan(&num, &dt, &cid, &ref); err != nil {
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
	pdf, err := renderInvoicePDF(r.Context(), tmplSrc, pdfData{
		Title:           title,
		Number:          num,
		Date:            dt.Format("2006-01-02"),
		Customer:        customerLabel(app, r, cid),
		Reference:       ref,
		Lines:           lines,
		Subtotal:        sub.FormatFixed(2),
		TaxTotal:        "0.00",
		GrandTotal:      sub.FormatFixed(2),
		GrandTotalWords: formatGrandTotalWords(sub),
	})
	return pdf, num, err
}
