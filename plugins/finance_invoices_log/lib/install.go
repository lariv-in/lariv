package lib

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	"github.com/lariv-in/lariv/plugins/finance_invoices_log/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	logging "github.com/lariv-in/lariv/plugins/logging/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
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

// actorFromBus reads the effective authenticated user from users.current_user
// on the app bus without importing users session internals.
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

// Install registers the plugin's HTML fragments, audit-log routes, the "Logs"
// sidebar item on finance_invoices.detail_menu_items, and the transition hook
// on finance_invoices.transition_hooks.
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

// copyDocumentLogsTx copies header-table audit log rows from the source
// invoice document to the destination document in a single set-based INSERT
// per transition (replacing the Rust per-row loop). It upserts both table
// registrations in logging.log_tables and deduplicates by (created_at, log_kind).
// Line-table logs are not copied.
func copyDocumentLogsTx(ctx context.Context, tx pgx.Tx, fromKind financeinvoices.DetailKind, fromID int64, toKind financeinvoices.DetailKind, toID int64) error {
	srcHdr := headerTable(fromKind)
	dstHdr := headerTable(toKind)
	var srcTableID, dstTableID int16
	if err := tx.QueryRow(ctx, `
		INSERT INTO logging.log_tables (schema_name, table_name)
		VALUES ('finance_invoices', $1)
		ON CONFLICT (schema_name, table_name) DO UPDATE SET schema_name = EXCLUDED.schema_name
		RETURNING id`, srcHdr).Scan(&srcTableID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO logging.log_tables (schema_name, table_name)
		VALUES ('finance_invoices', $1)
		ON CONFLICT (schema_name, table_name) DO UPDATE SET schema_name = EXCLUDED.schema_name
		RETURNING id`, dstHdr).Scan(&dstTableID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO logging.logs (created_at, table_id, row_id, log_kind, user_id, company_id, description)
		SELECT l.created_at, $1, $2, l.log_kind, l.user_id, l.company_id, l.description
		FROM logging.logs l
		WHERE l.table_id = $3 AND l.row_id = $4
		  AND NOT EXISTS (
			SELECT 1 FROM logging.logs ex
			WHERE ex.table_id = $1 AND ex.row_id = $2
			  AND ex.created_at = l.created_at AND ex.log_kind = l.log_kind
		  )`, dstTableID, toID, srcTableID, fromID); err != nil {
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
	return fragments.Shell(app, ctx, fragments.PageFrom(ctx))
}

func renderNav(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Nav(fragments.PageFrom(ctx))
}

func renderBody(_ *core.App, ctx context.Context) templ.Component {
	return fragments.Body(fragments.PageFrom(ctx))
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
		if _, err := httplib.Mount(app, routeOwner, sp.name+"_query", httplib.MethodQuery, sp.path, guardedHandler(h)); err != nil {
			return err
		}
		if _, err := httplib.Mount(app, routeOwner, sp.name+"_partial", http.MethodGet, httplib.PartialPath(sp.path), guardedHandler(h)); err != nil {
			return err
		}
		if _, err := httplib.Mount(app, routeOwner, sp.name+"_query_partial", httplib.MethodQuery, httplib.PartialPath(sp.path), guardedHandler(h)); err != nil {
			return err
		}
		if _, err := httplib.Mount(app, routeOwner, sp.name+"_nav", http.MethodGet, httplib.NavPath(sp.path), guardedHandler(h)); err != nil {
			return err
		}
	}
	return nil
}

// guardedHandler wraps handle with users.guards.auth and enforces that an
// authenticated superuser is active on the request context (returning 401 when
// unauthenticated and 403 for non-superusers).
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

var invoiceLogColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "when", Label: "Time"},
	{Key: "table", Label: "Table"},
	{Key: "kind", Label: "Action"},
	{Key: "user", Label: "User"},
}

func invoiceLogRouteName(kind financeinvoices.DetailKind) string {
	switch kind {
	case financeinvoices.KindQuotation:
		return nameQuotationLogs
	case financeinvoices.KindPosted:
		return namePostedLogs
	case financeinvoices.KindCancelled:
		return nameCancelledLogs
	default:
		return nameDraftLogs
	}
}

func invoiceLogHref(base, query, sort string, page int, columns string, pageSize int) string {
	vals := url.Values{}
	if query != "" {
		vals.Set("q", query)
	}
	if sort != "" && sort != "CreatedAt DESC" {
		vals.Set("sort", sort)
	}
	if columns != "" {
		vals.Set("columns", columns)
	}
	return webcomponents.PageSizeHref(base, vals, page, pageSize)
}

