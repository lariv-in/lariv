package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestPreferencesFormUsesLocationMap(t *testing.T) {
	var buf bytes.Buffer
	err := PreferencesForm(PreferencesView{
		Action:        "/prefs",
		Latitude:      "12.9716",
		Longitude:     "77.5946",
		RangeMeters:   "250",
		ShiftDuration: "8h30m",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		"<lariv-input-location",
		`latitude-name="attendance_latitude"`,
		`longitude-name="attendance_longitude"`,
		`range-name="attendance_range_meters"`,
		`latitude="12.9716"`,
		`longitude="77.5946"`,
		`range-meters="250"`,
		`label="Attendance location"`,
		"Clear the location to allow punches from anywhere",
		`<lariv-input-duration name="shift_duration"`,
		`label="Shift duration"`,
		`value="8h30m"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	// The map owns the three fields; separate text inputs would submit them twice.
	for _, gone := range []string{`<lariv-input-text name="attendance_latitude"`, `<lariv-input-text name="attendance_longitude"`, `<lariv-input-text name="attendance_range_meters"`} {
		if strings.Contains(html, gone) {
			t.Fatalf("unexpected %q", gone)
		}
	}
}
