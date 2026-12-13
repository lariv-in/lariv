package lib

import "testing"

func TestPeopleSortHelpers(t *testing.T) {
	cols := []string{"id", "name", "mobile", "email", "date_of_joining"}

	if got := togglePeopleSort("", "name"); got != "name" {
		t.Fatalf("toggle from empty = %q, want name", got)
	}
	if got := togglePeopleSort("name", "name"); got != "-name" {
		t.Fatalf("toggle from asc = %q, want -name", got)
	}
	if got := togglePeopleSort("-name", "name"); got != "name" {
		t.Fatalf("toggle from desc = %q, want name", got)
	}
	if got := togglePeopleSort("name_desc", "name"); got != "name" {
		t.Fatalf("toggle from legacy name_desc = %q, want name", got)
	}
	if got := togglePeopleSort("id_asc", "id"); got != "-id" {
		t.Fatalf("toggle from legacy id_asc = %q, want -id", got)
	}

	if got := peopleSortDir("name", "name"); got != "asc" {
		t.Fatalf("dir for name = %q, want asc", got)
	}
	if got := peopleSortDir("-name", "name"); got != "desc" {
		t.Fatalf("dir for -name = %q, want desc", got)
	}
	if got := peopleSortDir("name_desc", "name"); got != "desc" {
		t.Fatalf("dir for legacy name_desc = %q, want desc", got)
	}
	if got := peopleSortDir("name", "email"); got != "" {
		t.Fatalf("dir for other col = %q, want empty", got)
	}

	for _, tc := range []struct {
		sort string
		want string
	}{
		{"", " ORDER BY hr.hr_employees.id DESC"},
		{"id", " ORDER BY hr.hr_employees.id ASC"},
		{"-id", " ORDER BY hr.hr_employees.id DESC"},
		{"id_asc", " ORDER BY hr.hr_employees.id ASC"},
		{"name", " ORDER BY hr.hr_employees.name ASC, hr.hr_employees.id DESC"},
		{"-name", " ORDER BY hr.hr_employees.name DESC, hr.hr_employees.id DESC"},
		{"name_desc", " ORDER BY hr.hr_employees.name DESC, hr.hr_employees.id DESC"},
		{"date_of_joining", " ORDER BY hr.hr_employees.date_of_joining ASC, hr.hr_employees.id DESC"},
		{"name; DROP TABLE users", " ORDER BY hr.hr_employees.id DESC"},
		{"-unknown", " ORDER BY hr.hr_employees.id DESC"},
	} {
		if got := peopleOrderClause("hr.hr_employees", tc.sort, cols); got != tc.want {
			t.Fatalf("peopleOrderClause(%q) = %q, want %q", tc.sort, got, tc.want)
		}
	}
}
