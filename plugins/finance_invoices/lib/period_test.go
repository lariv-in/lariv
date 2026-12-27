package lib

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
)

func TestInvoiceFilterApplyPlaceholderShifting(t *testing.T) {
	start := time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)

	t.Run("no extra filters leaves sql unchanged", func(t *testing.T) {
		base := "SELECT COUNT(*) FROM finance_invoices.draft_invoices d WHERE ($1 = '' OR true) AND ($2::bigint = 0 OR d.transacting_party_id = $2)"
		gotSQL, gotArgs := (invoiceFilter{}).apply(base, "drafts", 2)
		if gotSQL != base || len(gotArgs) != 0 {
			t.Fatalf("got (%q, %v)", gotSQL, gotArgs)
		}
	})

	t.Run("period bounds only countInvoices paramBase=2", func(t *testing.T) {
		base := "SELECT COUNT(*) FROM finance_invoices.posted_invoices p WHERE ($1 = '' OR true) AND ($2::bigint = 0 OR p.transacting_party_id = $2)"
		gotSQL, gotArgs := (invoiceFilter{Start: &start, End: &end}).apply(base, "posted", 2)
		if !strings.Contains(gotSQL, "p.datetime >= $3") || !strings.Contains(gotSQL, "p.datetime < $4") {
			t.Fatalf("unexpected sql: %s", gotSQL)
		}
		if len(gotArgs) != 2 || !gotArgs[0].(time.Time).Equal(start) || !gotArgs[1].(time.Time).Equal(end) {
			t.Fatalf("unexpected args: %v", gotArgs)
		}
	})

	t.Run("lucene subsql and period bounds searchInvoicesPage paramBase=4", func(t *testing.T) {
		base := "SELECT d.id FROM finance_invoices.draft_invoices d WHERE ($1 = '' OR true) AND ($4::bigint = 0 OR d.transacting_party_id = $4)"
		f := invoiceFilter{
			SubSQL:  "SELECT id FROM finance_invoices.draft_invoices WHERE number = $1 AND status = $2",
			SubArgs: []any{"D-1", "Draft"},
			Start:   &start,
			End:     &end,
		}
		gotSQL, gotArgs := f.apply(base, "drafts", 4)
		for _, want := range []string{"number = $5", "status = $6", "d.datetime >= $7", "d.datetime < $8"} {
			if !strings.Contains(gotSQL, want) {
				t.Fatalf("missing %q in sql:\n%s", want, gotSQL)
			}
		}
		if len(gotArgs) != 4 || gotArgs[0] != "D-1" || gotArgs[1] != "Draft" || !gotArgs[2].(time.Time).Equal(start) || !gotArgs[3].(time.Time).Equal(end) {
			t.Fatalf("unexpected args: %v", gotArgs)
		}
	})

	t.Run("quotations and cancelled aliases", func(t *testing.T) {
		qBase := "WHERE ($1 = '' OR true) AND ($2::bigint = 0 OR q.transacting_party_id = $2)"
		qSQL, _ := (invoiceFilter{Start: &start, End: &end}).apply(qBase, "quotations", 2)
		if !strings.Contains(qSQL, "q.datetime >= $3") || !strings.Contains(qSQL, "q.datetime < $4") {
			t.Fatalf("quotations sql: %s", qSQL)
		}
		cBase := "AND ($2::bigint = 0 OR c.transacting_party_id = $2)"
		cSQL, _ := (invoiceFilter{Start: &start, End: &end}).apply(cBase, "cancelled", 2)
		if !strings.Contains(cSQL, "c.datetime >= $3") || !strings.Contains(cSQL, "c.datetime < $4") {
			t.Fatalf("cancelled sql: %s", cSQL)
		}
	})
}

func TestResolveInvoicePeriodAndView(t *testing.T) {
	app := &core.App{}
	env := financecommon.Environment{Values: map[string]any{
		"finance_invoices_period_mode":              financecommon.PeriodModeFinancialQuarter,
		"finance_invoices_period_financial_quarter": "2025-FQ3",
		"finance_invoices_period_month":             "2025-11",
	}}
	ctx := financecommon.WithEnvironment(context.Background(), env)
	gotEnv, pf := resolveInvoicePeriod(ctx, app)
	if !pf.Active() || pf.Label != "FY 2025-26 Q3" {
		t.Fatalf("resolveInvoicePeriod got %+v", pf)
	}
	now := time.Date(2026, time.December, 27, 12, 0, 0, 0, time.UTC)
	view := buildPeriodFilterView(gotEnv, pf, now)
	if view.Prefix != invoicePeriodEnvPrefix || view.Mode != financecommon.PeriodModeFinancialQuarter || view.ActiveLabel != "FY 2025-26 Q3" {
		t.Fatalf("unexpected view header: %+v", view)
	}
	if view.FinancialQuarter != "2025-FQ3" || view.Month != "2025-11" {
		t.Fatalf("unexpected saved values: %+v", view)
	}
	for name, raw := range map[string]string{
		"calendar_years":     view.CalendarYearsJSON,
		"financial_years":    view.FinancialYearsJSON,
		"calendar_quarters":  view.CalendarQuartersJSON,
		"financial_quarters": view.FinancialQuartersJSON,
	} {
		var opts []financecommon.PeriodOption
		if err := json.Unmarshal([]byte(raw), &opts); err != nil || len(opts) == 0 {
			t.Fatalf("%s invalid or empty JSON: err=%v raw=%s", name, err, raw)
		}
	}
}
