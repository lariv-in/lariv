package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/plugins/hr_overtime/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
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
	comp := fragments.OvertimeList(fragments.OvertimeListView{Action: "/list", Page: 1, Pages: 3, PageSize: 12, NextHref: "/list?page=2"})
	if err := comp.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{`page-size="12"`, `name="page_size"`, "<lariv-table-pagination", "page=2"} {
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

func TestOvertimeQueueSortAndSearchHelpers(t *testing.T) {
	if got := toggleOvertimeSort("", "work_date"); got != "work_date" {
		t.Fatalf("toggle empty = %q", got)
	}
	if got := toggleOvertimeSort("work_date", "work_date"); got != "-work_date" {
		t.Fatalf("toggle asc = %q", got)
	}
	if got := overtimeSortDir("-work_date", "work_date"); got != "desc" {
		t.Fatalf("dir = %q", got)
	}
	if got := overtimeQueueOrderSQL("overtime"); !strings.Contains(got, "e.weighted_overtime ASC") {
		t.Fatalf("order sql = %q", got)
	}
	if got := overtimeQueueOrderSQL("bogus"); got != "e.work_date DESC, e.id DESC" {
		t.Fatalf("fallback order sql = %q", got)
	}
	if u := overtimeQueueURL("/dashboard/hr/overtime", "pending", "alice", "-work_date", 2, "employee,work_date", 25); !strings.Contains(u, "table=pending") || !strings.Contains(u, "q=alice") || !strings.Contains(u, "sort=-work_date") || !strings.Contains(u, "columns=employee%2Cwork_date") || !strings.Contains(u, "page=2") || !strings.Contains(u, "page_size=25") {
		t.Fatalf("url = %q", u)
	}
	if schema, err := overtimeEntrySearchModel().LuceneSchema(); err != nil || !strings.Contains(schema, "work_date") {
		t.Fatalf("LuceneSchema = (%q, %v)", schema, err)
	}
	for _, spec := range append(append([]webcomponents.ColumnSpec{}, overtimeQueueColumnSpecs...), employeeOvertimeQueueColumnSpecs...) {
		if spec.Key == "payout" && spec.Default {
			t.Fatalf("queue payout column must default to false")
		}
		if spec.Key == "overtime" && !spec.Default {
			t.Fatalf("queue overtime timing column must default to true")
		}
	}
	payoutDefaults := map[string]bool{}
	for _, spec := range overtimePayoutColumnSpecs {
		payoutDefaults[spec.Key] = spec.Default
	}
	for _, wantOn := range []string{"employee", "approved_ot", "pending_ot", "unpaid_leave_days"} {
		if !payoutDefaults[wantOn] {
			t.Fatalf("payout table column %q should default to true", wantOn)
		}
	}
	for _, wantOff := range []string{"rate_expr", "salary", "hourly_rate", "approved_payout", "pending_payout"} {
		if payoutDefaults[wantOff] {
			t.Fatalf("payout table column %q should default to false", wantOff)
		}
	}
}
