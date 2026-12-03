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
