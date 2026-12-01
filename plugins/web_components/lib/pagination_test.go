package lib

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestPageWindow(t *testing.T) {
	cases := []struct {
		page, pages int
		want        []int
	}{
		{1, 0, nil},
		{1, 1, []int{1}},
		{2, 7, []int{1, 2, 3, 4, 5, 6, 7}},
		{1, 20, []int{1, 2, 3, 4, 5, 0, 20}},
		{3, 20, []int{1, 2, 3, 4, 5, 0, 20}},
		{4, 20, []int{1, 2, 3, 4, 5, 0, 20}},
		{5, 20, []int{1, 0, 4, 5, 6, 0, 20}},
		{10, 20, []int{1, 0, 9, 10, 11, 0, 20}},
		{18, 20, []int{1, 0, 16, 17, 18, 19, 20}},
		{20, 20, []int{1, 0, 16, 17, 18, 19, 20}},
		{5, 8, []int{1, 0, 4, 5, 6, 7, 8}},
		{99, 20, []int{1, 0, 16, 17, 18, 19, 20}},
	}
	for _, c := range cases {
		if got := PageWindow(c.page, c.pages); !reflect.DeepEqual(got, c.want) {
			t.Errorf("PageWindow(%d, %d) = %v, want %v", c.page, c.pages, got, c.want)
		}
	}
}

func TestPageWindowNeverHidesOnePage(t *testing.T) {
	for pages := 1; pages <= 60; pages++ {
		for page := 1; page <= pages; page++ {
			w := PageWindow(page, pages)
			for i, p := range w {
				if p != 0 {
					continue
				}
				if w[i-1]+2 == w[i+1] {
					t.Errorf("PageWindow(%d, %d) = %v: a gap hides one page", page, pages, w)
				}
			}
		}
	}
}

func TestPageURLKeepsOtherQuery(t *testing.T) {
	got := PageURL("/dashboard/x?q=a+b&page=2&for=lines_prod_1", 7)
	for _, want := range []string{"page=7", "q=a+b", "for=lines_prod_1"} {
		if !strings.Contains(got, want) {
			t.Errorf("PageURL = %q, missing %q", got, want)
		}
	}
	if got := PageURL("/dashboard/x", 3); got != "/dashboard/x?page=3" {
		t.Errorf("PageURL without query = %q", got)
	}
}

func renderPagination(t *testing.T, page, pages int, prev, next string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Pagination(page, pages, prev, next).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestPaginationSinglePageRendersNothing(t *testing.T) {
	if got := renderPagination(t, 1, 1, "", ""); got != "" {
		t.Fatalf("single page rendered %q", got)
	}
}

func TestPaginationMarkup(t *testing.T) {
	got := renderPagination(t, 5, 20, "/l?q=%22x%22&page=4", "/l?q=%22x%22&page=6")
	for _, want := range []string{
		`<lariv-table-pagination slot="pagination">`,
		`href="/l?q=%22x%22&amp;page=4" aria-label="Previous page" rel="prev">Previous</a>`,
		`data-current="" aria-current="page">5</a>`,
		`aria-label="Next page" rel="next">Next</a>`,
		`<span data-gap aria-hidden="true">&hellip;</span>`,
		`>20</a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("markup missing %q in %s", want, got)
		}
	}
}

func TestPaginationEndsOmitUnavailableLinks(t *testing.T) {
	first := renderPagination(t, 1, 3, "", "/l?page=2")
	if strings.Contains(first, "Previous") || !strings.Contains(first, "Next") {
		t.Errorf("first page: %s", first)
	}
	last := renderPagination(t, 3, 3, "/l?page=2", "")
	if strings.Contains(last, "Next") || !strings.Contains(last, "Previous") {
		t.Errorf("last page: %s", last)
	}
	if !strings.Contains(last, `href="/l?page=1"`) {
		t.Errorf("last page lacks a link to page 1: %s", last)
	}
}
