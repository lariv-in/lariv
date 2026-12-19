package lib

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
)

// StateChoice represents one GST place-of-supply option `(code, "code — NAME")`.
type StateChoice struct {
	Code  string
	Label string
}

// GSTStateChoices lists all 38 valid GST place-of-supply codes stored on companies.state.
// Single-digit codes are stored unpadded ("1"–"9"); retired codes (such as 25 and 28) are omitted.
var GSTStateChoices = []StateChoice{
	{"1", "1 — JAMMU AND KASHMIR"},
	{"2", "2 — HIMACHAL PRADESH"},
	{"3", "3 — PUNJAB"},
	{"4", "4 — CHANDIGARH"},
	{"5", "5 — UTTARAKHAND"},
	{"6", "6 — HARYANA"},
	{"7", "7 — DELHI"},
	{"8", "8 — RAJASTHAN"},
	{"9", "9 — UTTAR PRADESH"},
	{"10", "10 — BIHAR"},
	{"11", "11 — SIKKIM"},
	{"12", "12 — ARUNACHAL PRADESH"},
	{"13", "13 — NAGALAND"},
	{"14", "14 — MANIPUR"},
	{"15", "15 — MIZORAM"},
	{"16", "16 — TRIPURA"},
	{"17", "17 — MEGHALAYA"},
	{"18", "18 — ASSAM"},
	{"19", "19 — WEST BENGAL"},
	{"20", "20 — JHARKHAND"},
	{"21", "21 — ORISSA"},
	{"22", "22 — CHHATTISGARH"},
	{"23", "23 — MADHYA PRADESH"},
	{"24", "24 — GUJARAT"},
	{"26", "26 — DADRA AND NAGAR HAVELI & DAMAN AND DIU"},
	{"27", "27 — MAHARASHTRA"},
	{"29", "29 — KARNATAKA"},
	{"30", "30 — GOA"},
	{"31", "31 — LAKSHADWEEP"},
	{"32", "32 — KERALA"},
	{"33", "33 — TAMIL NADU"},
	{"34", "34 — PUDUCHERRY"},
	{"35", "35 — ANDAMAN AND NICOBAR"},
	{"36", "36 — TELANGANA"},
	{"37", "37 — ANDHRA PRADESH"},
	{"38", "38 — LADAKH"},
	{"97", "97 — OTHER TERRITORY"},
	{"99", "99 — OTHER COUNTRY"},
}

var stateAliases = map[string]string{
	"ODISHA":                      "21",
	"PONDICHERRY":                 "34",
	"ANDAMAN AND NICOBAR ISLANDS": "35",
}

// ParseState converts blank to nil, or a known GST code, dropdown label, or state name to its canonical code.
func ParseState(raw string) (*string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	code, ok := unpaddedCode(trimmed)
	if !ok {
		return nil, errors.New("select a state from the list")
	}
	return &code, nil
}

// DropdownValue returns the canonical select value for raw when known, or trimmed raw otherwise.
func DropdownValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if code, ok := unpaddedCode(trimmed); ok {
		return code
	}
	return trimmed
}

// GSTStateCode returns the two-digit GST code for a stored state or GSTIN.
// When raw is not a recognized state name or label, it extracts the first two
// consecutive ASCII digits and returns them (zero-padded only when recognized).
func GSTStateCode(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	if code, ok := unpaddedCode(trimmed); ok {
		return padCode(code), true
	}
	var digits strings.Builder
	for _, r := range trimmed {
		if digits.Len() == 0 && (r < '0' || r > '9') {
			continue
		}
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
			if digits.Len() == 2 {
				break
			}
		} else {
			break
		}
	}
	d := digits.String()
	if len(d) != 2 {
		return "", false
	}
	if code, ok := unpaddedCode(d); ok {
		return padCode(code), true
	}
	return d, true
}

// StateWithCode formats state for the company detail page.
// A known name or GST code becomes "code — NAME"; an unknown name keeps its text and
// appends a known GSTIN two-digit prefix in parentheses when available.
func StateWithCode(state, gstin string) string {
	trimmed := strings.TrimSpace(state)
	if trimmed == "" {
		return ""
	}
	if label, ok := labelFor(trimmed); ok {
		return label
	}
	if code, ok := gstinStateCode(gstin); ok {
		return trimmed + " (" + code + ")"
	}
	return trimmed
}

func labelFor(raw string) (string, bool) {
	code, ok := unpaddedCode(raw)
	if !ok {
		return "", false
	}
	for _, ch := range GSTStateChoices {
		if ch.Code == code {
			return ch.Label, true
		}
	}
	return "", false
}

func unpaddedCode(raw string) (string, bool) {
	for _, ch := range GSTStateChoices {
		if strings.EqualFold(ch.Label, raw) {
			return ch.Code, true
		}
	}
	if code, ok := canonicalCode(raw); ok {
		return code, true
	}
	name := normalizeStateName(raw)
	if name == "" {
		return "", false
	}
	for _, ch := range GSTStateChoices {
		if normalizeStateName(stateNameFromLabel(ch.Label)) == name {
			return ch.Code, true
		}
	}
	if code, ok := stateAliases[name]; ok {
		return code, true
	}
	return "", false
}

func canonicalCode(digits string) (string, bool) {
	if digits == "" || len(digits) > 2 {
		return "", false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return "", false
		}
	}
	parsed, err := strconv.Atoi(digits)
	if err != nil {
		return "", false
	}
	for _, ch := range GSTStateChoices {
		c, err := strconv.Atoi(ch.Code)
		if err == nil && c == parsed {
			return ch.Code, true
		}
	}
	return "", false
}

func gstinStateCode(gstin string) (string, bool) {
	trimmed := strings.TrimSpace(gstin)
	if len(trimmed) < 2 {
		return "", false
	}
	if trimmed[0] < '0' || trimmed[0] > '9' || trimmed[1] < '0' || trimmed[1] > '9' {
		return "", false
	}
	return canonicalCode(trimmed[:2])
}

func stateNameFromLabel(label string) string {
	if _, after, ok := strings.Cut(label, " — "); ok {
		return after
	}
	return label
}

func padCode(code string) string {
	if len(code) == 1 {
		return "0" + code
	}
	return code
}

// normalizeStateName expands "&" to " AND " and collapses non-ASCII/punctuation
// to single spaces in uppercase so spelling variants match GSTStateChoices and stateAliases.
func normalizeStateName(raw string) string {
	expanded := strings.ReplaceAll(raw, "&", " AND ")
	var b strings.Builder
	for _, r := range expanded {
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(unicode.ToUpper(r))
		} else {
			b.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
