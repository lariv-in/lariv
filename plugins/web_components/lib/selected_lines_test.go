package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

var testSelectedColumns = []SelectedColumn{
	{Key: "name", Label: "Name", Sortable: true},
	{Key: "kind", Label: "Kind"},
}

func TestParseSelectedLinesValues(t *testing.T) {
	vals := url.Values{
		"ids":       {"3", "1,2", " 3 ", "x", "", "-4", "0"},
		"sort":      {"-name"},
		"page":      {"4"},
		"page_size": {"25"},
		"for":       {"tags"},
	}
	q := ParseSelectedLinesValues(vals, testSelectedColumns)
	if want := []string{"3", "1", "2", "x", "-4", "0"}; !reflect.DeepEqual(q.IDs, want) {
		t.Errorf("IDs = %v, want %v", q.IDs, want)
	}
	if want := []int64{3, 1, 2}; !reflect.DeepEqual(q.Int64IDs(), want) {
		t.Errorf("Int64IDs = %v, want %v", q.Int64IDs(), want)
	}
	if q.Sort != "-name" || q.Page != 4 || q.PageSize != 25 || q.For != "tags" {
		t.Errorf("query = %+v", q)
	}
	if key, desc := q.SortColumn(); key != "name" || !desc {
		t.Errorf("SortColumn = %q, %v", key, desc)
	}
}

func TestParseSelectedLinesDropsUnsafeValues(t *testing.T) {
	for _, sort := range []string{"kind", "-kind", "name; DROP TABLE x", "id", "-", "NAME"} {
		q := ParseSelectedLinesValues(url.Values{"sort": {sort}}, testSelectedColumns)
		if q.Sort != "" {
			t.Errorf("sort %q kept as %q, want it dropped", sort, q.Sort)
		}
	}
	q := ParseSelectedLinesValues(url.Values{"page_size": {"7"}, "page": {"0"}, "for": {`a"><b`}}, testSelectedColumns)
	if q.PageSize != PageSizeChoices[0] || q.Page != 1 || q.For != "" {
		t.Errorf("query = %+v, want defaults", q)
	}
}

