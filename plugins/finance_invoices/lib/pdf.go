package lib

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
)

// defaultInvoiceTypstTemplate is the template used when Preferences holds none.
// It is the Rust example invoice converted to text/template syntax.
//
//go:embed templates/invoice_pdf.typ.tmpl
var defaultInvoiceTypstTemplate string

// PDFExtension adds keys to an invoice template's context, e.g. a Sites list.
// tab is "quotations", "drafts", "posted" or "cancelled".
type PDFExtension func(ctx context.Context, pool *pgxpool.Pool, tab string, id int64) (map[string]any, error)

// pdfExtras gathers every registered PDFExtension's keys.
func pdfExtras(ctx context.Context, app *core.App, pool *pgxpool.Pool, tab string, id int64) (map[string]any, error) {
	extras := map[string]any{}
	m, ok := app.GetItem[*map[string]any](busNamespace, "pdf_extensions")
	if !ok || m == nil {
		return extras, nil
	}
	for name, v := range *m {
		ext, ok := v.(PDFExtension)
		if !ok || ext == nil {
			continue
		}
		got, err := ext(ctx, pool, tab, id)
		if err != nil {
			return nil, fmt.Errorf("pdf extension %q: %w", name, err)
		}
		financecommon.MergeExtras(extras, got)
	}
	return extras, nil
}

// renderInvoicePDF renders the template (or the default when blank) against
// the invoice context and returns the Typst source plus the assets JSON the
// template's image calls collected.
func renderInvoicePDF(ctx context.Context, app *core.App, tmplSrc string, doc invoicePDF, extras map[string]any) (source, assets string, err error) {
	if strings.TrimSpace(tmplSrc) == "" {
		tmplSrc = defaultInvoiceTypstTemplate
	}
	data, err := financecommon.TemplateData(doc.Root)
	if err != nil {
		return "", "", err
	}
	financecommon.MergeExtras(data, extras)
	// Sites default to none so `{{ if .Sites }}` is false without an extension.
	if _, ok := data["Sites"]; !ok {
		data["Sites"] = []any{}
	}
	financecommon.SanitizePartyEmail(data, "Customer")
	financecommon.SanitizeCurrencySymbol(data)

	collected := &financecommon.PDFAssets{}
	funcs := financecommon.PDFFuncs(financecommon.PDFFuncOptions{
		App:             app,
		Ctx:             ctx,
		Assets:          collected,
		GrandTotalWords: financecommon.NumToWordsRupees(doc.GrandTotal),
		AllowURLImages:  true,
	})
	source, err = financecommon.RenderTypstTemplate("invoice", tmplSrc, data, funcs)
	if err != nil {
		return "", "", err
	}
	return source, collected.JSON(), nil
}
