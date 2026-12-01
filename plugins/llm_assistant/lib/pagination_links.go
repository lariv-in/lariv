package lib

import (
	"net/url"
	"strconv"

	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// listPageHref is the link of page p of a list at base. It keeps the search text, the
// enabled columns and a non-default page size so a page change does not reset them.
func listPageHref(base, query, columns string, p, pageSize int) string {
	v := url.Values{}
	if query != "" {
		v.Set("q", query)
	}
	if columns != "" {
		v.Set("columns", columns)
	}
	if pageSize != webcomponents.ParsePageSize("") {
		v.Set("page_size", strconv.Itoa(pageSize))
	}
	v.Set("page", strconv.Itoa(p))
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	for k, vals := range v {
		q[k] = vals
	}
	u.RawQuery = q.Encode()
	return u.String()
}
