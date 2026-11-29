package lib

import "testing"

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

func TestValidatePerson(t *testing.T) {
	if validatePerson("", "1", "e") == nil {
		t.Fatal("expected error for empty name")
	}
	if validatePerson("n", "", "e") == nil {
		t.Fatal("expected error for empty mobile")
	}
	if validatePerson("n", "1", "") == nil {
		t.Fatal("expected error for empty email")
	}
	if err := validatePerson("n", "1", "e"); err != nil {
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
