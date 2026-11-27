package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	customer "github.com/lariv-in/lariv/plugins/customer/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	"github.com/lariv-in/lariv/plugins/finance_payments/lib/fragments"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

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
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Shell(app, ctx, fragments.PageFrom(ctx)))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Nav(fragments.PageFrom(ctx)))
}

func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

func wantsDocument(r *http.Request) bool {
	if r.Method == httplib.MethodQuery {
		return false
	}
	dest := r.Header.Get("Sec-Fetch-Dest")
	return dest == "" || dest == "document"
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if httplib.IsPartial(r) || !wantsDocument(r) {
		name = fragments.FragBody
	}
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
}

func renderFormError(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	page.Modal = false
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	var doc templ.Component
	if httplib.IsPartial(r) || !wantsDocument(r) {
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
	w.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = w.Write(buf.Bytes())
}

func accountingSidebar(app *core.App) templ.Component {
	items := collectAccountingSidebar(app)
	sec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range items {
		href, err := httplib.PathForKey(app, it.RouteKey)
		if err != nil || href == "" {
			continue
		}
		sec.Items = append(sec.Items, fragments.SidebarItem{
			Title:  it.Label,
			Href:   href,
			Active: it.Key == "payments",
		})
	}
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{sec}})
}

func parsePositiveInt64(raw string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func parseIDList(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	seen := map[int64]bool{}
	var out []int64
	for _, part := range strings.Split(raw, ",") {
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

func customerPaymentsPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	cid := parsePositiveInt64(r.PathValue("id"))
	if cid <= 0 {
		http.NotFound(w, r)
		return
	}
	renderPaymentsTable(app, w, r, cid)
}

func renderPaymentsTable(app *core.App, w http.ResponseWriter, r *http.Request, customerID int64) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "renderPaymentsTable pool", err)
		return
	}
	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
		page = p
	}
	size := 25
	where := "TRUE"
	var args []any
	if customerID > 0 {
		where = "customer_id = $1"
		args = append(args, customerID)
	}
	var total int
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM finance_payments.payments WHERE `+where, args...).Scan(&total); err != nil {
		internalError(w, "renderPaymentsTable count", err)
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
	rows, err := pool.Query(r.Context(),
		fmt.Sprintf(`SELECT id, number, customer_id, amount, datetime FROM finance_payments.payments WHERE %s ORDER BY id DESC LIMIT $%d OFFSET $%d`,
			where, len(args)+1, len(args)+2),
		append(args, size, offset)...,
	)
	if err != nil {
		internalError(w, "renderPaymentsTable query", err)
		return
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
			internalError(w, "renderPaymentsTable scan", err)
			return
		}
		raw = append(raw, rr)
		custIDs = append(custIDs, rr.cid)
	}

	custNames := map[int64]string{}
	if getCust, ok := app.GetItem[customer.GetCustomerFunc]("customer", "services", "get_customer"); ok && getCust != nil {
		for _, cid := range custIDs {
			if _, seen := custNames[cid]; !seen {
				if c, err := getCust(r.Context(), cid); err == nil {
					custNames[cid] = c.Name
				}
			}
		}
	}
	items := make([]fragments.PaymentRow, 0, len(raw))
	for _, rr := range raw {
		cname := custNames[rr.cid]
		if cname == "" {
			cname = fmt.Sprintf("Customer #%d", rr.cid)
		}
		items = append(items, fragments.PaymentRow{
			Href:     routePath(app, nameDetail, "id", strconv.FormatInt(rr.id, 10)),
			Number:   rr.num,
			Customer: cname,
			Amount:   rr.amt.FormatFixed(2),
			Date:     rr.dt.Format("2006-01-02 15:04"),
		})
	}
	base := routePath(app, nameList)
	if customerID > 0 {
		base = routePath(app, nameCustomerPayments, "id", strconv.FormatInt(customerID, 10))
	}
	var prev, next string
	if page > 1 {
		prev = fmt.Sprintf("%s?page=%d", base, page-1)
	}
	if page < pages {
		next = fmt.Sprintf("%s?page=%d", base, page+1)
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Payments",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Payments"}},
		Sidebar: accountingSidebar(app),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Payments",
			StorageKey: "finance-payments-list",
			Action:     base,
			CreateHref: routePath(app, nameCreate),
			Rows:       items,
			Page:       page,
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
	var rec PaymentRecord
	err = pool.QueryRow(r.Context(), `
		SELECT id, number, customer_id, amount, datetime, journal_entry_id
		FROM finance_payments.payments WHERE id = $1`, id).
		Scan(&rec.ID, &rec.Number, &rec.CustomerID, &rec.Amount, &rec.Datetime, &rec.JournalEntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "detailPage query", err)
		return
	}
	custName := fmt.Sprintf("Customer #%d", rec.CustomerID)
	if getCust, ok := app.GetItem[customer.GetCustomerFunc]("customer", "services", "get_customer"); ok && getCust != nil {
		if c, err := getCust(r.Context(), rec.CustomerID); err == nil {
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

	renderPage(app, w, r, fragments.Page{
		Title:   rec.Number,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Payments", Href: routePath(app, nameList)}, {Label: rec.Number}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:            rec.Number,
			Number:           rec.Number,
			CustomerName:     custName,
			CustomerHref:     fmt.Sprintf("/dashboard/finance/customers/%d", rec.CustomerID),
			Amount:           rec.Amount.FormatFixed(2),
			Date:             rec.Datetime.Format("2006-01-02 15:04"),
			Taxes:            strings.Join(taxLabels, ", "),
			JournalEntryHref: fmt.Sprintf("/dashboard/finance/journal-entries/%d", rec.JournalEntryID),
			JournalEntryID:   strconv.FormatInt(rec.JournalEntryID, 10),
		}),
	})
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, fragments.Page{
		Title:   "New Payment",
		Sidebar: accountingSidebar(app),
		Modal:   !wantsDocument(r),
		Main: fragments.PaymentForm(fragments.FormView{
			Title:          "New Payment",
			Action:         routePath(app, nameCreateSubmit),
			Cancel:         routePath(app, nameList),
			CustomerID:     r.URL.Query().Get("CustomerID"),
			CustomerPicker: "/dashboard/customers/pick",
			Datetime:       time.Now().UTC().Format(time.RFC3339),
			TaxPicker:      "/dashboard/finance-taxes/multi-select?multi=1",
			JournalPicker:  "/dashboard/finance/journals/select",
			LinesJSON:      "[]",
		}),
	})
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	cid := parsePositiveInt64(r.FormValue("customer_id"))
	amtStr := strings.TrimSpace(r.FormValue("amount"))
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	taxIDs := parseIDList(r.FormValue("tax_ids"))
	jid := parsePositiveInt64(r.FormValue("journal_id"))
	linesRaw := strings.TrimSpace(r.FormValue("lines"))

	renderErr := func(msg string) {
		renderFormError(app, w, r, fragments.Page{
			Title:   "New Payment",
			Sidebar: accountingSidebar(app),
			Main: fragments.PaymentForm(fragments.FormView{
				Title:          "New Payment",
				Action:         routePath(app, nameCreateSubmit),
				Cancel:         routePath(app, nameList),
				Error:          msg,
				CustomerID:     r.FormValue("customer_id"),
				CustomerPicker: "/dashboard/customers/pick",
				Amount:         amtStr,
				Datetime:       dtStr,
				TaxIDs:         r.FormValue("tax_ids"),
				TaxPicker:      "/dashboard/finance-taxes/multi-select?multi=1",
				JournalID:      r.FormValue("journal_id"),
				JournalPicker:  "/dashboard/finance/journals/select",
				LinesJSON:      linesRaw,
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
	dt, err := time.Parse(time.RFC3339, dtStr)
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
		CustomerID:   cid,
		Amount:       amt,
		Datetime:     dt,
		TaxIDs:       taxIDs,
		JournalID:    jid,
		JournalLines: lines,
	})
	if err != nil {
		renderErr(err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		internalError(w, "createSubmit commit", err)
		return
	}
	http.Redirect(w, r, routePath(app, nameDetail, "id", strconv.FormatInt(payID, 10)), http.StatusSeeOther)
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_payments: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}
