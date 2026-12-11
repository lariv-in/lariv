package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseICSHolidays(t *testing.T) {
	sampleICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Google Inc//Google Calendar 70.9054//EN",
		"BEGIN:VEVENT",
		"DTSTART;VALUE=DATE:20260126",
		"DTEND;VALUE=DATE:20260127",
		"SUMMARY:Republic Day",
		"DESCRIPTION:Public holiday",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"DTSTART;VALUE=DATE:20260214",
		"SUMMARY:Valentine's Day",
		"DESCRIPTION:Observance\\nTo hide observances\\, go to Google Calendar Settings >",
		"  Holidays in India",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"DTSTART:20260815T000000Z",
		"SUMMARY:Independence Day\\, India",
		"DESCRIPTION:Public holiday\\; National",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"DTSTART;VALUE=DATE:20250126",
		"SUMMARY:Republic Day 2025",
		"DESCRIPTION:Public holiday",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"DTSTART;VALUE=DATE:20260501",
		"SUMMARY:",
		"DESCRIPTION:Public holiday",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n")

	got, err := parseICSHolidays(strings.NewReader(sampleICS), 2026)
	if err != nil {
		t.Fatalf("parseICSHolidays returned unexpected error: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 holidays for 2026, got %d: %+v", len(got), got)
	}

	if got[0].Date != "2026-01-26" || got[0].Title != "Republic Day" || got[0].Description != "Public holiday" {
		t.Errorf("unexpected first holiday: %+v", got[0])
	}
	if got[1].Date != "2026-02-14" || got[1].Title != "Valentine's Day" || got[1].Description != "Observance" {
		t.Errorf("unexpected second holiday: %+v", got[1])
	}
	if got[2].Date != "2026-08-15" || got[2].Title != "Independence Day, India" || got[2].Description != "Public holiday; National" {
		t.Errorf("unexpected third holiday: %+v", got[2])
	}
}

func TestFetchIndiaHolidays(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("expected GET, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART;VALUE=DATE:20261002\r\nSUMMARY:Gandhi Jayanti\r\nDESCRIPTION:Public holiday\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	}))
	defer srv.Close()

	got, err := fetchIndiaHolidays(context.Background(), srv.Client(), srv.URL, 2026)
	if err != nil {
		t.Fatalf("fetchIndiaHolidays returned unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Title != "Gandhi Jayanti" || got[0].Date != "2026-10-02" {
		t.Fatalf("unexpected holidays: %+v", got)
	}
}

func TestFetchIndiaHolidaysHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream down", http.StatusBadGateway)
	}))
	defer srv.Close()

	_, err := fetchIndiaHolidays(context.Background(), srv.Client(), srv.URL, 2026)
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("expected 502 error, got %v", err)
	}
}
