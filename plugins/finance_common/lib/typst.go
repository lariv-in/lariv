package lib

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// TypstEscape escapes a string for safe interpolation inside Typst markup or string literals.
func TypstEscape(s string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`#`, `\#`,
		`[`, `\[`,
		`]`, `\]`,
		`<`, `\<`,
		`>`, `\>`,
		`*`, `\*`,
		`_`, `\_`,
		`$`, `\$`,
		`@`, `\@`,
		"`", "\\`",
		"\r", "",
		"\n", `\n`,
	)
	return r.Replace(s)
}

// FormatVariableLines turns a line's variable_values JSON into "Name: value" rows.
// Length and weight objects ({"value","unit"}) keep their unit. Keys are sorted
// lexicographically and formatted in title case with underscores replaced by spaces.
func FormatVariableLines(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err != nil || len(obj) == 0 {
		return nil
	}
	keys := make([]string, 0, len(obj))
	for key := range obj {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		text := variableValueText(obj[key])
		if text == "" {
			continue
		}
		out = append(out, displayVariableName(key)+": "+text)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func variableValueText(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	switch raw[0] {
	case '"':
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return ""
		}
		return strings.TrimSpace(s)
	case '{':
		var obj struct {
			Value json.RawMessage `json:"value"`
			Unit  string          `json:"unit"`
		}
		if json.Unmarshal(raw, &obj) != nil {
			return ""
		}
		mag := variableValueText(obj.Value)
		unit := strings.TrimSpace(obj.Unit)
		if mag == "" || unit == "" {
			return mag
		}
		return mag + " " + unit
	default:
		return strings.TrimSpace(string(raw))
	}
}

func displayVariableName(name string) string {
	parts := strings.Split(name, "_")
	titled := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		runes := []rune(part)
		titled = append(titled, strings.ToUpper(string(runes[0]))+strings.ToLower(string(runes[1:])))
	}
	if len(titled) == 0 {
		return name
	}
	return strings.Join(titled, " ")
}

var onesWords = []string{
	"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine",
	"Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen",
	"Seventeen", "Eighteen", "Nineteen",
}

var tensWords = []string{
	"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety",
}

func intToWords(n int64) string {
	if n == 0 {
		return "Zero"
	}
	if n < 0 {
		return "Minus " + intToWords(-n)
	}
	var parts []string
	scales := []struct {
		val  int64
		name string
	}{
		{1_000_000_000_000_000, "Quadrillion"},
		{1_000_000_000_000, "Trillion"},
		{1_000_000_000, "Billion"},
		{1_000_000, "Million"},
		{1_000, "Thousand"},
	}
	for _, sc := range scales {
		if n >= sc.val {
			parts = append(parts, belowThousand(n/sc.val)+" "+sc.name)
			n %= sc.val
		}
	}
	if n > 0 {
		parts = append(parts, belowThousand(n))
	}
	return strings.Join(parts, " ")
}

func belowThousand(n int64) string {
	if n >= 1000 {
		return intToWords(n)
	}
	var parts []string
	if n >= 100 {
		parts = append(parts, onesWords[n/100]+" Hundred")
		n %= 100
	}
	if n >= 20 {
		w := tensWords[n/10]
		if n%10 != 0 {
			w += " " + onesWords[n%10]
		}
		parts = append(parts, w)
	} else if n > 0 {
		parts = append(parts, onesWords[n])
	}
	return strings.Join(parts, " ")
}

// NumToWordsRupees formats a Decimal amount in Indian Rupees and Paise words.
func NumToWordsRupees(d formula.Decimal) string {
	abs := d.Abs()
	totalPaise := (abs.Scaled() + 5_000) / 10_000 // round to 2 decimal places
	rupees := totalPaise / 100
	paise := totalPaise % 100
	prefix := ""
	if d.Sign() < 0 {
		prefix = "Minus "
	}
	if paise == 0 {
		return prefix + "Rupees " + intToWords(rupees) + " Only"
	}
	return prefix + "Rupees " + intToWords(rupees) + " and " + intToWords(paise) + " Paise Only"
}
