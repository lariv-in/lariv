package lib_test

import (
	"context"
	"fmt"
	"time"

	"github.com/lariv-in/lariv/core"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	financeinvoicesenv "github.com/lariv-in/lariv/plugins/finance_invoices_script_env/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	dt := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	app.SetItem(financeinvoices.SearchInvoicesFunc(func(_ context.Context, tab, query string, limit int) ([]financeinvoices.InvoiceSummary, error) {
		return []financeinvoices.InvoiceSummary{
			{ID: 42, Kind: tab, Number: query, Datetime: dt, Total: formula.DecimalFromInt(1180)},
		}, nil
	}), "finance_invoices", "services", "search_invoices")
	app.SetItem(financeinvoices.GetInvoiceFunc(func(_ context.Context, kind financeinvoices.DetailKind, id int64) (financeinvoices.InvoiceDetail, error) {
		return financeinvoices.InvoiceDetail{
			ID:          id,
			Kind:        kind,
			Status:      financeinvoices.StatusSent,
			State:       "Posted",
			Number:      "INV-1",
			Datetime:    dt,
			Total:       formula.DecimalFromInt(1180),
			OpenBalance: formula.DecimalFromInt(680),
		}, nil
	}), "finance_invoices", "services", "get_invoice")
	app.SetItem(financeinvoices.PostDraftInvoiceFunc(func(_ context.Context, id int64) (int64, error) {
		return 100 + id, nil
	}), "finance_invoices", "services", "post_draft")

	_ = financeinvoicesenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local s = lariv.search_invoices({ tab = "posted", query = "INV-1" })
		 local d = lariv.get_posted_invoice({ id = s.results[1].id })
		 return d.number .. ":" .. d.total .. ":" .. d.open_balance`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("invoice:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "post_draft_invoice" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(7)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// invoice: INV-1:1180:680 err: <nil>
	// hitl: map[posted_id:107] err: <nil>
}
