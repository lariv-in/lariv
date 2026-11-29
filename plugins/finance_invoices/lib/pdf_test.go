package lib

import (
	"strings"
	"testing"
)

func TestRenderInvoicePDFParity(t *testing.T) {
	src, err := renderInvoicePDF("", pdfData{
		Kind:             "posted",
		Title:            "Invoice",
		DocHeading:       "TAX INVOICE",
		NumberLabel:      "Invoice No.",
		Number:           "INV-2026-0001",
		Date:             "2026-11-28",
		DeliveryDate:     "2026-11-29",
		Customer:         "Acme Corp <test@acme.com>",
		Reference:        "PO-123",
		EWayBillNumber:   "EWB-999",
		PaymentReference: "NEFT-456",
		BankAccount:      "HDFC 000123",
		Remarks:          "Thank you for your business",
		CurrencySymbol:   "INR",
		Lines: []pdfLine{
			{
				Name:     "Consulting Service <img src=x onerror=alert(1)>",
				Remarks:  "Phase 1 delivery",
				HSN:      "998314",
				Quantity: "2",
				Rate:     "1000.00",
				PreTax:   "2000.00",
				Taxes: []pdfTax{
					{Name: "CGST 9%", Percentage: "9", TaxType: "levied"},
					{Name: "SGST 9%", Percentage: "9", TaxType: "levied"},
				},
			},
		},
		Subtotal:        "2000.00",
		TaxTotal:        "360.00",
		GrandTotal:      "2360.00",
		GrandTotalWords: "Rupees Two Thousand Three Hundred Sixty Only",
	})
	if err != nil {
		t.Fatalf("renderInvoicePDF failed: %v", err)
	}
	for _, want := range []string{
		"INV-2026-0001",
		`Acme Corp \<test\@acme.com\>`,
		`Consulting Service \<img src=x onerror=alert(1)\>`,
		"Rupees Two Thousand Three Hundred Sixty Only",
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
