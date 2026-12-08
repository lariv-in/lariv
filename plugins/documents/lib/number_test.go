package lib

import (
	"testing"
	"time"
)

func TestFormatDocumentNumber(t *testing.T) {
	dt := time.Date(2026, time.May, 9, 10, 0, 0, 0, time.UTC)

	if got := formatDocumentNumber("", dt, 7); got != "DOC-2026-7" {
		t.Errorf("default format = %q, want DOC-2026-7", got)
	}
	if got := formatDocumentNumber("DOC/{{FISCAL_CODE}}/{{YY}}{{MM}}{{DD}}-{{SEQ}}", dt, 12); got != "DOC/26-27/260509-12" {
		t.Errorf("custom format = %q, want DOC/26-27/260509-12", got)
	}
}
