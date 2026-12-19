package lib

import (
	"context"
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
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_creditnotes/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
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

// renderPage picks FragDocument, FragNav, or FragBody from the request fetch mode and attaches page to ctx.
func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "Sec-Fetch-Dest")
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if httplib.IsPartial(r) {
		name = fragments.FragBody
	}
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
}

// resolveAccountingSidebarItem turns a bus SidebarItem into a fragments.SidebarItem,
// omitting items whose RouteKey cannot be resolved and opening dropdowns with an active child.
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
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{creditNotesAccountingSection(app)}})
}

func creditNoteRecordSidebar(app *core.App, id int64, number string) templ.Component {
	label := strings.TrimSpace(number)
	if label == "" {
		label = "#" + strconv.FormatInt(id, 10)
	}
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{
		{
			Title: "Credit note " + label,
			Items: []fragments.SidebarItem{{
				Title:  "Credit Note Detail",
				Href:   routePath(app, nameDetail, "id", strconv.FormatInt(id, 10)),
				Active: true,
			}},
		},
		creditNotesAccountingSection(app),
	}})
}

func creditNotesAccountingSection(app *core.App) fragments.SidebarSection {
	sec := fragments.SidebarSection{Title: "Accounting"}
	for _, it := range collectAccountingSidebar(app) {
		if resolved, ok := resolveAccountingSidebarItem(app, it, "credit-notes"); ok {
			sec.Items = append(sec.Items, resolved)
		}
	}
	return sec
}

// listPage serves the paginated, sortable, Lucene-filtered credit notes list.
// Invalid Lucene queries surface filterErr in the UI while keeping whereSQL as TRUE.
func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "listPage pool", err)
		return
	}
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "credit_note")
	if !ok || m == nil {
		internalError(w, "listPage model", errors.New("credit note model not found"))
		return
	}
	vals := financecommon.RequestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sortParam := strings.TrimSpace(vals.Get("sort"))
	page := financecommon.ParsePage(vals.Get("page"))
	size := financecommon.ParsePageSize(vals.Get("page_size"))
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
		internalError(w, "listPage count", err)
		return
	}
	pages := max((total+size-1)/size, 1)
	if page > pages {
		page = pages
	}
	offset := (page - 1) * size
	sortKey, sortExpr, sortDir := financecommon.ParseSort(vals.Get("sort"), map[string]string{
		"id":                   "id",
		"number":               "credit_note_number",
		"date":                 "datetime",
		"original_note_number": "COALESCE(original_note_number, '')",
		"original_note_date":   "original_note_date",
		"original_entry":       "reversed_journal_entry_id",
		"reversal_entry":       "journal_entry_id",
		"reason":               "COALESCE(reason, '')",
	}, "id", "desc")
	cols, enabledCols, _ := webcomponents.ParseColumns(vals.Get("columns"), []webcomponents.ColumnSpec{
		{Key: "number", Label: "Number"},
		{Key: "date", Label: "Date"},
		{Key: "original_note_number", Label: "Original Note #"},
		{Key: "original_note_date", Label: "Original Note Date"},
		{Key: "original_entry", Label: "Original entry"},
		{Key: "reversal_entry", Label: "Reversal entry"},
		{Key: "reason", Label: "Reason"},
	})
	orderDir := "DESC"
	if sortDir == "asc" {
		orderDir = "ASC"
	}
	orderBy := fmt.Sprintf("%s %s, id %s", sortExpr, orderDir, orderDir)
	if sortKey == "original_note_date" {
		orderBy = fmt.Sprintf("original_note_date %s NULLS LAST, id %s", orderDir, orderDir)
	} else if sortKey == "id" {
		orderBy = "id " + orderDir
	}
	rows, err := pool.Query(r.Context(), fmt.Sprintf(`
		SELECT id, credit_note_number, datetime, COALESCE(original_note_number, ''), original_note_date, COALESCE(reason, ''), journal_entry_id, reversed_journal_entry_id
		FROM finance_creditnotes.credit_notes
		WHERE %s
		ORDER BY %s LIMIT $%d OFFSET $%d`, whereSQL, orderBy, len(args)+1, len(args)+2), append(args, size, offset)...)
	if err != nil {
		internalError(w, "listPage query", err)
		return
	}
	defer rows.Close()

	var items []fragments.CreditNoteRow
	for rows.Next() {
		var id, jeID, revID int64
		var num, origNum, reason string
		var dt time.Time
		var origDate *time.Time
		if err := rows.Scan(&id, &num, &dt, &origNum, &origDate, &reason, &jeID, &revID); err != nil {
			internalError(w, "listPage scan", err)
			return
		}
		origDateStr := ""
		if origDate != nil {
			origDateStr = origDate.Format("2006-01-02")
		}
		items = append(items, fragments.CreditNoteRow{
			Href:               routePath(app, nameDetail, "id", strconv.FormatInt(id, 10)),
			Number:             num,
			Date:               dt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04"),
			OriginalNoteNumber: origNum,
			OriginalNoteDate:   origDateStr,
			Reason:             reason,
			OriginalEntry:      fmt.Sprintf("Entry #%d", revID),
			ReversalEntry:      fmt.Sprintf("Entry #%d", jeID),
		})
	}
	base := routePath(app, nameList)
	var prev, next string
	if page > 1 {
		prev = financecommon.PageSizeHref(base, vals, page-1, size)
	}
	if page < pages {
		next = financecommon.PageSizeHref(base, vals, page+1, size)
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Credit Notes",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Credit Notes"}},
		Sidebar: accountingSidebar(app),
		Main: fragments.ListPage(fragments.ListView{
			Title:                  "Credit Notes",
			StorageKey:             "finance-credit-notes-list",
			Action:                 base,
			Query:                  q,
			Schema:                 luceneSchema(app),
			Sort:                   sortParam,
			Error:                  filterErr,
			Columns:                cols,
			Enabled:                enabledCols,
			Rows:                   items,
			Page:                   page,
			PageSize:               size,
			Pages:                  pages,
			PrevHref:               prev,
			NextHref:               next,
			SortNumber:             financecommon.BuildSortHeader(base, vals, "Number", "number", sortKey, sortDir),
			SortDate:               financecommon.BuildSortHeader(base, vals, "Date", "date", sortKey, sortDir),
			SortOriginalNoteNumber: financecommon.BuildSortHeader(base, vals, "Original Note #", "original_note_number", sortKey, sortDir),
			SortOriginalNoteDate:   financecommon.BuildSortHeader(base, vals, "Original Note Date", "original_note_date", sortKey, sortDir),
			SortOriginalEntry:      financecommon.BuildSortHeader(base, vals, "Original entry", "original_entry", sortKey, sortDir),
			SortReversalEntry:      financecommon.BuildSortHeader(base, vals, "Reversal entry", "reversal_entry", sortKey, sortDir),
			SortReason:             financecommon.BuildSortHeader(base, vals, "Reason", "reason", sortKey, sortDir),
		}),
	})
}

