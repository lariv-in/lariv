package lib

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func installServices(app *core.App) {
	app.SetItem(GetProductFunc(func(ctx context.Context, id int64) (Product, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return Product{}, err
		}
		m, err := loadProductsByIDs(ctx, pool, []int64{id})
		if err != nil {
			return Product{}, err
		}
		p, ok := m[id]
		if !ok {
			return Product{}, pgx.ErrNoRows
		}
		return p, nil
	}), busNamespace, "services", "get_product")

	app.SetItem(LoadProductsByIDsFunc(func(ctx context.Context, ids []int64) (map[int64]Product, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return loadProductsByIDs(ctx, pool, ids)
	}), busNamespace, "services", "load_products_by_ids")

	app.SetItem(LoadProductTaxIDsFunc(func(ctx context.Context, productIDs []int64) (map[int64][]int64, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return nil, err
		}
		return loadProductTaxIDs(ctx, pool, productIDs)
	}), busNamespace, "services", "load_product_tax_ids")

	app.SetItem(PriceLineFunc(func(ctx context.Context, productID int64, qty, rate formula.Decimal, varsJSON string) (formula.Decimal, formula.Decimal, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return formula.Zero, formula.Zero, err
		}
		m, err := loadProductsByIDs(ctx, pool, []int64{productID})
		if err != nil {
			return formula.Zero, formula.Zero, err
		}
		p, ok := m[productID]
		if !ok {
			return formula.Zero, formula.Zero, fmt.Errorf("product %d not found", productID)
		}
		return priceProductLine(p, qty, rate, varsJSON)
	}), busNamespace, "services", "price_line")

	app.SetItem(EvaluateProductTemplateFunc(func(ctx context.Context, productID int64, qty, unitRate, preTax formula.Decimal, varsJSON string) (int64, []financecommon.EvaluatedTemplateLine, error) {
		pool, err := poolFromBus(app)
		if err != nil {
			return 0, nil, err
		}
		m, err := loadProductsByIDs(ctx, pool, []int64{productID})
		if err != nil {
			return 0, nil, err
		}
		p, ok := m[productID]
		if !ok {
			return 0, nil, fmt.Errorf("product %d not found", productID)
		}
		rows, err := pool.Query(ctx, `
			SELECT journal_id, account_id, formula
			FROM finance_products.product_journal_entry_item_templates
			WHERE product_id = $1 ORDER BY id`, productID)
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
				return 0, nil, fmt.Errorf("product %d template lines span multiple journals", productID)
			}
			specs = append(specs, financecommon.TemplateLineSpec{AccountID: acctID, Formula: f})
		}
		if err := rows.Err(); err != nil {
			return 0, nil, err
		}
		if len(specs) == 0 {
			return 0, nil, fmt.Errorf("product %q has no journal template configured", p.Name)
		}
		schema, err := formula.ParseSchema(p.Variables)
		if err != nil {
			return 0, nil, err
		}
		vals, err := formula.ParseValues(varsJSON)
		if err != nil {
			return 0, nil, err
		}
		fullSchema := maps.Clone(schema)
		if fullSchema == nil {
			fullSchema = formula.VariableSchema{}
		}
		fullSchema["quantity"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}
		fullSchema["unit_rate"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}
		fullSchema["pre_tax"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}
		fullSchema["sales_price"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}

		vals["quantity"] = formula.Measure{Kind: formula.TypeDecimal, Value: qty, Unit: "None"}
		vals["unit_rate"] = formula.Measure{Kind: formula.TypeDecimal, Value: unitRate, Unit: "None"}
		vals["pre_tax"] = formula.Measure{Kind: formula.TypeDecimal, Value: preTax, Unit: "None"}
		vals["sales_price"] = formula.Measure{Kind: formula.TypeDecimal, Value: unitRate, Unit: "None"}

		eval, err := financecommon.EvaluateTemplateLines(specs, fullSchema, vals, true)
		return journalID, eval, err
	}), busNamespace, "services", "evaluate_template_lines")
}

// priceProductLine evaluates p.SalesPriceFormula (when non-blank) to compute the
// unit rate, injecting quantity only if it is not already declared in p.Variables.
// Otherwise it preserves the caller-supplied rate.
func priceProductLine(p Product, qty, rate formula.Decimal, varsJSON string) (formula.Decimal, formula.Decimal, error) {
	unitRate := rate
	if strings.TrimSpace(p.SalesPriceFormula) != "" {
		schema, err := formula.ParseSchema(p.Variables)
		if err != nil {
			return formula.Zero, formula.Zero, err
		}
		vals, err := formula.ParseValues(varsJSON)
		if err != nil {
			return formula.Zero, formula.Zero, err
		}
		fullSchema := maps.Clone(schema)
		if fullSchema == nil {
			fullSchema = formula.VariableSchema{}
		}
		if _, exists := fullSchema["quantity"]; !exists {
			fullSchema["quantity"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}
			vals["quantity"] = formula.Measure{Kind: formula.TypeDecimal, Value: qty, Unit: "None"}
		}
		computed, err := formula.EvalFormula(p.SalesPriceFormula, fullSchema, vals)
		if err != nil {
			return formula.Zero, formula.Zero, err
		}
		unitRate = computed
	}
	return unitRate, qty.Mul(unitRate), nil
}

func loadProductsByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]Product, error) {
	out := make(map[int64]Product, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT id, product_kind::text, remarks, name, hsn_code, variables, sales_price_formula
		FROM finance_products.products WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Product
		var kind string
		if err := rows.Scan(&p.ID, &kind, &p.Remarks, &p.Name, &p.HSNCode, &p.Variables, &p.SalesPriceFormula); err != nil {
			return nil, err
		}
		p.ProductKind = ProductKind(kind)
		out[p.ID] = p
	}
	return out, rows.Err()
}

func loadProductTaxIDs(ctx context.Context, pool *pgxpool.Pool, productIDs []int64) (map[int64][]int64, error) {
	out := make(map[int64][]int64, len(productIDs))
	if len(productIDs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT product_id, tax_id FROM finance_products.product_taxes
		WHERE product_id = ANY($1) ORDER BY product_id, tax_id`, productIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid, tid int64
		if err := rows.Scan(&pid, &tid); err != nil {
			return nil, err
		}
		out[pid] = append(out[pid], tid)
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
