package lib

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func sampleInvoicePDF() invoicePDF {
	root := pdfRoot{
		ID:               7,
		Number:           "INV-2026-0001",
		References:       [][2]string{{"Reference", "PO-123"}, {"Docket", "DOC-456"}},
		PaymentReference: "NEFT-456",
		BankAccount:      "HDFC 000123",
		Remarks:          "Thank you for your business",
		Datetime:         "2026-11-28T10:00:00Z",
		DatetimeDisplay:  "28/11/2026",
		DatetimeYear:     2026,
		DatetimeMonth:    11,
		DatetimeDay:      28,
		DeliveryDate:     "2026-11-29",
		CustomerID:       3,
		Customer: pdfCustomer{
			PDFPartyFields: financecommon.PDFPartyFields{
				ID: 3, Name: "Acme Corp <test@acme.com>", Address: "1 Harbour Road",
				Phone: "+91 98765 43210", Email: "billing@example.com", GSTIN: "27AAAAA0000A1Z5",
			},
			CustomerType: "business",
		},
		PaymentTerm: financecommon.PDFPaymentTerm{
			ID: 1, Summary: "01/12/2026: 1,180.00",
			Lines: []financecommon.PDFPaymentTermLine{financecommon.NewPDFPaymentTermLine("01/12/2026", "1,180.00")},
		},
		Taxes: []financecommon.PDFTax{},
		Lines: []pdfLine{{
			ID: 1, ProductID: 9,
			Product: financecommon.PDFProduct{
				ID: 9, Name: "Consulting Service <img src=x onerror=alert(1)>", ProductType: "Services", HSNCode: 998314,
				VariableTypes: map[string]any{},
			},
			Quantity: "2", QtyKind: "quantity", QtyUnit: "Number", Rate: "1000", Amount: "2000.00",
			Remarks:       "Phase 1 delivery",
			Variables:     map[string]any{},
			VariableLines: []string{"Length: 2 cm"},
			Taxes: []financecommon.PDFTax{
				{ID: 1, Name: "CGST 9%", Percentage: "9", TaxType: "levied"},
				{ID: 2, Name: "SGST 9%", Percentage: "9", TaxType: "levied"},
			},
		}},
		Payments: []financecommon.PDFPayment{{ID: 1, Amount: "500.00", Datetime: "2026-11-28T10:00:00Z", DatetimeDisplay: "28/11/2026"}},

		CurrencySymbol: "₹",
		CompanyName:    "Northwind Traders",
		CompanyAddress: "2 Dock Street",
		CompanyPhone:   "+91 11111 22222",
		CompanyGSTIN:   "29BBBBB1111B1Z5",
		PlaceOfSupply:  "27 — MAHARASHTRA",
		InvoiceType:    "partially paid",
	}
	grand, _ := formula.ParseDecimal("2360")
	return invoicePDF{Root: root, Title: root.Number, GrandTotal: grand}
}

func TestRenderInvoicePDFParity(t *testing.T) {
	src, _, err := renderInvoicePDF(context.Background(), nil, "", sampleInvoicePDF(), nil)
	if err != nil {
		t.Fatalf("renderInvoicePDF failed: %v", err)
	}
	for _, want := range []string{
		"INV-2026-0001",
		"*Reference:* PO-123",
		"*Docket:* DOC-456",
		`Acme Corp \<test\@acme.com\>`,
		`Consulting Service \<img src=x onerror=alert(1)\>`,
		"Rupees Two Thousand Three Hundred Sixty Only",
		"TAX INVOICE",
		"(PARTIALLY PAID)",
		"Northwind Traders",
		"1 Harbour Road",
		"GSTIN/UIN: 27AAAAA0000A1Z5",
		"Place of Supply: 27 — MAHARASHTRA",
		`#link("mailto:billing@example.com")`,
		`#text(size: 7.5pt, style: "italic")[Phase 1 delivery]`,
		"#text(size: 7.5pt)[Length: 2 cm]",
		`hsn: "998314"`,
		`(name: "CGST 9%", pct: 9, kind: "levied")`,
		`(amount: 500.00, date: "28/11/2026")`,
		`(due: "01/12/2026", amount: "1,180.00")`,
		"[*Amount Due*]",
		"for *Northwind Traders*",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("typst source missing %q\n%s", want, src)
		}
	}
	for _, banned := range []string{"luma", "fill:", "opacity", "transparent", "grey", "gray", "<no value>"} {
		if strings.Contains(strings.ToLower(src), banned) {
			t.Fatalf("typst source contains %q\n%s", banned, src)
		}
	}
	compileTypst(t, src)
}

