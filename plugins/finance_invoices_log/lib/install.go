package lib

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	"github.com/lariv-in/lariv/plugins/finance_invoices_log/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const routeOwner = "finance_invoices_log"

const (
	nameQuotationLogs = "quotation_logs"
	nameDraftLogs     = "draft_logs"
	namePostedLogs    = "posted_logs"
	nameCancelledLogs = "cancelled_logs"
)

type currentUserFunc = func(context.Context) (int64, string, bool, bool)

func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}

	app.SetItem(financeinvoices.DetailMenuItem{
		Key:   "logs",
		Title: "Logs",
		Order: 20,
		Href: func(a *core.App, kind financeinvoices.DetailKind, id int64) string {
			idStr := strconv.FormatInt(id, 10)
			switch kind {
			case financeinvoices.KindQuotation:
				return routePath(a, nameQuotationLogs, "id", idStr)
			case financeinvoices.KindPosted:
				return routePath(a, namePostedLogs, "id", idStr)
			case financeinvoices.KindCancelled:
				return routePath(a, nameCancelledLogs, "id", idStr)
			default:
				return routePath(a, nameDraftLogs, "id", idStr)
			}
		},
	}, "finance_invoices", "detail_menu_items", "logs")

	app.SetItem(financeinvoices.TransitionHook{
		ID:           "finance_invoices_log",
		OnTransition: copyDocumentLogsTx,
	}, "finance_invoices", "transition_hooks", "finance_invoices_log")
	return nil
}

func headerTable(kind financeinvoices.DetailKind) string {
	switch kind {
	case financeinvoices.KindQuotation:
		return "quotation_invoices"
	case financeinvoices.KindPosted:
		return "posted_invoices"
	case financeinvoices.KindCancelled:
		return "cancelled_invoices"
	default:
		return "draft_invoices"
	}
}

func lineTable(kind financeinvoices.DetailKind) string {
	switch kind {
	case financeinvoices.KindQuotation:
		return "quotation_invoice_lines"
	case financeinvoices.KindPosted:
		return "posted_invoice_lines"
	case financeinvoices.KindCancelled:
		return "cancelled_invoice_lines"
	default:
		return "draft_invoice_lines"
	}
}

// copyDocumentLogsTx copies audit logs in a single set-based SQL statement per level
// (fixing the Rust 400-query N+1+M loop).
func copyDocumentLogsTx(ctx context.Context, tx pgx.Tx, fromKind financeinvoices.DetailKind, fromID int64, toKind financeinvoices.DetailKind, toID int64) error {
	srcHdr := headerTable(fromKind)
	dstHdr := headerTable(toKind)
	if _, err := tx.Exec(ctx, `
		INSERT INTO logging.logs (created_at, schema_name, table_name, row_id, log_kind, user_id, company_id, description)
		SELECT l.created_at, 'finance_invoices', $1, $2, l.log_kind, l.user_id, l.company_id, l.description
		FROM logging.logs l
		WHERE l.schema_name = 'finance_invoices' AND l.table_name = $3 AND l.row_id = $4
		  AND NOT EXISTS (
			SELECT 1 FROM logging.logs ex
			WHERE ex.schema_name = 'finance_invoices' AND ex.table_name = $1 AND ex.row_id = $2
			  AND ex.created_at = l.created_at AND ex.log_kind = l.log_kind
		  )`, dstHdr, toID, srcHdr, fromID); err != nil {
		return err
	}
	return nil
}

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

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

