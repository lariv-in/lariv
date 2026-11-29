package lib

import (
	"strings"
	"testing"
)

func TestRenderPurchasePDFParity(t *testing.T) {
	src, err := renderPurchasePDF("", pdfData{
		Title:            "Purchase",
		DocHeading:       "TAX INVOICE",
		Number:           "PUR-2026-0001",
		Date:             "2026-11-28",
		TransactingParty: "Supplier Ltd",
		Reference:        "BILL-789",
		Remarks:          "Received in good condition",
		CurrencySymbol:   "INR",
		Lines: []pdfLine{
			{
				Name:     "Cloud Server",
				Remarks:  "Monthly hosting",
				HSN:      "998315",
				Quantity: "1",
				Rate:     "5000.00",
				PreTax:   "5000.00",
			},
		},
		Taxes: []pdfTax{
			{Name: "CGST 9%", Percentage: "9", TaxType: "levied"},
			{Name: "SGST 9%", Percentage: "9", TaxType: "levied"},
		},
		Subtotal:        "5000.00",
		TaxTotal:        "900.00",
		GrandTotal:      "5900.00",
		GrandTotalWords: "Rupees Five Thousand Nine Hundred Only",
	})
	if err != nil {
		t.Fatalf("renderPurchasePDF failed: %v", err)
	}
	for _, want := range []string{
		"PUR-2026-0001",
		"Supplier Ltd",
		"Cloud Server",
		"Rupees Five Thousand Nine Hundred Only",
		"TAX INVOICE",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("typst source missing %q\n%s", want, src)
		}
	}
	if strings.Contains(src, "%PDF") {
		t.Fatal("expected Typst source, got PDF bytes")
	}
}
