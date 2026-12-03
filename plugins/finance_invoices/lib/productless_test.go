package lib

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// setupInvoiceLineTestDB rebuilds the finance_products, finance_taxes and finance_invoices
// schemas in the database named by FINANCE_INVOICES_TEST_DSN. Only the draft invoice tables are
// created, with the column shapes the migrations produce, so the test does not depend on the
// other plugins' schemas. The schemas are dropped first, like the other Postgres integration
// tests in this repo.
func setupInvoiceLineTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("FINANCE_INVOICES_TEST_DSN")
	if dsn == "" {
		t.Skip("FINANCE_INVOICES_TEST_DSN not set; skipping Postgres integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS finance_invoices CASCADE`,
		`DROP SCHEMA IF EXISTS finance_products CASCADE`,
		`DROP SCHEMA IF EXISTS finance_taxes CASCADE`,
		`CREATE SCHEMA finance_products`,
		`CREATE TABLE finance_products.products (id bigserial PRIMARY KEY, name text NOT NULL, hsn_code bigint, remarks text, variables text NOT NULL DEFAULT '{}', sales_price_formula text NOT NULL DEFAULT '')`,
		`CREATE SCHEMA finance_taxes`,
		`CREATE TABLE finance_taxes.taxes (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA finance_invoices`,
		`CREATE TABLE finance_invoices.draft_invoices (id bigserial PRIMARY KEY)`,
		`CREATE TABLE finance_invoices.draft_invoice_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			draft_invoice_id bigint NOT NULL REFERENCES finance_invoices.draft_invoices(id) ON DELETE CASCADE,
			product_id bigint REFERENCES finance_products.products(id) ON DELETE SET NULL,
			product_name text NOT NULL, product_remarks text, hsn_code bigint,
			variable_types text NOT NULL DEFAULT '{}', sales_price_formula text NOT NULL DEFAULT '',
			rate numeric(19,6) NOT NULL, quantity numeric(19,6) NOT NULL,
			qty_kind text NOT NULL DEFAULT 'quantity', qty_unit text NOT NULL DEFAULT 'Number',
			variable_values text NOT NULL DEFAULT '{}', pre_tax_amount numeric(19,6) NOT NULL DEFAULT 0, remarks text)`,
		`CREATE TABLE finance_invoices.draft_invoice_taxes (draft_invoice_id bigint NOT NULL, tax_id bigint NOT NULL, PRIMARY KEY (draft_invoice_id, tax_id))`,
		`CREATE TABLE finance_invoices.draft_invoice_line_taxes (draft_invoice_line_id bigint NOT NULL, tax_id bigint NOT NULL, PRIMARY KEY (draft_invoice_line_id, tax_id))`,
		`INSERT INTO finance_products.products (name, hsn_code) VALUES ('Widget', 8471)`,
		`INSERT INTO finance_invoices.draft_invoices DEFAULT VALUES`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	return pool
}

// runInvoiceLineTx runs fn in a transaction whose search_path is finance_invoices. It commits
// when fn succeeds and returns fn's error otherwise.
func runInvoiceLineTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO finance_invoices`); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func invoiceLineTestDecimal(t *testing.T, raw string) formula.Decimal {
	t.Helper()
	d, err := formula.ParseDecimal(raw)
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", raw, err)
	}
	return d
}

func TestInsertInvoiceLinesWithoutProduct(t *testing.T) {
	pool := setupInvoiceLineTestDB(t)
	ctx := context.Background()

	getProd := func(_ context.Context, id int64) (financeproducts.Product, error) {
		return financeproducts.Product{ID: id, Name: "Widget"}, nil
	}
	err := runInvoiceLineTx(ctx, pool, func(tx pgx.Tx) error {
		return insertInvoiceDocLines(ctx, tx, "draft", 1, InvoiceInput{Lines: []LineInput{
			{ProductName: "Consulting", Rate: invoiceLineTestDecimal(t, "100"), Quantity: invoiceLineTestDecimal(t, "1")},
			{ProductID: 1, Rate: invoiceLineTestDecimal(t, "10"), Quantity: invoiceLineTestDecimal(t, "2")},
		}}, getProd, nil)
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	rows, err := pool.Query(ctx, `SELECT product_id, product_name FROM finance_invoices.draft_invoice_lines ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type row struct {
		productID *int64
		name      string
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.productID, &r.name); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("inserted %d lines, want 2", len(got))
	}
	if got[0].productID != nil || got[0].name != "Consulting" {
		t.Fatalf("product-less line = (%v, %q), want (nil, \"Consulting\")", got[0].productID, got[0].name)
	}
	if got[1].productID == nil || *got[1].productID != 1 || got[1].name != "Widget" {
		t.Fatalf("product line = (%v, %q), want (1, \"Widget\")", got[1].productID, got[1].name)
	}
}

func TestInsertInvoiceLineRejections(t *testing.T) {
	pool := setupInvoiceLineTestDB(t)
	ctx := context.Background()

	err := runInvoiceLineTx(ctx, pool, func(tx pgx.Tx) error {
		return insertInvoiceDocLines(ctx, tx, "draft", 1, InvoiceInput{Lines: []LineInput{
			{Rate: invoiceLineTestDecimal(t, "1"), Quantity: invoiceLineTestDecimal(t, "1")},
		}}, nil, nil)
	})
	if err == nil || !strings.Contains(err.Error(), "line needs a product or a product name") {
		t.Fatalf("error = %v, want a missing product or name error", err)
	}
}

