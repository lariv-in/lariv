package lib

import (
	"fmt"
	"strings"
	"time"
)

const defaultMovementNumberFormat = "SM-{{YYYY}}-{{SEQ}}"

const (
	kindIn      = "in"
	kindOut     = "out"
	kindProcess = "process"
)

func kindLabel(kind string) string {
	switch kind {
	case kindIn:
		return "In"
	case kindOut:
		return "Out"
	case kindProcess:
		return "Process"
	default:
		return kind
	}
}

func kindToken(kind string) string {
	switch kind {
	case kindIn:
		return "IN"
	case kindOut:
		return "OUT"
	case kindProcess:
		return "PROCESS"
	default:
		return strings.ToUpper(kind)
	}
}

func kindHasPDF(kind string) bool {
	return kind == kindIn || kind == kindOut
}

func parseKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case kindIn:
		return kindIn, true
	case kindOut:
		return kindOut, true
	case kindProcess:
		return kindProcess, true
	default:
		return "", false
	}
}

// formatMovementNumber expands {{FISCAL_CODE}}, {{YYYY}}, {{YY}}, {{SEQ}},
// {{FISCAL_SEQ}}, and {{TYPE}} in UTC, falling back to defaultMovementNumberFormat.
func formatMovementNumber(format string, datetime time.Time, seq, fiscalSeq int64, kind string) string {
	if strings.TrimSpace(format) == "" {
		format = defaultMovementNumberFormat
	}
	dt := datetime.UTC()
	code, _, _ := fiscalBounds(dt)
	return strings.NewReplacer(
		"{{FISCAL_CODE}}", code,
		"{{YYYY}}", fmt.Sprintf("%04d", dt.Year()),
		"{{YY}}", fmt.Sprintf("%02d", dt.Year()%100),
		"{{SEQ}}", fmt.Sprintf("%d", seq),
		"{{FISCAL_SEQ}}", fmt.Sprintf("%d", fiscalSeq),
		"{{TYPE}}", kindToken(kind),
	).Replace(format)
}

// fiscalBounds returns the Indian fiscal-year code (April–March) and the half-open UTC range.
func fiscalBounds(dt time.Time) (code string, start, end time.Time) {
	dt = dt.UTC()
	year := dt.Year()
	if dt.Month() < time.April {
		year--
	}
	code = fmt.Sprintf("%02d-%02d", year%100, (year+1)%100)
	start = time.Date(year, time.April, 1, 0, 0, 0, 0, time.UTC)
	end = time.Date(year+1, time.April, 1, 0, 0, 0, 0, time.UTC)
	return code, start, end
}
