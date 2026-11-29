package lib

import (
	"testing"
	"time"
)

func TestFormatMovementNumber(t *testing.T) {
	feb := time.Date(2026, 2, 8, 0, 0, 0, 0, time.UTC)
	got := formatMovementNumber("SM/{{FISCAL_CODE}}/{{TYPE}}/{{FISCAL_SEQ}}", feb, 99, 7, kindOut)
	if got != "SM/25-26/OUT/7" {
		t.Fatalf("fiscal placeholder = %q", got)
	}
	got = formatMovementNumber("SM/{{TYPE}}/{{SEQ}}", feb, 3, 1, kindProcess)
	if got != "SM/PROCESS/3" {
		t.Fatalf("type seq = %q", got)
	}
	april := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	got = formatMovementNumber("", april, 42, 1, kindIn)
	if got != "SM-2026-42" {
		t.Fatalf("default format = %q", got)
	}
}