// detailPage renders a read-only credit note detail view linking both its reversing and reversed journal entries.
func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "detailPage pool", err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	var num, reason, origNum string
	var dt time.Time
	var origDate *time.Time
	var jeID, revID int64
	err = pool.QueryRow(r.Context(), `
		SELECT credit_note_number, datetime, COALESCE(reason, ''), COALESCE(original_note_number, ''), original_note_date, journal_entry_id, reversed_journal_entry_id
		FROM finance_creditnotes.credit_notes WHERE id = $1`, id).
		Scan(&num, &dt, &reason, &origNum, &origDate, &jeID, &revID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internalError(w, "detailPage query", err)
		return
	}
	origDateStr := ""
	if origDate != nil {
		origDateStr = origDate.Format("2006-01-02")
	}
	renderPage(app, w, r, fragments.Page{
		Title:   num,
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Credit Notes", Href: routePath(app, nameList)}, {Label: "#" + strconv.FormatInt(id, 10)}},
		Sidebar: creditNoteRecordSidebar(app, id, num),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:              num,
			Number:             num,
			Date:               dt.In(usersLib.Location(app, r.Context())).Format("2006-01-02 15:04"),
			Reason:             reason,
			OriginalNoteNumber: origNum,
			OriginalNoteDate:   origDateStr,
			JournalEntryHref:   fmt.Sprintf("/dashboard/finance/journal-entries/%d", jeID),
			JournalEntryLabel:  fmt.Sprintf("Entry #%d", jeID),
			ReversedEntryHref:  fmt.Sprintf("/dashboard/finance/journal-entries/%d", revID),
			ReversedEntryLabel: fmt.Sprintf("Entry #%d", revID),
		}),
	})
}

func internalError(w http.ResponseWriter, action string, err error) {
	log.Printf("finance_creditnotes: %s: %v", action, err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}