func TestSettleInvoiceLineProductMovesTypedNameWhenNoProduct(t *testing.T) {
	productless := LineInput{ProductDisplay: "Consulting"}
	settleLineProduct(&productless)
	if productless.ProductName != "Consulting" || productless.ProductDisplay != "" {
		t.Fatalf("product-less = (%q, %q), want (\"Consulting\", \"\")", productless.ProductName, productless.ProductDisplay)
	}

	withProduct := LineInput{ProductID: 7, ProductDisplay: "Widget"}
	settleLineProduct(&withProduct)
	if withProduct.ProductName != "Widget" || withProduct.ProductDisplay != "Widget" {
		t.Fatalf("with product = (%q, %q), want (\"Widget\", \"Widget\")", withProduct.ProductName, withProduct.ProductDisplay)
	}

	overridden := LineInput{ProductID: 7, ProductDisplay: "Widget", ProductName: "Custom Widget"}
	settleLineProduct(&overridden)
	if overridden.ProductName != "Custom Widget" || overridden.ProductDisplay != "Widget" {
		t.Fatalf("overridden = (%q, %q), want (\"Custom Widget\", \"Widget\")", overridden.ProductName, overridden.ProductDisplay)
	}
}

func TestInsertInvoiceLinesHSNSourceOfTruth(t *testing.T) {
	pool := setupInvoiceLineTestDB(t)
	ctx := context.Background()

	prodHSN := int64(8471)
	overrideHSN := int64(998314)
	productlessHSN := int64(998315)
	getProd := func(_ context.Context, id int64) (financeproducts.Product, error) {
		return financeproducts.Product{ID: id, Name: "Widget", HSNCode: &prodHSN}, nil
	}
	err := runInvoiceLineTx(ctx, pool, func(tx pgx.Tx) error {
		return insertInvoiceDocLines(ctx, tx, "draft", 1, InvoiceInput{Lines: []LineInput{
			{ProductID: 1, ProductName: "Custom Widget", HSNCode: &overrideHSN, Rate: invoiceLineTestDecimal(t, "10"), Quantity: invoiceLineTestDecimal(t, "1")},
			{ProductID: 1, HSNCode: nil, Rate: invoiceLineTestDecimal(t, "10"), Quantity: invoiceLineTestDecimal(t, "1")},
			{ProductName: "Consulting", HSNCode: &productlessHSN, Rate: invoiceLineTestDecimal(t, "100"), Quantity: invoiceLineTestDecimal(t, "1")},
		}}, getProd, nil)
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	rows, err := pool.Query(ctx, `SELECT product_id, product_name, hsn_code FROM finance_invoices.draft_invoice_lines ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type row struct {
		productID *int64
		name      string
		hsn       *int64
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.productID, &r.name, &r.hsn); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("inserted %d lines, want 3", len(got))
	}
	if got[0].name != "Custom Widget" || got[0].hsn == nil || *got[0].hsn != overrideHSN {
		t.Fatalf("overridden product line = (%q, %v), want (\"Custom Widget\", %d)", got[0].name, got[0].hsn, overrideHSN)
	}
	if got[1].name != "Widget" || got[1].hsn != nil {
		t.Fatalf("cleared product line = (%q, %v), want (\"Widget\", nil)", got[1].name, got[1].hsn)
	}
	if got[2].hsn == nil || *got[2].hsn != productlessHSN {
		t.Fatalf("productless line hsn = %v, want %d", got[2].hsn, productlessHSN)
	}

	badHSN := int64(0)
	err = runInvoiceLineTx(ctx, pool, func(tx pgx.Tx) error {
		return insertInvoiceDocLines(ctx, tx, "draft", 1, InvoiceInput{Lines: []LineInput{
			{ProductName: "Bad", HSNCode: &badHSN, Rate: invoiceLineTestDecimal(t, "1"), Quantity: invoiceLineTestDecimal(t, "1")},
		}}, nil, nil)
	})
	if err == nil || !strings.Contains(err.Error(), "HSN/SAC") {
		t.Fatalf("error = %v, want HSN/SAC validation error", err)
	}
}

func TestInsertInvoiceDocLinesUsesProductFormula(t *testing.T) {
	pool := setupInvoiceLineTestDB(t)
	ctx := context.Background()

	priceFn := func(_ context.Context, productID int64, qty, _ formula.Decimal, varsJSON string) (formula.Decimal, formula.Decimal, error) {
		if productID != 7 || varsJSON != `{"weight":{"value":"2","unit":"kg"}}` {
			t.Fatalf("unexpected priceFn args: id=%d vars=%s", productID, varsJSON)
		}
		unit := invoiceLineTestDecimal(t, "20")
		return unit, qty.Mul(unit), nil
	}
	err := runInvoiceLineTx(ctx, pool, func(tx pgx.Tx) error {
		return insertInvoiceDocLines(ctx, tx, "draft", 1, InvoiceInput{Lines: []LineInput{
			{
				ProductID:      7,
				ProductDisplay: "Plate",
				Quantity:       invoiceLineTestDecimal(t, "3"),
				Rate:           formula.Zero,
				VariableValues: `{"weight":{"value":"2","unit":"kg"}}`,
			},
		}}, nil, priceFn)
	})
	if err != nil {
		t.Fatalf("insertInvoiceDocLines: %v", err)
	}
	var rate, pre formula.Decimal
	var vars string
	if err := pool.QueryRow(ctx, `SELECT rate, pre_tax_amount, variable_values FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = 1 ORDER BY id DESC LIMIT 1`).Scan(&rate, &pre, &vars); err != nil {
		t.Fatalf("query line: %v", err)
	}
	if rate.String() != "20" || pre.String() != "60" || vars != `{"weight":{"value":"2","unit":"kg"}}` {
		t.Fatalf("got rate=%s pre=%s vars=%s, want 20 / 60 / weight=2kg", rate.String(), pre.String(), vars)
	}
}
