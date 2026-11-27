package lib

import (
	"bytes"
	"context"
	"strings"
	"text/template"

	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

const defaultInvoiceTypstTemplate = `#set page(paper: "a4", margin: 18mm)
#set text(size: 10pt)
= {{ .Title }}
*Number:* {{ .Number }} \
*Date:* {{ .Date }} \
*Customer:* {{ .Customer }} \
{{ if .Reference }}*Reference:* {{ .Reference }} \{{ end }}

#table(
  columns: (1fr, auto, auto, auto),
  [*Item*], [*Qty*], [*Rate*], [*Pre-Tax*],
  {{ range .Lines }}[{{ .Name }}], [{{ .Quantity }}], [{{ .Rate }}], [{{ .PreTax }}],
  {{ end }}
)

*Subtotal:* {{ .Subtotal }} \
*Tax:* {{ .TaxTotal }} \
*Grand Total:* {{ .GrandTotal }} ({{ .GrandTotalWords }})
`

type pdfLine struct {
	Name     string
	Quantity string
	Rate     string
	PreTax   string
}

type pdfData struct {
	Title           string
	Number          string
	Date            string
	Customer        string
	Reference       string
	Lines           []pdfLine
	Subtotal        string
	TaxTotal        string
	GrandTotal      string
	GrandTotalWords string
}

func renderInvoicePDF(ctx context.Context, tmplSrc string, data pdfData) ([]byte, error) {
	if strings.TrimSpace(tmplSrc) == "" {
		tmplSrc = defaultInvoiceTypstTemplate
	}
	escaped := data
	escaped.Title = financecommon.TypstEscape(data.Title)
	escaped.Number = financecommon.TypstEscape(data.Number)
	escaped.Date = financecommon.TypstEscape(data.Date)
	escaped.Customer = financecommon.TypstEscape(data.Customer)
	escaped.Reference = financecommon.TypstEscape(data.Reference)
	escaped.GrandTotalWords = financecommon.TypstEscape(data.GrandTotalWords)
	for i := range escaped.Lines {
		escaped.Lines[i].Name = financecommon.TypstEscape(escaped.Lines[i].Name)
	}

	tmpl, err := template.New("invoice").Parse(tmplSrc)
	if err != nil {
		return nil, err
	}
	var src bytes.Buffer
	if err := tmpl.Execute(&src, escaped); err != nil {
		return nil, err
	}
	return financecommon.CompileTypstPDF(ctx, src.String(), nil)
}

func formatGrandTotalWords(d formula.Decimal) string {
	return financecommon.NumToWordsRupees(d)
}
