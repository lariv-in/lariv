package lib

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

func requestValues(r *http.Request) url.Values {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.URL.Query()
	}
	if r.Method == httplib.MethodQuery {
		ct := r.Header.Get("Content-Type")
		if strings.HasPrefix(ct, "multipart/form-data") {
			if mr, err := r.MultipartReader(); err == nil {
				vals := url.Values{}
				for {
					p, err := mr.NextPart()
					if err == io.EOF {
						break
					}
					if err != nil {
						break
					}
					b, _ := io.ReadAll(io.LimitReader(p, 1<<20))
					vals.Add(p.FormName(), string(b))
					_ = p.Close()
				}
				return vals
			}
		}
		if body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)); err == nil {
			if vals, err := url.ParseQuery(string(body)); err == nil {
				return vals
			}
		}
	}
	return r.URL.Query()
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	searchFn, ok := app.GetItem[party.SearchTransactingPartiesFunc]("transacting_party", "services", "search_transacting_parties")
	if !ok || searchFn == nil {
		internalError(w, "listPage", errors.New("transacting_party.services.search_transacting_parties not available"))
		return
	}
	q := strings.TrimSpace(requestValues(r).Get("q"))
	records, err := searchFn(r.Context(), q, 50)
	if err != nil {
		internalError(w, "listPage search", err)
		return
	}
	rows := make([]fragments.TransactingPartyRow, 0, len(records))
	for _, rec := range records {
		rows = append(rows, fragments.TransactingPartyRow{
			Href: routePath(app, nameDetail, "id", strconv.FormatInt(rec.ID, 10)),
			Name: rec.Name,
			Kind: rec.Kind,
		})
	}
	action := routePath(app, nameList)
	renderPage(app, w, r, fragments.Page{
		Title:   "Transacting parties",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Transacting parties"}},
		Sidebar: transactingPartySidebar(app, 0, ""),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Transacting parties",
			StorageKey: "finance-transacting-parties-list",
			Action:     action,
			Query:      q,
			Rows:       rows,
		}),
	})
}

func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	getFn, ok := app.GetItem[party.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
	if !ok || getFn == nil {
		internalError(w, "detailPage", errors.New("transacting_party.services.get_transacting_party not available"))
		return
	}
	rec, err := getFn(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title: rec.Name,
		Crumbs: []fragments.Crumb{
			{Label: "Accounting", Href: "/dashboard/finance"},
			{Label: "Transacting parties", Href: routePath(app, nameList)},
			{Label: rec.Name},
		},
		Sidebar: transactingPartySidebar(app, id, "detail"),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:      rec.Name,
			Name:       rec.Name,
			Kind:       rec.Kind,
			PartyHref:  rec.Href,
			ExportHref: routePath(app, nameStatementXLSX, "id", idStr),
		}),
	})
}

func journalPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	getFn, ok := app.GetItem[party.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
	if !ok || getFn == nil {
		internalError(w, "journalPage", errors.New("transacting_party.services.get_transacting_party not available"))
		return
	}
	rec, err := getFn(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sections := collectJournalSections(app)
	rendered := make([]fragments.JournalSectionHTML, 0, len(sections))
	for _, s := range sections {
		if s.Render == nil {
			continue
		}
		html, err := s.Render(r.Context(), app, id)
		if err != nil {
			internalError(w, "journalPage section "+s.Key, err)
			return
		}
		rendered = append(rendered, fragments.JournalSectionHTML{Title: s.Title, HTML: html})
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, fragments.Page{
		Title: rec.Name + " — Journal",
		Crumbs: []fragments.Crumb{
			{Label: "Accounting", Href: "/dashboard/finance"},
			{Label: "Transacting parties", Href: routePath(app, nameList)},
			{Label: rec.Name, Href: routePath(app, nameDetail, "id", idStr)},
			{Label: "Journal"},
		},
		Sidebar: transactingPartySidebar(app, id, "journal"),
		Main: fragments.JournalPage(fragments.JournalView{
			Title:      rec.Name + " — Journal",
			ExportHref: routePath(app, nameStatementXLSX, "id", idStr),
			Sections:   rendered,
		}),
	})
}

func statementXLSX(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	getFn, ok := app.GetItem[party.GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
	if !ok || getFn == nil {
		internalError(w, "statementXLSX", errors.New("transacting_party.services.get_transacting_party not available"))
		return
	}
	rec, err := getFn(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data, err := buildTransactingPartyStatementXLSX(r.Context(), app, rec.Name, id)
	if err != nil {
		internalError(w, "statementXLSX build", err)
		return
	}
	filename := fmt.Sprintf("transacting_party_%d_%s.xlsx", id, time.Now().UTC().Format("20060102_150405"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write(data)
}
