package lib

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
	"time"
)

// NumberTemplateData holds the context available to document number text/templates.
type NumberTemplateData struct {
	Seq        int64
	FiscalYear string
	FiscalCode string
	Year       string
	ShortYear  string
	Month      string
	Day        string
	Date       time.Time
	Kind       string
}

// NewNumberTemplateData constructs NumberTemplateData for a sequence value, timestamp, and document kind.
func NewNumberTemplateData(seq int64, dt time.Time, kind string) NumberTemplateData {
	utc := dt.UTC()
	fy := FiscalYearForTime(utc)
	return NumberTemplateData{
		Seq:        seq,
		FiscalYear: fy.Label,
		FiscalCode: fy.Code,
		Year:       fmt.Sprintf("%04d", utc.Year()),
		ShortYear:  fmt.Sprintf("%02d", utc.Year()%100),
		Month:      fmt.Sprintf("%02d", int(utc.Month())),
		Day:        fmt.Sprintf("%02d", utc.Day()),
		Date:       utc,
		Kind:       kind,
	}
}

var legacyNumberPlaceholderReplacer = strings.NewReplacer(
	"{{FISCAL_CODE}}", "{{.FiscalCode}}",
	"{{FISCAL_YEAR}}", "{{.FiscalYear}}",
	"{{YYYY}}", "{{.Year}}",
	"{{YY}}", "{{.ShortYear}}",
	"{{MM}}", "{{.Month}}",
	"{{DD}}", "{{.Day}}",
	"{{POSTED_SEQ}}", "{{.Seq}}",
	"{{FISCAL_POSTED_SEQ}}", "{{.Seq}}",
)

var numberTemplateFuncs = template.FuncMap{
	"upper": strings.ToUpper,
	"lower": strings.ToLower,
	"trim":  strings.TrimSpace,
	"pad": func(width int, v any) string {
		return fmt.Sprintf("%0*v", width, v)
	},
}

// parseNumberTemplate rewrites legacy {{POSTED_SEQ}}-style tokens into Go
// text/template actions and enforces missingkey=error so typos fail validation.
func parseNumberTemplate(tmplStr string) (*template.Template, error) {
	normalized := legacyNumberPlaceholderReplacer.Replace(tmplStr)
	return template.New("doc_number").Option("missingkey=error").Funcs(numberTemplateFuncs).Parse(normalized)
}

// ValidateNumberTemplate checks that tmplStr is a valid Go text/template for document numbering.
func ValidateNumberTemplate(tmplStr string) error {
	tmpl, err := parseNumberTemplate(tmplStr)
	if err != nil {
		return fmt.Errorf("invalid number template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, NewNumberTemplateData(1, time.Now().UTC(), "DOC")); err != nil {
		return fmt.Errorf("invalid number template: %w", err)
	}
	return nil
}

// RenderNumberTemplate renders a document number using Go text/template syntax,
// while remaining backwards-compatible with legacy {{POSTED_SEQ}}-style placeholders.
func RenderNumberTemplate(tmplStr string, data NumberTemplateData) (string, error) {
	tmpl, err := parseNumberTemplate(tmplStr)
	if err != nil {
		return "", fmt.Errorf("parse number template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute number template: %w", err)
	}
	return strings.TrimSpace(buf.String()), nil
}
