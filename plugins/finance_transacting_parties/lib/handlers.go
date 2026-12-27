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
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// requestValues reads query parameters for GET/HEAD or a bounded (1 MiB) body for
// RFC 10008 QUERY requests without merging URL parameters unless body parsing fails.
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

var partyColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "kind", Label: "Kind"},
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	page := positiveInt(vals.Get("page"), 1)
	pageSize := party.ParsePageSize(vals.Get("page_size"))
	cols, enabled, encodedCols := webcomponents.ParseColumns(vals.Get("columns"), partyColumnSpecs)
	sortKey, _, sortDir := financecommon.ParseSort(vals.Get("sort"), map[string]string{"name": "name"}, "name", "asc")
	sortParam := sortKey + ":" + sortDir

	records, total, searchErr, err := queryParties(app, r, party.ListTransactingPartiesParams{
		Query:    q,
		Sort:     "Name " + strings.ToUpper(sortDir),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		internalError(w, "listPage", err)
		return
	}
	pages := financecommon.PageCount(total, pageSize)
	if page > pages {
		// Past the last page: show the last one.
		page = pages
		if records, total, searchErr, err = queryParties(app, r, party.ListTransactingPartiesParams{
			Query:    q,
			Sort:     "Name " + strings.ToUpper(sortDir),
			Page:     page,
			PageSize: pageSize,
		}); err != nil {
			internalError(w, "listPage", err)
			return
		}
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
	sortVals := url.Values{}
	if q != "" {
		sortVals.Set("q", q)
	}
	if encodedCols != "" {
		sortVals.Set("columns", encodedCols)
	}
	if pageSize != party.ParsePageSize("") {
		sortVals.Set("page_size", strconv.Itoa(pageSize))
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Transacting parties",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: "/dashboard/finance"}, {Label: "Transacting parties"}},
		Sidebar: transactingPartySidebar(app, 0, "", ""),
		Main: fragments.ListPage(fragments.ListView{
			Title:      "Transacting parties",
			StorageKey: "finance-transacting-parties-list",
			Action:     action,
			CreateHref: createHref(app),
			Query:      q,
			Schema:     luceneSchema(app),
			Sort:       sortParam,
			SortName:   sortHeader(financecommon.BuildSortHeader(action, sortVals, "Name", "name", sortKey, sortDir)),
			Error:      searchErr,
			Columns:    cols,
			Enabled:    enabled,
			Rows:       rows,
			Page:       page,
			PageSize:   pageSize,
			Pages:      pages,
			PrevHref:   listPageURL(action, q, sortParam, encodedCols, page-1, pageSize, page > 1),
			NextHref:   listPageURL(action, q, sortParam, encodedCols, page+1, pageSize, page < pages),
		}),
	})
}

// queryParties loads one page of transacting parties. An invalid search comes back as a message
// (and no rows) so the page can show it, not as an error.
func queryParties(app *core.App, r *http.Request, params party.ListTransactingPartiesParams) ([]party.TransactingPartyRecord, int64, string, error) {
	var (
		records []party.TransactingPartyRecord
		total   int64
		err     error
	)
	if fn, ok := app.GetItem[party.ListTransactingPartiesQueryFunc]("transacting_party", "services", "list_transacting_parties_query"); ok && fn != nil {
		records, total, err = fn(r.Context(), params)
	} else if fn, ok := app.GetItem[party.ListTransactingPartiesFunc]("transacting_party", "services", "list_transacting_parties"); ok && fn != nil {
		records, total, err = fn(r.Context(), params.Query, params.Page, params.PageSize)
	} else {
		return nil, 0, "", errors.New("transacting_party.services.list_transacting_parties not available")
	}
	if err != nil {
		if valErr, ok := errors.AsType[party.ValidationError](err); ok {
			return nil, 0, valErr.Message, nil
		}
		return nil, 0, "", err
	}
	return records, total, "", nil
}

func sortHeader(h financecommon.SortHeader) fragments.SortHeader {
	return fragments.SortHeader{Label: h.Label, Href: h.Href, Dir: h.Dir}
}

func createHref(app *core.App) string {
	p, err := httplib.Path(app, "transacting_party", "create")
	if err != nil {
		return ""
	}
	return p
}

func luceneSchema(app *core.App) string {
	m, err := party.Model(app)
	if err != nil {
		return "{}"
	}
	s, err := m.LuceneSchema()
	if err != nil {
		return "{}"
	}
	return s
}

func positiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

func listPageURL(action, q, sort, columns string, page, pageSize int, enabled bool) string {
	if !enabled {
		return ""
	}
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if sort != "" && sort != "name:asc" {
		v.Set("sort", sort)
	}
	if columns != "" {
		v.Set("columns", columns)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if pageSize > 0 && pageSize != party.ParsePageSize("") {
		v.Set("page_size", strconv.Itoa(pageSize))
	}
	if enc := v.Encode(); enc != "" {
		return action + "?" + enc
	}
	return action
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
		Sidebar: transactingPartySidebar(app, id, rec.Name, "detail"),
		Main: fragments.DetailPage(fragments.DetailView{
			Title:      rec.Name,
			Name:       rec.Name,
			Kind:       rec.Kind,
			PartyHref:  rec.Href,
			PartyLabel: rec.Kind,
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
	entries, err := loadStatementEntries(r.Context(), app, id)
	if err != nil {
		internalError(w, "journalPage statement_entries", err)
		return
	}
	totals := statementTotals(entries)
	cf := defaultCurrencyFormat(r.Context(), app)

	sections := collectJournalSections(app)
	sectionCtx := financecommon.WithEnvironment(r.Context(), financecommon.EnvironmentFromRequest(r))
	rendered := make([]fragments.JournalSectionHTML, 0, len(sections))
	for _, s := range sections {
		if s.Render == nil {
			continue
		}
		html, err := s.Render(sectionCtx, app, id)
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
		Sidebar: transactingPartySidebar(app, id, rec.Name, "journal"),
		Main: fragments.JournalPage(fragments.JournalView{
			Title:          rec.Name + " — Journal",
			ExportHref:     routePath(app, nameStatementXLSX, "id", idStr),
			Currency:       cf.Symbol,
			MinorUnit:      cf.MinorUnit,
			InvoicedAmount: totals.Invoices.String(),
			PaidAmount:     totals.Payments.String(),
			PendingAmount:  totals.Net.String(),
			Sections:       rendered,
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
	filename := statementFilename(id, rec.Name, time.Now())
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write(data)
}
