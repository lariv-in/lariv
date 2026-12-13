package lib

import (
	"strings"
	"testing"
	"time"
)

func TestRenderEmployeeCodeDefault(t *testing.T) {
	emp := Employee{ID: 1}
	user := UserSnapshot{ID: 42}
	code, err := RenderEmployeeCode("", emp, user)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(code) < 9 {
		t.Fatalf("unexpected code %q", code)
	}
	// year(4) + padded(5)
	if code[4:] != "00042" {
		t.Fatalf("expected padded user id, got %q", code)
	}
}

func TestRenderEmployeeCodeSubset(t *testing.T) {
	emp := Employee{ID: 7}
	user := UserSnapshot{ID: 9}
	code, err := RenderEmployeeCode(`X{{ .user.id }}`, emp, user)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if code != "X9" {
		t.Fatalf("got %q", code)
	}
}

func TestRenderEmployeeCodeConvertedRustDefault(t *testing.T) {
	// The Rust default format, as scripts/jinja_to_gotemplate.py converts it.
	const converted = `{{- $joined := jif .employee.date_of_joining .employee.date_of_joining .employee.created_at -}}
{{- jslice $joined nil 4 -}}
{{- format "%05d" .user.id -}}`
	joined := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	emp := Employee{ID: 1, DateOfJoining: &joined}
	code, err := RenderEmployeeCode(converted, emp, UserSnapshot{ID: 42})
	if err != nil || code != "202600042" {
		t.Fatalf("code = %q, err = %v", code, err)
	}
	created := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	code, err = RenderEmployeeCode(converted, Employee{ID: 1, CreatedAt: &created}, UserSnapshot{ID: 7})
	if err != nil || code != "202500007" {
		t.Fatalf("created_at fallback: code = %q, err = %v", code, err)
	}
}

func TestRenderEmployeeCodeJinjaGetsHint(t *testing.T) {
	_, err := RenderEmployeeCode(`{% if user.id %}x{% endif %}`, Employee{}, UserSnapshot{ID: 1})
	if err == nil || !strings.Contains(err.Error(), "jinja_to_gotemplate.py") {
		t.Fatalf("expected a Jinja hint, got %v", err)
	}
}

func TestValidatePerson(t *testing.T) {
	if validatePerson("", "9876543210", "e") == nil {
		t.Fatal("expected error for empty name")
	}
	if validatePerson("n", "", "e") == nil {
		t.Fatal("expected error for empty mobile")
	}
	if validatePerson("n", "1", "e") == nil {
		t.Fatal("expected error for invalid mobile")
	}
	if validatePerson("n", "9876543210", "") == nil {
		t.Fatal("expected error for empty email")
	}
	if err := validatePerson("n", "9876543210", "e"); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestParseAttendanceZone(t *testing.T) {
	if _, _, _, err := parseAttendanceZone("", "", ""); err != nil {
		t.Fatalf("empty should clear: %v", err)
	}
	if _, _, _, err := parseAttendanceZone("1", "", "10"); err == nil {
		t.Fatal("partial should fail")
	}
	lat, lon, rng, err := parseAttendanceZone("1.0", "2.0", "50")
	if err != nil || lat == nil || lon == nil || rng == nil {
		t.Fatalf("valid zone failed: %v", err)
	}
}
