package lib

import (
	"context"
	"html"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
)

// pageWindowSiblings is how many pages show on each side of the current page.
const pageWindowSiblings = 1

// PageWindow lists the page numbers a pager shows for page of pages, in order.
// A 0 entry is a gap that stands for the skipped pages. The first and last page and the
// current page with its neighbours always show. A short run shows every page.
func PageWindow(page, pages int) []int {
	if pages < 1 {
		return nil
	}
	page = min(max(page, 1), pages)
	// first, last, current, its two neighbours, and the two gaps.
	if pages <= 2*pageWindowSiblings+5 {
		all := make([]int, pages)
		for i := range all {
			all[i] = i + 1
		}
		return all
	}
	lo := max(page-pageWindowSiblings, 2)
	hi := min(page+pageWindowSiblings, pages-1)
	// Near an end the window grows so the pager keeps one width as the page moves.
	if page <= pageWindowSiblings+2 {
		lo, hi = 2, 2*pageWindowSiblings+3
	} else if page >= pages-pageWindowSiblings-1 {
		lo, hi = pages-2*pageWindowSiblings-2, pages-1
	}
	// A gap that would hide a single page shows that page instead.
	if lo == 3 {
		lo = 2
	}
	if hi == pages-2 {
		hi = pages - 1
	}
	out := []int{1}
	if lo > 2 {
		out = append(out, 0)
	}
	for p := lo; p <= hi; p++ {
		out = append(out, p)
	}
	if hi < pages-1 {
		out = append(out, 0)
	}
	return append(out, pages)
}

// PageURL returns ref with its page query set to page. ref is a link to some other page of
// the same list, so every other query parameter carries over. An unparsable ref is returned as is.
func PageURL(ref string, page int) string {
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	q := u.Query()
	q.Set("page", strconv.Itoa(page))
	u.RawQuery = q.Encode()
	return u.String()
}

// Pagination renders the pager every table shares: Previous, a window of page numbers, Next.
// prevHref and nextHref are the links the list handler already builds for the neighbouring
// pages. They carry the filter, sort and column state that each numbered link keeps.
// It renders nothing for a single page.
func Pagination(page, pages int, prevHref, nextHref string) templ.Component {
	ref := nextHref
	if ref == "" {
		ref = prevHref
	}
	return PaginationFor(page, pages, func(p int) string {
		switch {
		case p == page-1 && prevHref != "":
			return prevHref
		case p == page+1 && nextHref != "":
			return nextHref
		}
		return PageURL(ref, p)
	})
}

// PaginationFor is Pagination for a list that builds the link of any page itself.
func PaginationFor(page, pages int, hrefFor func(page int) string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		if pages <= 1 {
			return nil
		}
		page := min(max(page, 1), pages)
		var b strings.Builder
		b.WriteString(`<lariv-table-pagination slot="pagination">`)
		if page > 1 {
			writePageLink(&b, hrefFor(page-1), "Previous", "Previous page", false, "prev")
		}
		for _, p := range PageWindow(page, pages) {
			if p == 0 {
				b.WriteString(`<span data-gap aria-hidden="true">&hellip;</span>`)
				continue
			}
			n := strconv.Itoa(p)
			writePageLink(&b, hrefFor(p), n, "Page "+n, p == page, "")
		}
		if page < pages {
			writePageLink(&b, hrefFor(page+1), "Next", "Next page", false, "next")
		}
		b.WriteString(`</lariv-table-pagination>`)
		_, err := io.WriteString(w, b.String())
		return err
	})
}

func writePageLink(b *strings.Builder, href, label, aria string, current bool, rel string) {
	b.WriteString(`<a href="`)
	b.WriteString(html.EscapeString(href))
	b.WriteString(`" aria-label="`)
	b.WriteString(html.EscapeString(aria))
	b.WriteByte('"')
	if rel != "" {
		b.WriteString(` rel="` + rel + `"`)
	}
	if current {
		b.WriteString(` data-current="" aria-current="page"`)
	}
	b.WriteByte('>')
	b.WriteString(html.EscapeString(label))
	b.WriteString(`</a>`)
}

// PageSizeChoices are the page sizes the table's page-size control offers. The first is the
// default, so a handler that pages with another size shows a control that disagrees with it.
var PageSizeChoices = []int{12, 25, 50, 100}

// ParsePageSize keeps a requested page size only when the table control offers it.
// Anything else (empty, unknown) falls back to the default, the first choice.
func ParsePageSize(raw string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		for _, c := range PageSizeChoices {
			if n == c {
				return n
			}
		}
	}
	return PageSizeChoices[0]
}

// ParsePage reads a 1-based page number, defaulting to 1.
func ParsePage(raw string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > 0 {
		return n
	}
	return 1
}

// PageCount is how many pages hold total rows at pageSize per page; there is always at least one.
func PageCount(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = PageSizeChoices[0]
	}
	return max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)
}

// PageSizeText is the value for the table's page-size attribute and the hidden page_size input.
func PageSizeText(n int) string {
	if n < 1 {
		n = PageSizeChoices[0]
	}
	return strconv.Itoa(n)
}

// PageSizeHref returns basePath with query, page and a page_size that is left out when it is
// the default, so the size survives paging without cluttering every link.
func PageSizeHref(basePath string, query url.Values, page, pageSize int) string {
	q := url.Values{}
	for k, vs := range query {
		if k == "page" {
			continue
		}
		q[k] = append([]string(nil), vs...)
	}
	if pageSize == PageSizeChoices[0] {
		q.Del("page_size")
	} else {
		q.Set("page_size", strconv.Itoa(pageSize))
	}
	q.Set("page", strconv.Itoa(page))
	return basePath + "?" + q.Encode()
}
