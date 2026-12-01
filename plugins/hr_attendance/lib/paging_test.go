package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/plugins/hr_attendance/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestListPagingMarkup(t *testing.T) {
	p := newPaging("/list", url.Values{"q": {"x"}, "page": {"2"}, "page_size": {"25"}}, 60)
	if p.Page != 2 || p.Pages != 3 || p.PageSize != 25 || p.Offset() != 25 {
		t.Fatalf("paging = %+v", p)
	}
	if !strings.Contains(p.NextHref, "page=3") || !strings.Contains(p.NextHref, "q=x") || !strings.Contains(p.PrevHref, "page=1") {
		t.Fatalf("hrefs = %q %q", p.PrevHref, p.NextHref)
	}
	if got := newPaging("/list", url.Values{"page": {"99"}}, 5); got.Page != 1 || got.Pages != 1 || got.PageSize != 12 {
		t.Fatalf("clamp = %+v", got)
	}
	var buf bytes.Buffer
	comp := fragments.AttendanceList(fragments.AttendanceListView{Action: "/list", Page: 1, Pages: 3, PageSize: 12, NextHref: "/list?page=2"})
	if err := comp.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{`page-size="12"`, `name="page_size"`, "<lariv-table-pagination", "page=2", "Entry location", "Exit location"} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestRequestValuesReadsQueryBody(t *testing.T) {
	r := httptest.NewRequest(httplib.MethodQuery, "/list?page=2&q=old", strings.NewReader("q=new&page_size=50"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	vals := requestValues(r)
	if vals.Get("q") != "new" || vals.Get("page") != "2" || vals.Get("page_size") != "50" {
		t.Fatalf("vals = %v", vals)
	}
	g := httptest.NewRequest(http.MethodGet, "/list?page=3", nil)
	if requestValues(g).Get("page") != "3" {
		t.Fatal("GET query not read")
	}
}
