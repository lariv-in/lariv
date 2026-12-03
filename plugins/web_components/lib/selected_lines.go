package lib

import (
	"context"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
)

// This file is the server half of <lariv-input-many-to-many table-href="...">.
//
// The input holds only the selected keys. For every page, sort or page-size change it sends them to
// a "selected lines" endpoint, which loads those records and answers with one page of a table.
// A plugin's endpoint is therefore:
//
//	q := webcomponents.ParseSelectedLines(r, columns)
//	rows, total, err := load(ctx, q.Int64IDs(), q.Sort, q.Page, q.PageSize)
//	webcomponents.WriteSelectedLines(app, w, r, webcomponents.SelectedLinesView{...})

// maxSelectedIDs caps how many keys one request may carry.
const maxSelectedIDs = 10000

// maxSelectedBody caps the request body read for the keys.
const maxSelectedBody = 4 << 20

// SelectedColumn is one column of the selected-lines table.
type SelectedColumn struct {
	// Key is the value sent back as ?sort=Key (or ?sort=-Key). Only Sortable columns may be sorted.
	Key      string
	Label    string
	Sortable bool
}

// SelectedRow is one selected record: its key and one text cell per column.
type SelectedRow struct {
	Key   string
	Cells []string
}

// SelectedLinesQuery is the parsed request to a selected-lines endpoint.
type SelectedLinesQuery struct {
	// IDs are the selected keys, in the order given, without duplicates.
	IDs []string
	// Sort is "" or the Key of a sortable column, with a leading "-" for descending.
	Sort     string
	Page     int
	PageSize int
	// For is the id of the input that sent the request, or "" when it has none or the id is unsafe.
	// An endpoint shared by several inputs passes it on as SelectedLinesView.ID.
	For string
	// Columns is the raw columns query value (comma-separated enabled column keys).
	Columns string
	// ReadOnly omits the remove-row column when true (used by lariv-field-many-to-many).
	ReadOnly bool
}

// Int64IDs returns the keys that are positive integers, in order.
func (q SelectedLinesQuery) Int64IDs() []int64 {
	out := make([]int64, 0, len(q.IDs))
	for _, raw := range q.IDs {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// SortColumn splits Sort into its column key and direction. The key is "" when there is no sort.
func (q SelectedLinesQuery) SortColumn() (key string, desc bool) {
	if strings.HasPrefix(q.Sort, "-") {
		return q.Sort[1:], true
	}
	return q.Sort, false
}

// SelectedLinesValues merges the query string with an urlencoded body, which is where a
// QUERY request carries its keys so that a large selection does not hit URL length limits.
func SelectedLinesValues(r *http.Request) url.Values {
	vals := url.Values{}
	for k, vs := range r.URL.Query() {
		vals[k] = append([]string(nil), vs...)
	}
	if r.Method == http.MethodGet || r.Body == nil {
		return vals
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && mt != "application/x-www-form-urlencoded" {
		return vals
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxSelectedBody))
	if err != nil {
		return vals
	}
	if parsed, err := url.ParseQuery(string(body)); err == nil {
		for k, vs := range parsed {
			vals[k] = append(vals[k], vs...)
		}
	}
	return vals
}

// ParseSelectedLines reads the keys, sort, page and page size of a selected-lines request.
// A sort that does not name one of the sortable columns is dropped, so it is safe to map to ORDER BY.
func ParseSelectedLines(r *http.Request, columns []SelectedColumn) SelectedLinesQuery {
	return ParseSelectedLinesValues(SelectedLinesValues(r), columns)
}

// ParseSelectedLinesValues is ParseSelectedLines for values already read from a request.
func ParseSelectedLinesValues(vals url.Values, columns []SelectedColumn) SelectedLinesQuery {
	q := SelectedLinesQuery{
		Page:     ParsePage(vals.Get("page")),
		PageSize: ParsePageSize(vals.Get("page_size")),
		For:      SanitizeForID(vals.Get("for")),
		Columns:  strings.TrimSpace(vals.Get("columns")),
		ReadOnly: vals.Get("readonly") == "1" || strings.EqualFold(vals.Get("readonly"), "true"),
	}
	seen := map[string]struct{}{}
	for _, raw := range vals["ids"] {
		for _, id := range strings.Split(raw, ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			if len(q.IDs) >= maxSelectedIDs {
				break
			}
			seen[id] = struct{}{}
			q.IDs = append(q.IDs, id)
		}
	}
	sort := strings.TrimSpace(vals.Get("sort"))
	key := strings.TrimPrefix(sort, "-")
	for _, c := range columns {
		if c.Sortable && c.Key == key {
			q.Sort = sort
			break
		}
	}
	return q
}

// SelectedLinesView is one page of the selected-lines table.
type SelectedLinesView struct {
	// ID names the input, so each input keeps its own page-size setting.
	ID string
	// Action is the path of the endpoint. Sort and page links are built from it.
	Action  string
	Columns []SelectedColumn
	Rows    []SelectedRow
	// Sort is the active sort, as in SelectedLinesQuery.Sort.
	Sort     string
	Page     int
	PageSize int
	// Total is how many records are selected, across all pages.
	Total int64
	// Empty is shown when there are no rows. It defaults to "Nothing selected."
	Empty string
	// ColumnsQuery is the raw columns query value (from SelectedLinesQuery.Columns).
	ColumnsQuery string
	// ReadOnly omits the remove-row column when true.
	ReadOnly bool
}

// SelectedLinesTable renders v as a <lariv-table managed>.
// The table has a sortable header, one row per record and a remove button on each row
// (<button data-m2m-remove value="key">), and a pager when there is more than one page.
func SelectedLinesTable(v SelectedLinesView) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, renderSelectedLines(v))
		return err
	})
}

