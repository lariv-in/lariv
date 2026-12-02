package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestPDFTemplatesUseIframePreview(t *testing.T) {
	t.Run("PDFPreview", func(t *testing.T) {
		var buf bytes.Buffer
		err := PDFPreview(PDFDoc{
			Title:    "Invoice PDF",
			Filename: "INV-1.pdf",
			Source:   "= Invoice",
			Assets:   `{}`,
		}).Render(context.Background(), &buf)
		if err != nil {
			t.Fatal(err)
		}
		html := buf.String()
		if !strings.Contains(html, `<lariv-typst filename="INV-1.pdf" assets="{}" preview="pdf">= Invoice</lariv-typst>`) {
			t.Fatalf("unexpected PDFPreview HTML:\n%s", html)
		}
	})

	t.Run("PDFBulk", func(t *testing.T) {
		var buf bytes.Buffer
		err := PDFBulk([]PDFDoc{
			{Filename: "INV-1.pdf", Source: "= One", Assets: `{}`},
			{Filename: "INV-2.pdf", Source: "= Two", Assets: `{}`},
		}).Render(context.Background(), &buf)
		if err != nil {
			t.Fatal(err)
		}
		html := buf.String()
		if got := strings.Count(html, `preview="pdf"`); got != 2 {
			t.Fatalf("PDFBulk preview=\"pdf\" count = %d, want 2\n%s", got, html)
		}
	})
}