func invoiceLogSortLink(base, query, currentSort, field, label, columns string, pageSize int) fragments.SortHeader {
	dir := ""
	nextSort := field + " ASC"
	if currentSort == field+" ASC" {
		dir = "asc"
		nextSort = field + " DESC"
	} else if currentSort == field+" DESC" {
		dir = "desc"
		nextSort = field + " ASC"
	}
	return fragments.SortHeader{
		Label: label,
		Dir:   dir,
		Href:  invoiceLogHref(base, query, nextSort, 1, columns, pageSize),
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
	model, err := logging.Model(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	schema, err := model.LuceneSchema()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	chrome := financeinvoices.InvoiceLogChrome(app, kind, id, number)
	base, err := httplib.Path(app, routeOwner, invoiceLogRouteName(kind), strconv.FormatInt(id, 10))
	if err != nil || base == "" {
		base = r.URL.Path
	}

	vals := webcomponents.SelectedLinesValues(r)
	query := strings.TrimSpace(vals.Get("q"))
	sort := logging.NormalizeSort(vals.Get("sort"))
	pageNum := webcomponents.ParsePage(vals.Get("page"))
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), invoiceLogColumnSpecs)

	tbl := headerTable(kind)
	lTbl := lineTable(kind)
	schemaField, _ := model.Field("schema_name")
	tableField, _ := model.Field("table_name")
	rowField, _ := model.Field("row_id")
	// Scope matches header logs for the requested invoice id plus logs belonging
	// to the kind's line table (note: the line-table branch is not currently
	// filtered by row_id or invoice id).
	scope := pgdb.And(
		pgdb.Eq(schemaField, "finance_invoices"),
		pgdb.Or(
			pgdb.And(pgdb.Eq(tableField, tbl), pgdb.Eq(rowField, id)),
			pgdb.Eq(tableField, lTbl),
		),
	)

	res, err := logging.LoadLogs(r.Context(), app, pool, logging.ListFilter{
		Query:          query,
		Sort:           sort,
		Page:           pageNum,
		PageSize:       pageSize,
		Extra:          []pgdb.Expr{scope},
		EnabledColumns: colEnabled,
	})

	var errMsg string
	if err != nil {
		if validation, ok := errors.AsType[logging.ValidationError](err); ok {
			errMsg = validation.Error()
		} else {
			log.Printf("finance_invoices_log: query: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	wantUser := len(colEnabled) == 0 || colEnabled["user"]
	var names map[int64]string
	if wantUser {
		userIDs := make([]*int64, len(res.Logs))
		for i, entry := range res.Logs {
			userIDs[i] = entry.UserID
		}
		var uErr error
		names, uErr = logging.LookupUserNames(r.Context(), pool, userIDs)
		if uErr != nil {
			log.Printf("finance_invoices_log: lookup user names: %v", uErr)
			names = map[int64]string{}
		}
	}

	loc := usersLib.Location(app, r.Context())
	items := make([]fragments.LogRow, 0, len(res.Logs))
	for _, entry := range res.Logs {
		lidStr := strconv.FormatInt(entry.ID, 10)
		href, hErr := httplib.Path(app, "logging", "detail", lidStr)
		if hErr != nil || href == "" {
			href = "/dashboard/logs/" + lidStr
		}
		userLabel := ""
		if wantUser && entry.UserID != nil {
			if name, ok := names[*entry.UserID]; ok && name != "" {
				userLabel = name
			} else {
				userLabel = strconv.FormatInt(*entry.UserID, 10)
			}
		}
		items = append(items, fragments.LogRow{
			ID:    lidStr,
			Href:  href,
			Time:  entry.CreatedAt.In(loc).Format("2006-01-02 15:04:05"),
			Table: entry.TableName,
			Kind:  string(entry.LogKind),
			User:  userLabel,
		})
	}

	listView := fragments.LogListView{
		Title:        fmt.Sprintf("Audit Logs — %s #%d", kind, id),
		StorageKey:   "finance-invoice-logs-" + string(kind),
		FilterAction: base,
		Query:        query,
		Schema:       schema,
		Sort:         res.Sort,
		Error:        errMsg,
		Columns:      colOpts,
		Enabled:      colEnabled,
		Rows:         items,
		Page:         max(res.Page, 1),
		PageSize:     pageSize,
		Pages:        max(res.Pages, 1),
		SortWhen:     invoiceLogSortLink(base, query, res.Sort, "CreatedAt", "Time", colEncoded, pageSize),
		SortTable:    invoiceLogSortLink(base, query, res.Sort, "TableName", "Table", colEncoded, pageSize),
		SortKind:     invoiceLogSortLink(base, query, res.Sort, "LogKind", "Action", colEncoded, pageSize),
	}
	if res.Page > 1 {
		listView.PrevHref = invoiceLogHref(base, query, res.Sort, res.Page-1, colEncoded, pageSize)
	}
	if res.Page < res.Pages {
		listView.NextHref = invoiceLogHref(base, query, res.Sort, res.Page+1, colEncoded, pageSize)
	}

	page := fragments.Page{
		Title: "Logs (" + chrome.CrumbLabel + ")",
		Crumbs: []fragments.Crumb{
			{Label: "Invoices", Href: chrome.ListHref},
			{Label: chrome.CrumbLabel, Href: chrome.DetailHref},
			{Label: "Logs"},
		},
		Sidebar: chrome.Sidebar,
		Main:    fragments.LogListPage(listView),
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