// WriteSelectedLines answers a selected-lines request with the table, wrapped in a Document so
// the browser also receives the scripts of any component the table uses that the page has not loaded.
func WriteSelectedLines(app *core.App, w http.ResponseWriter, r *http.Request, v SelectedLinesView) {
	reg, err := FromApp(app)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	var buf strings.Builder
	if err := Document(app, reg, SelectedLinesTable(v)).Render(r.Context(), &buf); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, buf.String())
}

// selectedRemoveCellStyle keeps the remove column narrow. The row gives every cell an equal share
// through ::slotted, and the cell's own style wins over that.
const selectedRemoveCellStyle = "flex:0 0 3.5rem;padding:0;display:flex;align-items:center;justify-content:center"

func renderSelectedLines(v SelectedLinesView) string {
	pageSize := PageSizeText(v.PageSize)
	pages := PageCount(v.Total, v.PageSize)
	page := min(max(v.Page, 1), pages)

	specs := make([]ColumnSpec, len(v.Columns))
	for i, c := range v.Columns {
		specs[i] = ColumnSpec{Key: c.Key, Label: c.Label}
	}
	colOpts, enabled, encodedCols := ParseColumns(v.ColumnsQuery, specs)
	colEnabled := func(key string) bool {
		return len(enabled) == 0 || enabled[key]
	}

	storageID := v.ID
	if storageID == "" {
		storageID = v.Action
	}

	var b strings.Builder
	// action is where a page-size change navigates from, so it never falls back to the host page's URL.
	b.WriteString(`<lariv-table managed views="list" view="list" action="` + html.EscapeString(v.Action) + `" storage-key="`)
	b.WriteString(html.EscapeString("m2m:" + storageID))
	b.WriteString(`" page-size="` + pageSize + `"`)
	if !v.ReadOnly {
		b.WriteString(` subtitle="` + strconv.FormatInt(v.Total, 10) + ` selected"`)
	}
	b.WriteString(`>`)
	if len(colOpts) > 0 {
		b.WriteString(`<lariv-table-enabled-columns slot="actions">`)
		for _, opt := range colOpts {
			b.WriteString(`<label><input type="checkbox" data-column="` + html.EscapeString(opt.Key) + `"`)
			if opt.Enabled {
				b.WriteString(` checked`)
			}
			b.WriteString(`/> ` + html.EscapeString(opt.Label) + `</label>`)
		}
		b.WriteString(`<button type="button" data-reset>Reset</button></lariv-table-enabled-columns>`)
	}
	b.WriteString(`<div slot="displays" data-view="list"><lariv-table-list-content>`)

	b.WriteString(`<lariv-table-row header>`)
	sortKey := strings.TrimPrefix(v.Sort, "-")
	for _, c := range v.Columns {
		if !colEnabled(c.Key) {
			continue
		}
		label := html.EscapeString(c.Label)
		if !c.Sortable {
			b.WriteString(`<span>` + label + `</span>`)
			continue
		}
		next := c.Key
		arrow := ""
		if sortKey == c.Key {
			if strings.HasPrefix(v.Sort, "-") {
				arrow = " \u2193"
			} else {
				next = "-" + c.Key
				arrow = " \u2191"
			}
		}
		b.WriteString(`<a data-lariv-sort href="` + html.EscapeString(selectedHref(v, next, 1, encodedCols)) + `">` + label + arrow + `</a>`)
	}
	if !v.ReadOnly {
		b.WriteString(`<span style="` + selectedRemoveCellStyle + `"></span>`)
	}
	b.WriteString(`</lariv-table-row>`)

	for _, row := range v.Rows {
		b.WriteString(`<lariv-table-row static>`)
		for i, c := range v.Columns {
			if !colEnabled(c.Key) {
				continue
			}
			cell := ""
			if i < len(row.Cells) {
				cell = row.Cells[i]
			}
			b.WriteString(`<span>` + html.EscapeString(cell) + `</span>`)
		}
		if !v.ReadOnly {
			b.WriteString(`<span style="` + selectedRemoveCellStyle + `">`)
			b.WriteString(`<button type="button" data-m2m-remove value="` + html.EscapeString(row.Key) + `" aria-label="Remove" title="Remove" `)
			b.WriteString(`style="width:2rem;height:2rem;padding:0;border:0;border-radius:0.5rem;background:transparent;color:inherit;font:inherit;font-size:1.125rem;cursor:pointer">&times;</button>`)
			b.WriteString(`</span>`)
		}
		b.WriteString(`</lariv-table-row>`)
	}
	b.WriteString(`</lariv-table-list-content>`)
	if len(v.Rows) == 0 {
		empty := v.Empty
		if empty == "" {
			empty = "Nothing selected."
		}
		b.WriteString(`<lariv-field-subtitle>` + html.EscapeString(empty) + `</lariv-field-subtitle>`)
	}
	b.WriteString(`</div>`)

	_ = PaginationFor(page, pages, func(p int) string { return selectedHref(v, v.Sort, p, encodedCols) }).Render(context.Background(), &b)
	b.WriteString(`</lariv-table>`)
	return b.String()
}

// selectedHref links to page of the table with sort. The input reads sort, page and page_size from it
// and sends them back, with the keys, in its next request.
func selectedHref(v SelectedLinesView, sort string, page int, columns string) string {
	q := url.Values{}
	if sort != "" {
		q.Set("sort", sort)
	}
	if columns != "" {
		q.Set("columns", columns)
	}
	return PageSizeHref(v.Action, q, page, v.PageSize)
}
