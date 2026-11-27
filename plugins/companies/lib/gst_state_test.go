package lib

import "testing"

func TestStateWithCode(t *testing.T) {
	cases := []struct {
		state string
		gstin string
		want  string
	}{
		{"Karnataka", "", "29 — KARNATAKA"},
		{" 29 ", "", "29 — KARNATAKA"},
		{"07", "", "7 — DELHI"},
		{"odisha", "", "21 — ORISSA"},
		{"Dadra and Nagar Haveli and Daman and Diu", "", "26 — DADRA AND NAGAR HAVELI & DAMAN AND DIU"},
		{"  ", "29ABCDE1234F1Z5", ""},
		{"Custom Place", "27ABCDE1234F1Z5", "Custom Place (27)"},
		{"Custom Place", "not-a-gstin", "Custom Place"},
	}
	for _, tc := range cases {
		if got := StateWithCode(tc.state, tc.gstin); got != tc.want {
			t.Errorf("StateWithCode(%q, %q) = %q, want %q", tc.state, tc.gstin, got, tc.want)
		}
	}
}

func TestParseState(t *testing.T) {
	if got, err := ParseState("  "); err != nil || got != nil {
		t.Fatalf("ParseState(blank) = (%v, %v), want (nil, nil)", got, err)
	}
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"27", "27"},
		{" 7 ", "7"},
		{"Maharashtra", "27"},
		{"odisha", "21"},
	} {
		got, err := ParseState(tc.in)
		if err != nil || got == nil || *got != tc.want {
			t.Errorf("ParseState(%q) = (%v, %v), want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"25", "Atlantis"} {
		if _, err := ParseState(bad); err == nil {
			t.Errorf("ParseState(%q) expected error, got nil", bad)
		}
	}
}

func TestGSTStateCodeAndDropdownValue(t *testing.T) {
	for _, tc := range []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"Karnataka", "29", true},
		{"07", "07", true},
		{"27AAAAA0000A1Z5", "27", true},
		{"25AAAAA0000A1Z5", "25", true},
		{"", "", false},
	} {
		got, ok := GSTStateCode(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("GSTStateCode(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
	if got := DropdownValue(" maharashtra "); got != "27" {
		t.Errorf("DropdownValue = %q, want 27", got)
	}
}

func TestFormattedAddressForTypst(t *testing.T) {
	s1 := "12 MG Road"
	city := "Bengaluru"
	state := "Karnataka"
	c := Company{
		AddressLine1: &s1,
		City:         &city,
		State:        &state,
	}
	want := `12 MG Road \ Bengaluru \ 29 — KARNATAKA`
	if got := c.FormattedAddressForTypst(); got != want {
		t.Errorf("FormattedAddressForTypst() = %q, want %q", got, want)
	}
}