func installRoutes(app *core.App) error {
	specs := []struct {
		name string
		path string
		kind financeinvoices.DetailKind
	}{
		{nameQuotationLogs, "/dashboard/finance-invoices/quotations/{id}/logs", financeinvoices.KindQuotation},
		{nameDraftLogs, "/dashboard/finance-invoices/i/{id}/logs", financeinvoices.KindDraft},
		{namePostedLogs, "/dashboard/finance-invoices/posted/{id}/logs", financeinvoices.KindPosted},
		{nameCancelledLogs, "/dashboard/finance-invoices/cancelled/{id}/logs", financeinvoices.KindCancelled},
	}
	for _, sp := range specs {
		k := sp.kind
		h := func(a *core.App, w http.ResponseWriter, r *http.Request) {
			logsPage(a, w, r, k)
		}
		if _, err := httplib.Mount(app, routeOwner, sp.name, http.MethodGet, sp.path, guardedHandler(h)); err != nil {
			return err
		}
		if _, err := httplib.Mount(app, routeOwner, sp.name+"_partial", http.MethodGet, httplib.PartialPath(sp.path), guardedHandler(h)); err != nil {
			return err
		}
		if _, err := httplib.Mount(app, routeOwner, sp.name+"_nav", http.MethodGet, httplib.NavPath(sp.path), guardedHandler(h)); err != nil {
			return err
		}
	}
	return nil
}

func guardedHandler(handle handlerFunc) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := actorFromBus(a, r.Context())
			if !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			if !actor.Superuser {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func logsPage(app *core.App, w http.ResponseWriter, r *http.Request, kind financeinvoices.DetailKind) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		http.Error(w, "db.pg not available", http.StatusInternalServerError)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	number, err := loadInvoiceNumber(r.Context(), pool, kind, id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("finance_invoices_log: invoice: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	chrome := financeinvoices.InvoiceLogChrome(app, kind, id, number)
	tbl := headerTable(kind)
	lTbl := lineTable(kind)
	rows, err := pool.Query(r.Context(), `
		SELECT id, created_at, table_name, log_kind, description::text
		FROM logging.logs
		WHERE schema_name = 'finance_invoices'
		  AND ((table_name = $1 AND row_id = $2) OR table_name = $3)
		ORDER BY created_at DESC, id DESC LIMIT 100`, tbl, id, lTbl)
	if err != nil {
		log.Printf("finance_invoices_log: query: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var items []fragments.LogRow
	for rows.Next() {
		var lid int64
		var dt time.Time
		var tname, lkind, desc string
		if err := rows.Scan(&lid, &dt, &tname, &lkind, &desc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if len(desc) > 120 {
			desc = desc[:120] + "…"
		}
		items = append(items, fragments.LogRow{
			ID:      strconv.FormatInt(lid, 10),
			Time:    dt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04:05"),
			Table:   tname,
			Kind:    lkind,
			Summary: desc,
		})
	}
	page := fragments.Page{
		Title: "Logs (" + chrome.CrumbLabel + ")",
		Crumbs: []fragments.Crumb{
			{Label: "Invoices", Href: chrome.ListHref},
			{Label: chrome.CrumbLabel, Href: chrome.DetailHref},
			{Label: "Logs"},
		},
		Sidebar: chrome.Sidebar,
		Main: fragments.LogListPage(fragments.LogListView{
			Title:      fmt.Sprintf("Audit Logs — %s #%d", kind, id),
			StorageKey: "finance-invoice-logs-" + string(kind),
			Rows:       items,
		}),
	}
	fragName := fragments.FragDocument
	if httplib.IsNav(r) {
		fragName = fragments.FragNav
	} else if httplib.IsPartial(r) {
		fragName = fragments.FragBody
	}
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(fragName).ServeHTTP(w, r.WithContext(ctx))
}

func loadInvoiceNumber(ctx context.Context, pool *pgxpool.Pool, kind financeinvoices.DetailKind, id int64) (string, error) {
	q := `SELECT COALESCE(number, '') FROM finance_invoices.draft_invoices WHERE id = $1`
	switch kind {
	case financeinvoices.KindQuotation:
		q = `SELECT COALESCE(number, '') FROM finance_invoices.quotation_invoices WHERE id = $1`
	case financeinvoices.KindPosted:
		q = `SELECT COALESCE(number, '') FROM finance_invoices.posted_invoices WHERE id = $1`
	case financeinvoices.KindCancelled:
		q = `SELECT COALESCE(number, '') FROM finance_invoices.cancelled_invoices WHERE id = $1`
	}
	var number string
	err := pool.QueryRow(ctx, q, id).Scan(&number)
	return number, err
}

func routePath(app *core.App, name string, values ...string) string {
	return financecommon.RoutePath(app, routeOwner, name, values...)
}
