package lib

import (
	"bytes"
	"context"
	"testing"
)

func TestRenderPurchasePDFParity(t *testing.T) {
	pdf, err := renderPurchasePDF(context.Background(), "", pdfData{
		Title:          "Purchase",
		DocHeading:     "TAX INVOICE",
		Number:         "PUR-2026-0001",
		Date:           "2026-11-28",
		Vendor:         "Supplier Ltd",
		Reference:      "BILL-789",
		Remarks:        "Received in good condition",
		CurrencySymbol: "INR",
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
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("expected PDF output, got %q", pdf[:min(len(pdf), 32)])
	}
}
