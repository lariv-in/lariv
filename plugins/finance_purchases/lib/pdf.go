package lib

import (
	"bytes"
	"context"
	"strings"
	"text/template"

	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

const defaultPurchaseTypstTemplate = `#set page(paper: "a4", margin: 1.1cm)
#set text(font: "Liberation Sans", size: 8.5pt)
#set table(stroke: 0.4pt, inset: 5pt)

#let fmt-num(n) = {
  let v = calc.round(n, digits: 2)
  let s = str(v)
  let parts = s.split(".")
  let whole = parts.at(0)
  let frac = if parts.len() > 1 {
    let f = parts.at(1)
    if f.len() == 1 { "." + f + "0" } else { "." + f }
  } else { ".00" }
  let grouped = {
    let chars = whole.clusters().rev()
    let out = ()
    for (i, c) in chars.enumerate() {
      out = (c,) + out
      if calc.rem(i + 1, 3) == 0 and i + 1 < chars.len() {
        out = (",",) + out
      }
    }
    out.join()
  }
  [#grouped#frac]
}

#let inr(n) = [{{ if .CurrencySymbol }}{{ .CurrencySymbol }} {{ else }}₹ {{ end }}#fmt-num(n)]

#let fmt-qty(q) = {
  let s = str(calc.round(q, digits: 2))
  if not s.contains(".") { s + ".00" }
  else if s.split(".").at(1).len() == 1 { s + "0" }
  else { s }
}

#let pct(v) = float(str(v).trim("%")) / 100.0
#let line-untaxed(ln) = float(str(ln.qty)) * float(str(ln.rate))
#let line-tax-amt(base, t) = base * pct(t.pct)
#let tax-label(ln) = {
  let names = ln.taxes.map(t => t.name)
  if names.len() == 0 { [—] } else { names.join(", ") }
}

#let dict-sum-prefix(d, prefix) = {
  d.pairs()
    .filter(((name, _)) => name.starts-with(prefix))
    .map(((name, amt)) => amt)
    .sum(default: 0.0)
}

#let lines = (
{{ range .Lines }}  (
    desc: [{{ .Name }}{{ if .Remarks }} \
#text(size: 7.5pt, style: "italic", fill: luma(110))[{{ .Remarks }}]{{ end }}],
    hsn: "{{ .HSN }}",
    qty: {{ .Quantity }},
    rate: {{ .Rate }},
    taxes: (
{{ range .Taxes }}      (name: "{{ .Name }}", pct: {{ .Percentage }}, kind: "{{ .TaxType }}"),
{{ end }}    ),
  ),
{{ end }})

#let header-taxes = (
{{ range .Taxes }}  (name: "{{ .Name }}", pct: {{ .Percentage }}, kind: "{{ .TaxType }}"),
{{ end }})

#let untaxed-total = lines.map(line-untaxed).sum(default: 0.0)
#let line-tax-ids = {
  let ids = (:)
  for ln in lines {
    for t in ln.taxes { ids.insert(t.name, true) }
  }
  ids
}
#let header-only-taxes = header-taxes.filter(t => t.name not in line-tax-ids)

#let tax-totals = {
  let m = (:)
  let use-line-tax-amounts = header-only-taxes.len() == 0
  for ln in lines {
    let base = line-untaxed(ln)
    if use-line-tax-amounts {
      for t in ln.taxes {
        let k = t.name
        let prev = m.at(k, default: 0.0)
        m.insert(k, prev + line-tax-amt(base, t))
      }
    }
  }
  let base = untaxed-total
  for t in header-only-taxes {
    let k = t.name
    let prev = m.at(k, default: 0.0)
    m.insert(k, prev + line-tax-amt(base, t))
  }
  m
}

#let hsn-sgst-cgst(row) = {
  let share = if untaxed-total > 0.0 { row.untaxed / untaxed-total } else { 0.0 }
  let sgst = dict-sum-prefix(row.taxes, "SGST")
  let cgst = dict-sum-prefix(row.taxes, "CGST")
  if sgst > 0.0 or cgst > 0.0 {
    (sgst, cgst)
  } else {
    (
      dict-sum-prefix(tax-totals, "SGST") * share,
      dict-sum-prefix(tax-totals, "CGST") * share,
    )
  }
}

#let withholding-total = {
  let s = 0.0
  if lines.len() > 0 {
    for (name, amt) in tax-totals {
      let t = lines.at(0).taxes.find(t => t.name == name)
      if t != none and t.kind == "withholding" { s += amt }
    }
  }
  for t in header-only-taxes {
    if t.kind == "withholding" { s += line-tax-amt(untaxed-total, t) }
  }
  s
}

#let levied-total = tax-totals.values().sum(default: 0.0) - withholding-total
#let grand-total = untaxed-total + levied-total - withholding-total

#let hsn-groups = {
  let g = (:)
  for ln in lines {
    let key = ln.hsn
    let prev = g.at(key, default: (qty: 0.0, untaxed: 0.0, taxes: (:)))
    let base = line-untaxed(ln)
    let tax-map = prev.taxes
    for t in ln.taxes {
      let k = t.name
      tax-map.insert(k, tax-map.at(k, default: 0.0) + line-tax-amt(base, t))
    }
    g.insert(key, (
      qty: prev.qty + float(str(ln.qty)),
      untaxed: prev.untaxed + base,
      taxes: tax-map,
      pct: if ln.taxes.len() > 0 {
        (ln.taxes.map(t => pct(t.pct)).sum(default: 0.0) * 100.0)
      } else { 0.0 },
    ))
  }
  g
}

#align(center)[
  *{{ .DocHeading }}* \
  (ORIGINAL FOR RECIPIENT)
]
#v(0.6em)

#table(
  columns: (1fr, 1fr),
  [
    *Buyer (Vendor)* \
    *{{ .Vendor }}*
  ],
  [
    *Purchase No.:* {{ .Number }} \
    *Dated:* {{ .Date }} \
    *Delivery Date:* {{ if .DeliveryDate }}{{ .DeliveryDate }}{{ else }}—{{ end }} \
    *Reference:* {{ .Reference }}
  ],
)

#table(
  columns: (0.4fr, 2.4fr, 0.9fr, 0.7fr, 0.85fr, 1.2fr, 1fr),
  align: (center, left, center, right, right, center, right),
  [*Sl*], [*Particulars*], [*HSN/SAC*], [*Qty*], [*Rate*], [*Taxes*], [*Amount*],
  ..lines.enumerate().map(((i, ln)) => (
    str(i + 1),
    ln.desc,
    ln.hsn,
    fmt-qty(ln.qty),
    fmt-num(ln.rate),
    tax-label(ln),
    inr(line-untaxed(ln)),
  )).flatten(),
)

#table(
  columns: (1.4fr, 1fr),
  [
    *Amount Chargeable (in words)* \
    {{ .GrandTotalWords }} \
    #text(size: 7.5pt)[E. & O.E.]
  ],
  table(
    columns: (1.4fr, 1fr),
    align: (left, right),
    [Untaxed Amount], inr(untaxed-total),
    ..tax-totals.pairs().map(((name, amt)) => (name, inr(amt))).flatten(),
    [*Total*], [*#inr(grand-total)*],
  ),
)

#table(
  columns: (1.1fr, 0.7fr, 0.7fr, 1.2fr, 1.1fr, 1.1fr),
  align: (left, right, right, right, right, right),
  [*HSN/SAC*], [*Qty*], [*Rate %*], [*Taxable Value*], [*SGST*], [*CGST*],
  ..hsn-groups.pairs().map(((hsn, row)) => {
    let (sgst, cgst) = hsn-sgst-cgst(row)
    (
      hsn,
      str(calc.round(row.qty, digits: 1)),
      str(calc.round(row.pct, digits: 1)),
      inr(row.untaxed),
      inr(sgst),
      inr(cgst),
    )
  }).flatten(),
)

#table(
  columns: (1fr, 0.7fr),
  [
    This is a Computer Generated Purchase
    {{ if .Remarks }}
    \
    {{ .Remarks }}
    {{ end }}
  ],
  align(center)[
    #v(2.0cm)
    Authorised Signatory
  ],
)
`

type pdfTax struct {
	Name       string
	Percentage string
	TaxType    string
}

type pdfLine struct {
	Name     string
	Remarks  string
	HSN      string
	Quantity string
	Rate     string
	PreTax   string
	Taxes    []pdfTax
}

type pdfData struct {
	Title           string
	DocHeading      string
	Number          string
	Date            string
	DeliveryDate    string
	Vendor          string
	Reference       string
	Remarks         string
	CurrencySymbol  string
	Lines           []pdfLine
	Taxes           []pdfTax
	Subtotal        string
	TaxTotal        string
	GrandTotal      string
	GrandTotalWords string
}

func renderPurchasePDF(ctx context.Context, tmplSrc string, data pdfData) ([]byte, error) {
	if strings.TrimSpace(tmplSrc) == "" {
		tmplSrc = defaultPurchaseTypstTemplate
	}
	escaped := data
	escaped.Title = financecommon.TypstEscape(data.Title)
	escaped.DocHeading = financecommon.TypstEscape(data.DocHeading)
	escaped.Number = financecommon.TypstEscape(data.Number)
	escaped.Date = financecommon.TypstEscape(data.Date)
	escaped.DeliveryDate = financecommon.TypstEscape(data.DeliveryDate)
	escaped.Vendor = financecommon.TypstEscape(data.Vendor)
	escaped.Reference = financecommon.TypstEscape(data.Reference)
	escaped.Remarks = financecommon.TypstEscape(data.Remarks)
	escaped.CurrencySymbol = financecommon.TypstEscape(data.CurrencySymbol)
	escaped.GrandTotalWords = financecommon.TypstEscape(data.GrandTotalWords)
	escaped.Lines = make([]pdfLine, len(data.Lines))
	for i, ln := range data.Lines {
		ln.Name = financecommon.TypstEscape(ln.Name)
		ln.Remarks = financecommon.TypstEscape(ln.Remarks)
		ln.HSN = financecommon.TypstEscape(ln.HSN)
		ln.Taxes = escapePDFTaxes(ln.Taxes)
		escaped.Lines[i] = ln
	}
	escaped.Taxes = escapePDFTaxes(data.Taxes)

	tmpl, err := template.New("purchase").Parse(tmplSrc)
	if err != nil {
		return nil, err
	}
	var src bytes.Buffer
	if err := tmpl.Execute(&src, escaped); err != nil {
		return nil, err
	}
	return financecommon.CompileTypstPDF(ctx, src.String(), nil)
}

func escapePDFTaxes(in []pdfTax) []pdfTax {
	out := make([]pdfTax, len(in))
	for i, t := range in {
		t.Name = financecommon.TypstEscape(t.Name)
		t.TaxType = financecommon.TypstEscape(t.TaxType)
		out[i] = t
	}
	return out
}

func formatGrandTotalWords(d formula.Decimal) string {
	return financecommon.NumToWordsRupees(d)
}
