package lib

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// TaxAmount computes the signed tax amount for base, percentage, and taxType ("levied" or "withholding").
func TaxAmount(base, percentage formula.Decimal, taxType string) formula.Decimal {
	amt, _ := base.Mul(percentage).Div(formula.DecimalFromInt(100))
	if taxType == "withholding" {
		return amt.Neg()
	}
	return amt
}

// GrandTotalSQLExpr returns a SQL expression computing post-tax total
// (pre_tax_amount + line taxes + header taxes) for a document grouped with line alias "l".
// All table and column identifier arguments must be trusted SQL identifiers.
func GrandTotalSQLExpr(docAlias, lineTable, lineFK, lineTaxTable, lineTaxFK, headerTaxTable, headerFK string) string {
	return fmt.Sprintf(
		`(COALESCE(SUM(l.pre_tax_amount), 0) + COALESCE((SELECT SUM(l2.pre_tax_amount * (CASE WHEN t.tax_type = 'withholding' THEN -t.percentage ELSE t.percentage END) / 100) FROM %s l2 JOIN %s lt ON lt.%s = l2.id JOIN finance_taxes.taxes t ON t.id = lt.tax_id WHERE l2.%s = %s.id), 0) + COALESCE(SUM(l.pre_tax_amount), 0) * COALESCE((SELECT SUM((CASE WHEN t.tax_type = 'withholding' THEN -t.percentage ELSE t.percentage END) / 100) FROM %s ht JOIN finance_taxes.taxes t ON t.id = ht.tax_id WHERE ht.%s = %s.id), 0))`,
		lineTable, lineTaxTable, lineTaxFK, lineFK, docAlias,
		headerTaxTable, headerFK, docAlias,
	)
}

// ComputeDocumentGrandTotal computes the post-tax grand total for a single document ID.
func ComputeDocumentGrandTotal(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, docID int64, lineTable, lineFK, lineTaxTable, lineTaxFK, headerTaxTable, headerFK string) (formula.Decimal, error) {
	q := fmt.Sprintf(`
		SELECT
			COALESCE((SELECT SUM(pre_tax_amount) FROM %s WHERE %s = $1), 0)
			+ COALESCE((SELECT SUM(l2.pre_tax_amount * (CASE WHEN t.tax_type = 'withholding' THEN -t.percentage ELSE t.percentage END) / 100)
			            FROM %s l2 JOIN %s lt ON lt.%s = l2.id JOIN finance_taxes.taxes t ON t.id = lt.tax_id
			            WHERE l2.%s = $1), 0)
			+ COALESCE((SELECT SUM(pre_tax_amount) FROM %s WHERE %s = $1), 0)
			  * COALESCE((SELECT SUM((CASE WHEN t.tax_type = 'withholding' THEN -t.percentage ELSE t.percentage END) / 100)
			              FROM %s ht JOIN finance_taxes.taxes t ON t.id = ht.tax_id
			              WHERE ht.%s = $1), 0)`,
		lineTable, lineFK,
		lineTable, lineTaxTable, lineTaxFK, lineFK,
		lineTable, lineFK,
		headerTaxTable, headerFK,
	)
	var total formula.Decimal
	if err := db.QueryRow(ctx, q, docID).Scan(&total); err != nil {
		return formula.Decimal{}, err
	}
	return total, nil
}
