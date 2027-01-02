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

func requestValues(r *http.Request) url.Values {
	vals := url.Values{}
	for k, vs := range r.URL.Query() {
		vals[k] = append([]string(nil), vs...)
	}
	if r.Method != httplib.MethodQuery && r.Method != http.MethodPost {
		return vals
	}
	if r.Body == nil {
		return vals
	}
	const maxBytes = 2 << 20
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

type paging struct {
	Page, Pages, PageSize int
	PrevHref, NextHref    string
}

func (p paging) Offset() int { return (p.Page - 1) * p.PageSize }

func newPaging(action string, vals url.Values, total int64) paging {
	size := webcomponents.ParsePageSize(vals.Get("page_size"))
	pages := webcomponents.PageCount(total, size)
	page := min(webcomponents.ParsePage(vals.Get("page")), pages)
	p := paging{Page: page, Pages: pages, PageSize: size}
	if page > 1 {
		p.PrevHref = pageHref(action, vals, page-1, size)
	}
	if page < pages {
		p.NextHref = pageHref(action, vals, page+1, size)
	}
	return p
}

func pageHref(action string, vals url.Values, page, size int) string {
	q := url.Values{}
	for k, vs := range vals {
		if k == "page" || k == "page_size" {
			continue
		}
		q[k] = append([]string(nil), vs...)
	}
	q.Set("page", webcomponents.PageSizeText(page))
	q.Set("page_size", webcomponents.PageSizeText(size))
	enc := q.Encode()
	if enc == "" {
		return action
	}
	if strings.Contains(action, "?") {
		return action + "&" + enc
	}
	return action + "?" + enc
}
