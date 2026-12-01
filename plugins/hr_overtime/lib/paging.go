package lib

import (
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// requestValues merges the query string with a QUERY request body. The body wins on a clash,
// because it carries what the table form just submitted.
func requestValues(r *http.Request) url.Values {
	vals := url.Values{}
	for k, vs := range r.URL.Query() {
		vals[k] = append([]string(nil), vs...)
	}
	if r.Method != httplib.MethodQuery || r.Body == nil {
		return vals
	}
	const maxBytes = 1 << 20
	body := url.Values{}
	if mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && mediaType == "multipart/form-data" {
		if boundary := params["boundary"]; boundary != "" {
			if form, err := multipart.NewReader(io.LimitReader(r.Body, maxBytes+1), boundary).ReadForm(maxBytes); err == nil {
				body = form.Value
			}
		}
	} else if raw, err := io.ReadAll(io.LimitReader(r.Body, maxBytes)); err == nil {
		if parsed, err := url.ParseQuery(string(raw)); err == nil {
			body = parsed
		}
	}
	for k, vs := range body {
		vals[k] = append([]string(nil), vs...)
	}
	return vals
}

// paging is the page window of one list request.
type paging struct {
	Page, Pages, PageSize int
	PrevHref, NextHref    string
}

// Offset is the number of rows before the current page.
func (p paging) Offset() int { return (p.Page - 1) * p.PageSize }

// newPaging reads page and page_size from vals, clamps the page to the rows that exist and
// builds the neighbouring page links off action.
func newPaging(action string, vals url.Values, total int64) paging {
	size := webcomponents.ParsePageSize(vals.Get("page_size"))
	pages := webcomponents.PageCount(total, size)
	page := min(webcomponents.ParsePage(vals.Get("page")), pages)
	p := paging{Page: page, Pages: pages, PageSize: size}
	if page > 1 {
		p.PrevHref = webcomponents.PageSizeHref(action, vals, page-1, size)
	}
	if page < pages {
		p.NextHref = webcomponents.PageSizeHref(action, vals, page+1, size)
	}
	return p
}

func trimQ(vals url.Values) string { return strings.TrimSpace(vals.Get("q")) }
