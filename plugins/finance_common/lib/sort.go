package lib

import (
	"net/url"
	"strconv"
	"strings"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// SortHeader describes a sortable column header link.
type SortHeader struct {
	Label string
	Dir   string // "asc", "desc", or ""
	Href  string
}

// ParseSort parses a ?sort=col:dir (or "col dir") query value against allowed columns.
func ParseSort(raw string, allowed map[string]string, defaultKey, defaultDir string) (key, expr, dir string) {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		k, d, ok := strings.Cut(raw, ":")
		if !ok {
			parts := strings.Fields(raw)
			if len(parts) >= 1 {
				k = parts[0]
				if len(parts) >= 2 {
					d = parts[1]
				}
			}
		}
		k = strings.ToLower(strings.TrimSpace(k))
		d = strings.ToLower(strings.TrimSpace(d))
		if sqlExpr, exists := allowed[k]; exists {
			if d != "asc" && d != "desc" {
				d = "asc"
			}
			return k, sqlExpr, d
		}
	}
	if defaultDir != "asc" && defaultDir != "desc" {
		defaultDir = "desc"
	}
	return defaultKey, allowed[defaultKey], defaultDir
}

// BuildSortHeader builds a SortHeader for column key, toggling asc -> desc -> asc.
func BuildSortHeader(basePath string, query url.Values, label, key, activeKey, activeDir string) SortHeader {
	dir := ""
	nextDir := "asc"
	if activeKey == key {
		dir = activeDir
		if activeDir == "asc" {
			nextDir = "desc"
		}
	}
	q := url.Values{}
	for k, vs := range query {
		if k == "sort" || k == "page" {
			continue
		}
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	q.Set("sort", key+":"+nextDir)
	href := basePath
	if encoded := q.Encode(); encoded != "" {
		href += "?" + encoded
	}
	return SortHeader{
		Label: label,
		Dir:   dir,
		Href:  href,
	}
}

// PageHref builds a pagination URL preserving existing query params (such as sort and q).
func PageHref(basePath string, query url.Values, page int) string {
	q := url.Values{}
	for k, vs := range query {
		if k == "page" {
			continue
		}
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	q.Set("page", strconv.Itoa(page))
	return basePath + "?" + q.Encode()
}

// PageSizeChoices are the page sizes the shared table control offers; the first is the default.
var PageSizeChoices = webcomponents.PageSizeChoices

// ParsePageSize keeps a requested page size only when the table control offers it.
func ParsePageSize(raw string) int { return webcomponents.ParsePageSize(raw) }

// ParsePage reads a 1-based page number, defaulting to 1.
func ParsePage(raw string) int { return webcomponents.ParsePage(raw) }

// PageCount is how many pages hold total rows at pageSize per page; there is always at least one.
func PageCount(total int64, pageSize int) int { return webcomponents.PageCount(total, pageSize) }

// PageSizeHref is PageHref that also carries a non-default page_size so the size survives paging.
func PageSizeHref(basePath string, query url.Values, page, pageSize int) string {
	return webcomponents.PageSizeHref(basePath, query, page, pageSize)
}