func TestRenderInvoicePDFDraftHasNoNumber(t *testing.T) {
	doc := sampleInvoicePDF()
	doc.Root.Number = ""
	doc.Root.InvoiceType = "draft"
	src, _, err := renderInvoicePDF(context.Background(), nil, "", doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"DRAFT INVOICE", `Draft \#7`} {
		if !strings.Contains(src, want) {
			t.Fatalf("typst source missing %q", want)
		}
	}
	compileTypst(t, src)
}

func TestRenderInvoicePDFExtrasAndSites(t *testing.T) {
	extras := map[string]any{"Sites": []any{map[string]any{"Name": "Pune <HQ>"}, map[string]any{"Name": "Goa"}}}
	src, _, err := renderInvoicePDF(context.Background(), nil, "", sampleInvoicePDF(), extras)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(src, `Pune \<HQ\>, Goa`) {
		t.Fatalf("sites not rendered:\n%s", src)
	}
	compileTypst(t, src)
}

func TestRenderInvoicePDFCustomTemplate(t *testing.T) {
	tmpl := `{{ .Number }}|{{ typst .Customer.Name }}|{{ if .Customer.CIN }}cin{{ else }}nocin{{ end }}|{{ num2words 21 }}|{{ range $i, $l := .Lines }}{{ $i }}:{{ $l.Product.HSNCode }}{{ end }}`
	src, _, err := renderInvoicePDF(context.Background(), nil, tmpl, sampleInvoicePDF(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := `INV-2026-0001|Acme Corp \<test\@acme.com\>|nocin|Twenty One|0:998314`; src != want {
		t.Fatalf("got %q want %q", src, want)
	}
}

func TestRenderInvoicePDFUndefinedNameFails(t *testing.T) {
	_, _, err := renderInvoicePDF(context.Background(), nil, `{{ .NoSuchField }}`, sampleInvoicePDF(), nil)
	if err == nil {
		t.Fatal("expected an error printing an undefined name")
	}
	if _, _, err := renderInvoicePDF(context.Background(), nil, `{{ if .NoSuchField }}x{{ end }}ok`, sampleInvoicePDF(), nil); err != nil {
		t.Fatalf("testing an undefined name must be allowed: %v", err)
	}
}

func TestRenderInvoicePDFJinjaGetsHint(t *testing.T) {
	_, _, err := renderInvoicePDF(context.Background(), nil, `{% if CurrencySymbol %}{{ CurrencySymbol }}{% endif %}`, sampleInvoicePDF(), nil)
	if err == nil || !strings.Contains(err.Error(), "jinja_to_gotemplate.py") {
		t.Fatalf("expected a Jinja hint naming the converter, got %v", err)
	}
}

// TestRustExampleTemplateConverts runs the Python converter over the Rust
// example invoice and renders the result with the same context.
func TestRustExampleTemplateConverts(t *testing.T) {
	converted := convertRustTemplate(t, "plugins/finance_invoices/src/templates/example_invoice_pdf_template.typ.tmpl")
	// The Rust template prints free text raw, so give it text that is safe as Typst markup.
	doc := sampleInvoicePDF()
	doc.Root.Customer.Name = "Acme Corp"
	doc.Root.Lines[0].Product.Name = "Consulting Service"
	src, _, err := renderInvoicePDF(context.Background(), nil, converted, doc, nil)
	if err != nil {
		t.Fatalf("converted Rust template failed: %v", err)
	}
	if !strings.Contains(src, "INV-2026-0001") {
		t.Fatalf("converted template lost the number:\n%s", src)
	}
	compileTypst(t, src)
}

// convertRustTemplate converts a template from the sibling lariv-rs checkout
// with scripts/jinja_to_gotemplate.py. Skips when either is unavailable.
func convertRustTemplate(t *testing.T, rustRel string) string {
	t.Helper()
	script, err := filepath.Abs("../../../scripts/jinja_to_gotemplate.py")
	if err != nil {
		t.Fatal(err)
	}
	rust, err := filepath.Abs(filepath.Join("../../../../lariv-rs", rustRel))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{script, rust} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("%s not found", p)
		}
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	out, err := exec.Command("python3", script, "convert", rust).CombinedOutput()
	if err != nil {
		t.Fatalf("converter failed: %v\n%s", err, out)
	}
	return string(out)
}

func compileTypst(t *testing.T, src string) {
	t.Helper()
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst is not installed")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.typ")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("typst", "compile", path, filepath.Join(dir, "doc.pdf"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("typst compile: %v\n%s", err, out)
	}
}
