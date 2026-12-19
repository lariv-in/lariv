package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// taxFormulaSchema defines the variables exposed to tax journal template formulas.
var taxFormulaSchema = formula.VariableSchema{
	"base":       {Type: formula.TypeDecimal, AcceptedUnit: "None"},
	"percentage": {Type: formula.TypePercent, AcceptedUnit: "%"},
}

func installServices(app *core.App) {
	app.SetItem(LoadTaxesByIDsFunc(func(ctx context.Context, ids []int64) (map[int64]Tax, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return loadTaxesByIDs(ctx, pool, ids)
	}), busNamespace, "services", "load_taxes_by_ids")

	app.SetItem(LoadAllTaxesFunc(func(ctx context.Context) ([]Tax, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx, `SELECT id, name, percentage, tax_type::text FROM finance_taxes.taxes ORDER BY name ASC, id ASC`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []Tax
		for rows.Next() {
			var t Tax
			var kind string
			if err := rows.Scan(&t.ID, &t.Name, &t.Percentage, &kind); err != nil {
				return nil, err
			}
			t.TaxType = TaxKind(kind)
			out = append(out, t)
		}
		return out, rows.Err()
	}), busNamespace, "services", "load_all_taxes")

	app.SetItem(EvaluateTaxFunc(func(ctx context.Context, taxID int64, base formula.Decimal) (int64, []financecommon.EvaluatedTemplateLine, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, nil, err
		}
		taxes, err := loadTaxesByIDs(ctx, pool, []int64{taxID})
		if err != nil {
			return 0, nil, err
		}
		t, ok := taxes[taxID]
		if !ok {
			return 0, nil, fmt.Errorf("tax %d not found", taxID)
		}
		rows, err := pool.Query(ctx, `
			SELECT journal_id, account_id, formula
			FROM finance_taxes.tax_journal_entry_item_templates
			WHERE tax_id = $1 ORDER BY id`, taxID)
		if err != nil {
			return 0, nil, err
		}
		defer rows.Close()
		var journalID int64
		var specs []financecommon.TemplateLineSpec
		for rows.Next() {
			var jid, acctID int64
			var f string
			if err := rows.Scan(&jid, &acctID, &f); err != nil {
				return 0, nil, err
			}
			if journalID == 0 {
				journalID = jid
			} else if journalID != jid {
				return 0, nil, fmt.Errorf("tax %d template lines span multiple journals", taxID)
			}
			specs = append(specs, financecommon.TemplateLineSpec{AccountID: acctID, Formula: f})
		}
		if err := rows.Err(); err != nil {
			return 0, nil, err
		}
		if len(specs) == 0 {
			return 0, nil, fmt.Errorf("tax %q has no journal template configured", t.Name)
		}
		vals := formula.VariableValues{
			"base":       {Kind: formula.TypeDecimal, Value: base, Unit: "None"},
			"percentage": {Kind: formula.TypePercent, Value: t.Percentage, Unit: "%"},
		}
		eval, err := financecommon.EvaluateTemplateLines(specs, taxFormulaSchema, vals, t.TaxType == TaxKindLevied)
		return journalID, eval, err
	}), busNamespace, "services", "evaluate_tax")

	app.SetItem(EvaluateWithholdingFunc(func(ctx context.Context, taxIDs []int64, base formula.Decimal) (map[int64][]financecommon.EvaluatedTemplateLine, error) {
		out := make(map[int64][]financecommon.EvaluatedTemplateLine)
		if len(taxIDs) == 0 {
			return out, nil
		}
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		taxes, err := loadTaxesByIDs(ctx, pool, taxIDs)
		if err != nil {
			return nil, err
		}
		rows, err := pool.Query(ctx, `
			SELECT tax_id, account_id, formula
			FROM finance_taxes.tax_journal_entry_item_templates
			WHERE tax_id = ANY($1) ORDER BY tax_id, id`, taxIDs)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		byTax := make(map[int64][]financecommon.TemplateLineSpec)
		for rows.Next() {
			var tid, acctID int64
			var f string
			if err := rows.Scan(&tid, &acctID, &f); err != nil {
				return nil, err
			}
			byTax[tid] = append(byTax[tid], financecommon.TemplateLineSpec{AccountID: acctID, Formula: f})
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, tid := range taxIDs {
			t, ok := taxes[tid]
			if !ok {
				return nil, fmt.Errorf("tax %d not found", tid)
			}
			if t.TaxType != TaxKindWithholding {
				continue
			}
			specs := byTax[tid]
			if len(specs) == 0 {
				return nil, fmt.Errorf("withholding tax %q has no journal template", t.Name)
			}
			vals := formula.VariableValues{
				"base":       {Kind: formula.TypeDecimal, Value: base, Unit: "None"},
				"percentage": {Kind: formula.TypePercent, Value: t.Percentage, Unit: "%"},
			}
			eval, err := financecommon.EvaluateTemplateLines(specs, taxFormulaSchema, vals, false)
			if err != nil {
				return nil, err
			}
			out[tid] = eval
		}
		return out, nil
	}), busNamespace, "services", "evaluate_withholding")
}

func loadTaxesByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]Tax, error) {
	out := make(map[int64]Tax, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `SELECT id, name, percentage, tax_type::text FROM finance_taxes.taxes WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t Tax
		var kind string
		if err := rows.Scan(&t.ID, &t.Name, &t.Percentage, &kind); err != nil {
			return nil, err
		}
		t.TaxType = TaxKind(kind)
		out[t.ID] = t
	}
	return out, rows.Err()
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found in the app bus; is lariv.pgdb installed?")
	}
	return pool, nil
}
