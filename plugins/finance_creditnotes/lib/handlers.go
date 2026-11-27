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
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_creditnotes/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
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

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, page fragments.Page) {
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if httplib.IsPartial(r) {
		name = fragments.FragBody
	}
	ctx := fragments.WithPage(httplib.ContextWithApp(r.Context(), app), page)
	httplib.HTMLFragHandler(name).ServeHTTP(w, r.WithContext(ctx))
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
			Active: it.Key == "credit-notes",
		})
	}
	return fragments.Sidebar(fragments.SidebarView{Sections: []fragments.SidebarSection{sec}})
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "listPage pool", err)
		return
	}
	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
		page = p
	}
	size := 25
	var total int
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM finance_creditnotes.credit_notes`).Scan(&total); err != nil {
		internalError(w, "listPage count", err)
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
	rows, err := pool.Query(r.Context(), `
		SELECT id, credit_note_number, datetime, COALESCE(reason, '')
		FROM finance_creditnotes.credit_notes
		ORDER BY id DESC LIMIT $1 OFFSET $2`, size, offset)
	if err != nil {
		internalError(w, "listPage query", err)
		return
	}
	defer rows.Close()

	var items []fragments.CreditNoteRow
	for rows.Next() {
		var id int64
		var num, reason string
		var dt time.Time
		if err := rows.Scan(&id, &num, &dt, &reason); err != nil {
			internalError(w, "listPage scan", err)
			return
		}
		items = append(items, fragments.CreditNoteRow{
			Href:   routePath(app, nameDetail, "id", strconv.FormatInt(id, 10)),
			Number: num,
			Date:   dt.Format("2006-01-02 15:04"),
			Reason: reason,
		})
	}
	base := routePath(app, nameList)
	var prev, next string
	if page > 1 {
		prev = fmt.Sprintf("%s?page=%d", base, page-1)
	}
	if page < pages {
		next = fmt.Sprintf("%s?page=%d", base, page+1)
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Credit Notes",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Credit Notes"}},
		Sidebar: accountingSidebar(app),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Credit Notes",
			StorageKey: "finance-credit-notes-list",
			Action:     base,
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
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Credit Notes", Href: routePath(app, nameList)}, {Label: num}},
		Sidebar: accountingSidebar(app),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:              num,
			Number:             num,
			Date:               dt.Format("2006-01-02 15:04"),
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
