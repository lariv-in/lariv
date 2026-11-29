package lib

import (
	"bytes"
	"strings"
	"text/template"

	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

const defaultInvoiceTypstTemplate = `#set page(paper: "a4", margin: 1.1cm)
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

#let money(n) = [{{ if .CurrencySymbol }}{{ .CurrencySymbol }} {{ end }}#fmt-num(n)]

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
  if names.len() == 0 { [—] } else { names.join("\n") }
}

#let dict-sum-prefix(d, prefix) = {
  d.pairs()
    .filter(((name, _)) => name.starts-with(prefix))
    .map(((name, amt)) => amt)
    .sum(default: 0.0)
}

#let lines = (
{{ range .Lines }}  (
    desc: [{{ .Name }}],
    remarks: [{{ if .Remarks }}#text(size: 7.5pt, style: "italic")[{{ .Remarks }}]{{ end }}],
    hsn: "{{ .HSN }}",
    qty: {{ .Quantity }},
    qty_kind: "{{ .QtyKind }}",
    qty_unit: "{{ .QtyUnit }}",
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
    *Buyer (Bill to)* \
    *{{ .Customer }}*
  ],
  [
    *{{ .NumberLabel }}:* {{ .Number }} \
    *Dated:* {{ .Date }} \
    *Delivery Date:* {{ if .DeliveryDate }}{{ .DeliveryDate }}{{ else }}—{{ end }} \
    *Reference:* {{ .Reference }} \
    *E-Way Bill No.:* {{ if .EWayBillNumber }}{{ .EWayBillNumber }}{{ else }}—{{ end }}
  ],
)

#table(
  columns: (0.4fr, 1.5fr, 1.8fr, 0.7fr, 0.85fr, 0.85fr, 1fr),
  align: (center, left, left, right, right, center, right),
  [*Sl*], [*Name*], [*Remarks*], [*Qty*], [*Rate*], [*Taxes*], [*Amount*],
  ..lines.enumerate().map(((i, ln)) => (
    str(i + 1),
    ln.desc,
    ln.remarks,
    [#fmt-qty(ln.qty)#if ln.qty_unit not in ("", "None") [ #ln.qty_unit]],
    fmt-num(ln.rate),
    tax-label(ln),
    money(line-untaxed(ln)),
  )).flatten(),
)

#table(
  columns: (1.4fr, 1fr),
  [
    *Amount Chargeable (in words)* \
    {{ .GrandTotalWords }} \
    #text(size: 7.5pt)[E. & O.E.]
    {{ if .BankAccount }}
    #v(0.5em)
    *Company's Bank Details* \
    {{ .BankAccount }}
    {{ end }}
    {{ if .PaymentReference }}
    #v(0.5em)
    *Payment Communication:* {{ .PaymentReference }}
    {{ end }}
  ],
  table(
    columns: (1.4fr, 1fr),
    align: (left, right),
    [Untaxed Amount], money(untaxed-total),
    ..tax-totals.pairs().map(((name, amt)) => (name, money(amt))).flatten(),
    [*Total*], [*#money(grand-total)*],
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
      money(row.untaxed),
      money(sgst),
      money(cgst),
    )
  }).flatten(),
)

#table(
  columns: (1fr, 0.7fr),
  [
    {{ if eq .Kind "quotations" }}
    This is a Computer Generated Quotation
    {{ else if eq .Kind "drafts" }}
    This is a Computer Generated Draft Invoice
    {{ else }}
    *Declaration* \
    #text(size: 7.5pt)[This invoice shows the actual price of the goods described and that all particulars are true and correct. Interest of 24% P.A. will be charged if this bill remains unpaid after due date. Claim of any nature whatsoever will lapse unless raised in writing within 10 days from the due date of invoice.]
    #v(0.4em)
    This is a Computer Generated Invoice
    {{ end }}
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
	// QtyKind and QtyUnit describe the measure Quantity is expressed in.
	QtyKind string
	QtyUnit string
	Rate    string
	PreTax  string
	Taxes   []pdfTax
}

type pdfData struct {
	Kind             string
	Title            string
	DocHeading       string
	NumberLabel      string
	Number           string
	Date             string
	DeliveryDate     string
	Customer         string
	Reference        string
	EWayBillNumber   string
	PaymentReference string
	BankAccount      string
	Remarks          string
	CurrencySymbol   string
	Lines            []pdfLine
	Taxes            []pdfTax
	Subtotal         string
	TaxTotal         string
	GrandTotal       string
	GrandTotalWords  string
}

func renderInvoicePDF(tmplSrc string, data pdfData) (string, error) {
	if strings.TrimSpace(tmplSrc) == "" {
		tmplSrc = defaultInvoiceTypstTemplate
	}
	escaped := data
	escaped.Title = financecommon.TypstEscape(data.Title)
	escaped.DocHeading = financecommon.TypstEscape(data.DocHeading)
	escaped.NumberLabel = financecommon.TypstEscape(data.NumberLabel)
	escaped.Number = financecommon.TypstEscape(data.Number)
	escaped.Date = financecommon.TypstEscape(data.Date)
	escaped.DeliveryDate = financecommon.TypstEscape(data.DeliveryDate)
	escaped.Customer = financecommon.TypstEscape(data.Customer)
	escaped.Reference = financecommon.TypstEscape(data.Reference)
	escaped.EWayBillNumber = financecommon.TypstEscape(data.EWayBillNumber)
	escaped.PaymentReference = financecommon.TypstEscape(data.PaymentReference)
	escaped.BankAccount = financecommon.TypstEscape(data.BankAccount)
	escaped.Remarks = financecommon.TypstEscape(data.Remarks)
	escaped.CurrencySymbol = financecommon.TypstEscape(data.CurrencySymbol)
	escaped.GrandTotalWords = financecommon.TypstEscape(data.GrandTotalWords)
	escaped.Lines = make([]pdfLine, len(data.Lines))
	for i, ln := range data.Lines {
		ln.Name = financecommon.TypstEscape(ln.Name)
		ln.Remarks = financecommon.TypstEscape(ln.Remarks)
		ln.HSN = financecommon.TypstEscape(ln.HSN)
		ln.QtyKind = financecommon.TypstEscape(ln.QtyKind)
		ln.QtyUnit = financecommon.TypstEscape(ln.QtyUnit)
		ln.Taxes = escapePDFTaxes(ln.Taxes)
		escaped.Lines[i] = ln
	}
	escaped.Taxes = escapePDFTaxes(data.Taxes)

	tmpl, err := template.New("invoice").Parse(tmplSrc)
	if err != nil {
		return "", err
	}
	var src bytes.Buffer
	if err := tmpl.Execute(&src, escaped); err != nil {
		return "", err
	}
	return src.String(), nil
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
