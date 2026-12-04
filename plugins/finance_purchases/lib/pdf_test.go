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

func samplePurchasePDF() purchasePDF {
	root := pdfRoot{
		ID:               4,
		Number:           "PUR-2026-0001",
		References:       [][2]string{{"Reference", "BILL-789"}, {"Docket", "DOC-101"}},
		PaymentReference: "NEFT-1",
		BankAccount:      "HDFC 000123",
		Remarks:          "Received in good condition",
		Datetime:         "2026-11-28T10:00:00Z",
		DatetimeDisplay:  "28/11/2026",
		DatetimeYear:     2026,
		DatetimeMonth:    11,
		DatetimeDay:      28,
		VendorID:         2,
		Vendor: pdfVendor{
			PDFPartyFields: financecommon.PDFPartyFields{
				ID: 2, Name: "Supplier <Ltd>", Address: "9 Dock Street", GSTIN: "27BBBBB0000B1Z8",
			},
			VendorType: "business",
		},
		PaymentTerm: financecommon.PDFPaymentTerm{
			ID: 1, Summary: "01/12/2026: 5,900.00",
			Lines: []financecommon.PDFPaymentTermLine{financecommon.NewPDFPaymentTermLine("01/12/2026", "5,900.00")},
		},
		Taxes: []financecommon.PDFTax{
			{ID: 1, Name: "CGST 9%", Percentage: "9", TaxType: "levied"},
			{ID: 2, Name: "SGST 9%", Percentage: "9", TaxType: "levied"},
		},
		Lines: []pdfLine{{
			ID: 1, ProductID: 5,
			Product:  financecommon.PDFProduct{ID: 5, Name: "Cloud Server", ProductType: "Services", HSNCode: 998315, VariableTypes: map[string]any{}},
			Quantity: "1", Rate: "5000", Amount: "5000.00", Remarks: "Monthly hosting",
			Variables: map[string]any{}, VariableLines: []string{"Length: 2 cm"}, Taxes: []financecommon.PDFTax{},
		}},
		Payments:       []financecommon.PDFPayment{},
		CurrencySymbol: "₹",
		CompanyName:    "Northwind Traders",
		CompanyAddress: "2 Dock Street",
		PurchaseType:   "posted",
	}
	grand, _ := formula.ParseDecimal("5900")
	return purchasePDF{Root: root, Title: root.Number, GrandTotal: grand}
}

func TestRenderPurchasePDFParity(t *testing.T) {
	src, _, err := renderPurchasePDF(context.Background(), nil, "", samplePurchasePDF(), nil)
	if err != nil {
		t.Fatalf("renderPurchasePDF failed: %v", err)
	}
	for _, want := range []string{
		"PUR-2026-0001",
		"*Reference:* BILL-789",
		"*Docket:* DOC-101",
		`Supplier \<Ltd\>`,
		"Cloud Server",
		"Rupees Five Thousand Nine Hundred Only",
		"Northwind Traders",
		"9 Dock Street",
		"GSTIN/UIN: 27BBBBB0000B1Z8",
		`#text(size: 7.5pt, style: "italic")[Monthly hosting]`,
		"#text(size: 7.5pt)[Length: 2 cm]",
		`hsn: "998315"`,
		`(due: "01/12/2026", amount: "5,900.00")`,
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

func TestRenderPurchasePDFDraftNumber(t *testing.T) {
	doc := samplePurchasePDF()
	doc.Root.Number = ""
	src, _, err := renderPurchasePDF(context.Background(), nil, "", doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(src, `Draft \#4`) {
		t.Fatalf("draft number missing:\n%s", src)
	}
}

func TestRenderPurchasePDFJinjaGetsHint(t *testing.T) {
	_, _, err := renderPurchasePDF(context.Background(), nil, `{% if Number %}{{ Number }}{% endif %}`, samplePurchasePDF(), nil)
	if err == nil || !strings.Contains(err.Error(), "jinja_to_gotemplate.py") {
		t.Fatalf("expected a Jinja hint naming the converter, got %v", err)
	}
}

// TestRustExampleTemplateConverts runs the Python converter over the Rust
// example purchase and renders the result with the same context.
func TestRustExampleTemplateConverts(t *testing.T) {
	converted := convertRustTemplate(t, "plugins/finance_purchases/src/templates/example_purchase_pdf_template.typ.tmpl")
	doc := samplePurchasePDF()
	// The Rust template prints free text raw, so give it text that is safe as Typst markup.
	doc.Root.Vendor.Name = "Supplier Ltd"
	src, _, err := renderPurchasePDF(context.Background(), nil, converted, doc, nil)
	if err != nil {
		t.Fatalf("converted Rust template failed: %v", err)
	}
	if !strings.Contains(src, "PUR-2026-0001") {
		t.Fatalf("converted template lost the number:\n%s", src)
	}
	compileTypst(t, src)
}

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
