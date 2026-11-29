package lib

import "testing"

func TestNormalizeQtyMeasure(t *testing.T) {
	for _, tc := range []struct {
		kind, unit, wantKind, wantUnit string
		wantErr                        bool
	}{
		{"", "", "quantity", "Number", false},
		{"quantity", "Dozen", "quantity", "Dozen", false},
		{"length", "", "length", "m", false},
		{"Weight", "kg", "weight", "kg", false},
		{"decimal", "", "decimal", "None", false},
		{"length", "kg", "", "", true},
		{"volume", "", "", "", true},
	} {
		kind, unit, err := normalizeQtyMeasure(tc.kind, tc.unit)
		if (err != nil) != tc.wantErr {
			t.Fatalf("normalizeQtyMeasure(%q, %q) err = %v, wantErr %v", tc.kind, tc.unit, err, tc.wantErr)
		}
		if kind != tc.wantKind || unit != tc.wantUnit {
			t.Fatalf("normalizeQtyMeasure(%q, %q) = %q, %q; want %q, %q", tc.kind, tc.unit, kind, unit, tc.wantKind, tc.wantUnit)
		}
	}
}

func TestQtyLabel(t *testing.T) {
	if got := qtyLabel("2", "cm"); got != "2 cm" {
		t.Fatalf("got %q", got)
	}
	if got := qtyLabel("2", "None"); got != "2" {
		t.Fatalf("got %q", got)
	}
}
