package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestDataTableContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := DataTable(DataTableView{
		Title:   "People",
		Action:  "/dashboard/hr/people",
		Columns: []string{"id", "name"},
		Enabled: map[string]bool{"id": true, "name": true},
		Rows: [][]string{
			{"1", "Alice"},
			{"2", "Bob"},
		},
		Hrefs:       []string{"/dashboard/hr/employees/1", "/dashboard/hr/employees/2"},
		EditHrefs:   []string{"/dashboard/hr/employees/1/edit", ""},
		DeleteHrefs: []string{"/dashboard/hr/employees/1/delete", ""},
		Page:        1,
		PageSize:    25,
		Pages:       1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/hr/employees/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/hr/employees/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}

	// Omitted when no edit/delete hrefs (e.g. ex_employees or disallowed role).
	buf.Reset()
	err = DataTable(DataTableView{
		Title:    "People",
		Action:   "/dashboard/hr/people",
		Columns:  []string{"id", "name"},
		Enabled:  map[string]bool{"id": true, "name": true},
		Rows:     [][]string{{"3", "Charlie"}},
		Hrefs:    []string{"/dashboard/hr/ex-employees/3"},
		Page:     1,
		PageSize: 25,
		Pages:    1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `slot="context-menu"`) {
		t.Fatalf("unexpected context-menu when hrefs are empty: %s", buf.String())
	}
}

func TestDataTableSortHeaders(t *testing.T) {
	var buf bytes.Buffer
	err := DataTable(DataTableView{
		Title:   "People",
		Action:  "/dashboard/hr/people",
		Columns: []string{"id", "name", "email"},
		Enabled: map[string]bool{"id": true, "name": true, "email": true},
		SortHeaders: map[string]SortHeader{
			"id":    {Label: "Id", Href: "/dashboard/hr/people?sort=id"},
			"name":  {Label: "Name", Href: "/dashboard/hr/people?sort=-name", Dir: "asc"},
			"email": {Label: "Email", Href: "/dashboard/hr/people?sort=email", Dir: "desc"},
		},
		Page:     1,
		PageSize: 12,
		Pages:    1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<a data-lariv-sort href="/dashboard/hr/people?sort=id">Id</a>`,
		`<a data-lariv-sort data-sort="asc" aria-sort="ascending" href="/dashboard/hr/people?sort=-name">Name<lariv-icon name="arrow-up"></lariv-icon></a>`,
		`<a data-lariv-sort data-sort="desc" aria-sort="descending" href="/dashboard/hr/people?sort=email">Email<lariv-icon name="arrow-down"></lariv-icon></a>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestDataTableDefaultColumns(t *testing.T) {
	var buf bytes.Buffer
	err := DataTable(DataTableView{
		Title:          "People",
		StorageKey:     "hr-people-employees",
		DefaultColumns: "employee_code,name,email",
		Action:         "/dashboard/hr/people",
		Columns:        []string{"employee_code", "name", "mobile", "email"},
		Enabled:        map[string]bool{"employee_code": true, "name": true, "email": true},
		Page:           1,
		PageSize:       12,
		Pages:          1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`default-columns="employee_code,name,email"`,
		`data-column="employee_code" checked`,
		`data-column="name" checked`,
		`data-column="email" checked`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, `data-column="mobile" checked`) {
		t.Fatalf("mobile column should not be checked by default: %s", html)
	}
}

func TestDataTableBoolCells(t *testing.T) {
	var buf bytes.Buffer
	err := DataTable(DataTableView{
		Title:   "People",
		Action:  "/dashboard/hr/people",
		Columns: []string{"name", "verified"},
		Enabled: map[string]bool{"name": true, "verified": true},
		Rows: [][]string{
			{"Alice", ""},
			{"Bob", ""},
		},
		BoolCells: []map[string]bool{
			{"verified": true},
			{"verified": false},
		},
		Page:     1,
		PageSize: 12,
		Pages:    1,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-field-checkbox checked></lariv-field-checkbox>`,
		`<lariv-field-checkbox></lariv-field-checkbox>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, `<span>true</span>`) || strings.Contains(html, `<span>false</span>`) {
		t.Fatalf("verified boolean should not be rendered as string: %s", html)
	}
}