func TestParseSelectedLinesReadsQueryBody(t *testing.T) {
	body := url.Values{"ids": {"5", "6"}, "sort": {"name"}}.Encode()
	req := httptest.NewRequest("QUERY", "/selected?page=2", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	q := ParseSelectedLines(req, testSelectedColumns)
	if want := []string{"5", "6"}; !reflect.DeepEqual(q.IDs, want) {
		t.Errorf("IDs = %v, want %v", q.IDs, want)
	}
	if q.Sort != "name" || q.Page != 2 {
		t.Errorf("query = %+v", q)
	}

	get := httptest.NewRequest(http.MethodGet, "/selected?ids=9&ids=8", nil)
	if got := ParseSelectedLines(get, testSelectedColumns).IDs; !reflect.DeepEqual(got, []string{"9", "8"}) {
		t.Errorf("GET IDs = %v", got)
	}
}

func TestParseSelectedLinesCapsIDs(t *testing.T) {
	ids := make([]string, 0, maxSelectedIDs+50)
	for i := 1; i <= maxSelectedIDs+50; i++ {
		ids = append(ids, strconv.Itoa(i))
	}
	q := ParseSelectedLinesValues(url.Values{"ids": ids}, testSelectedColumns)
	if len(q.IDs) != maxSelectedIDs {
		t.Errorf("kept %d ids, want %d", len(q.IDs), maxSelectedIDs)
	}
}

func renderSelected(t *testing.T, v SelectedLinesView) string {
	t.Helper()
	var buf bytes.Buffer
	if err := SelectedLinesTable(v).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func TestSelectedLinesTableMarkup(t *testing.T) {
	out := renderSelected(t, SelectedLinesView{
		ID:      "tags",
		Action:  "/dashboard/x/selected",
		Columns: testSelectedColumns,
		Rows: []SelectedRow{
			{Key: "7", Cells: []string{`A <b>`, "one"}},
			{Key: "8", Cells: []string{"B"}},
		},
		Sort:     "name",
		Page:     2,
		PageSize: 25,
		Total:    60,
	})
	for _, want := range []string{
		`<lariv-table managed `,
		`action="/dashboard/x/selected"`,
		`storage-key="m2m:tags"`,
		`page-size="25"`,
		`subtitle="60 selected"`,
		`<lariv-table-row header>`,
		// The active ascending sort links to descending, and a sort change resets to page 1.
		`data-lariv-sort href="/dashboard/x/selected?page=1&amp;page_size=25&amp;sort=-name">Name ↑</a>`,
		`<span>Kind</span>`, // not sortable: no link
		`<lariv-table-row static><span>A &lt;b&gt;</span><span>one</span>`,
		`<button type="button" data-m2m-remove value="7"`,
		`<lariv-table-row static><span>B</span><span></span>`, // a short row is padded to the columns
		`<lariv-table-pagination slot="pagination">`,
		`data-current=""`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "A <b>") {
		t.Errorf("cell text was not escaped:\n%s", out)
	}
}

func TestSelectedLinesTableSortToggleAndEmpty(t *testing.T) {
	out := renderSelected(t, SelectedLinesView{
		Action:   "/s",
		Columns:  testSelectedColumns,
		Sort:     "-name",
		Page:     1,
		PageSize: 12,
		Total:    0,
		Empty:    "No tags selected.",
	})
	// A descending sort links back to ascending, and the default page size stays out of the link.
	if !strings.Contains(out, `href="/s?page=1&amp;sort=name">Name ↓</a>`) {
		t.Errorf("descending header link wrong:\n%s", out)
	}
	if !strings.Contains(out, `<lariv-field-subtitle>No tags selected.</lariv-field-subtitle>`) {
		t.Errorf("missing empty state:\n%s", out)
	}
	if strings.Contains(out, "lariv-table-pagination") {
		t.Errorf("a single page must not render a pager:\n%s", out)
	}
	if !strings.Contains(out, `subtitle="0 selected"`) {
		t.Errorf("missing count:\n%s", out)
	}
}

func TestWriteSelectedLines(t *testing.T) {
	app := routedApp(t)
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	req := httptest.NewRequest("QUERY", "/partials/s", nil)
	rec := httptest.NewRecorder()
	WriteSelectedLines(app, rec, req, SelectedLinesView{Action: "/s", Columns: testSelectedColumns, PageSize: 12})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}
	body := rec.Body.String()
	// The scripts of the components the table uses ride along with the fragment.
	for _, tag := range []string{"lariv-table", "lariv-table-row"} {
		if !strings.Contains(body, tag+".js") {
			t.Errorf("response has no script for %s:\n%s", tag, body)
		}
	}
	if !strings.Contains(body, "<lariv-table managed") {
		t.Errorf("response has no table:\n%s", body)
	}
}

func TestSelectedLinesTableReadOnly(t *testing.T) {
	q := ParseSelectedLinesValues(url.Values{"readonly": {"1"}}, testSelectedColumns)
	if !q.ReadOnly {
		t.Fatal("expected ReadOnly=true")
	}
	out := renderSelected(t, SelectedLinesView{
		Action:   "/s",
		Columns:  testSelectedColumns,
		Rows:     []SelectedRow{{Key: "1", Cells: []string{"Alpha", "10%"}}},
		PageSize: 12,
		Total:    1,
		ReadOnly: true,
	})
	if strings.Contains(out, "data-m2m-remove") {
		t.Errorf("readonly table must not render remove buttons:\n%s", out)
	}
	if strings.Contains(out, "selected\"") {
		t.Errorf("readonly table must not render N selected subtitle:\n%s", out)
	}
}
