package lib

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// setupPurchaseLineTestDB rebuilds the finance_products, finance_taxes and finance_purchases
// schemas in the database named by FINANCE_PURCHASES_TEST_DSN. The draft purchase tables are
// in their shape before migration version 2 (product_id NOT NULL, no product_name). It seeds one
// product, "Widget", and one draft purchase (id 1) whose only line references that product.
// Like the other Postgres integration tests in this repo, it drops those schemas first.
func setupPurchaseLineTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("FINANCE_PURCHASES_TEST_DSN")
	if dsn == "" {
		t.Skip("FINANCE_PURCHASES_TEST_DSN not set; skipping Postgres integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS finance_purchases CASCADE`,
		`DROP SCHEMA IF EXISTS finance_products CASCADE`,
		`DROP SCHEMA IF EXISTS finance_taxes CASCADE`,
		`CREATE SCHEMA finance_products`,
		`CREATE TABLE finance_products.products (id bigserial PRIMARY KEY, name text NOT NULL, hsn_code bigint, remarks text, variables text NOT NULL DEFAULT '{}', sales_price_formula text NOT NULL DEFAULT '')`,
		`CREATE SCHEMA finance_taxes`,
		`CREATE TABLE finance_taxes.taxes (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA finance_purchases`,
		`CREATE TABLE finance_purchases.draft_purchases (id bigserial PRIMARY KEY)`,
		`CREATE TABLE finance_purchases.draft_purchase_lines (
			id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz,
			draft_purchase_id bigint NOT NULL REFERENCES finance_purchases.draft_purchases(id) ON DELETE CASCADE,
			product_id bigint NOT NULL REFERENCES finance_products.products(id) ON DELETE RESTRICT,
			rate numeric(19,6) NOT NULL, quantity numeric(19,6) NOT NULL,
			variable_values text NOT NULL DEFAULT '{}', pre_tax_amount numeric(19,6) NOT NULL, remarks text)`,
		`CREATE TABLE finance_purchases.posted_purchase_lines (
			id bigserial PRIMARY KEY, product_id bigint, product_name text NOT NULL DEFAULT '')`,
		`CREATE TABLE finance_purchases.cancelled_purchase_lines (
			id bigserial PRIMARY KEY, product_id bigint, product_name text NOT NULL DEFAULT '')`,
		`CREATE TABLE finance_purchases.draft_purchase_taxes (draft_purchase_id bigint NOT NULL, tax_id bigint NOT NULL, PRIMARY KEY (draft_purchase_id, tax_id))`,
		`CREATE TABLE finance_purchases.draft_purchase_line_taxes (draft_purchase_line_id bigint NOT NULL, tax_id bigint NOT NULL, PRIMARY KEY (draft_purchase_line_id, tax_id))`,
		`INSERT INTO finance_products.products (name, hsn_code) VALUES ('Widget', 8471)`,
		`INSERT INTO finance_purchases.draft_purchases DEFAULT VALUES`,
		`INSERT INTO finance_purchases.draft_purchase_lines (created_at, updated_at, draft_purchase_id, product_id, rate, quantity, pre_tax_amount)
			VALUES (now(), now(), 1, 1, 10, 2, 20)`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	return pool
}

// runPurchaseTx runs fn in a transaction whose search_path is finance_purchases, the way the
// migration runner does. It commits when fn succeeds and returns fn's error otherwise.
func runPurchaseTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO finance_purchases`); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func mustDecimal(t *testing.T, raw string) formula.Decimal {
	t.Helper()
	d, err := formula.ParseDecimal(raw)
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", raw, err)
	}
	return d
}

func TestOptionalDraftPurchaseLineProductMigration(t *testing.T) {
	pool := setupPurchaseLineTestDB(t)
	ctx := context.Background()

	if err := runPurchaseTx(ctx, pool, func(tx pgx.Tx) error { return optionalDraftPurchaseLineProductUp(ctx, tx) }); err != nil {
		t.Fatalf("up: %v", err)
	}

	var name string
	if err := pool.QueryRow(ctx, `SELECT product_name FROM finance_purchases.draft_purchase_lines WHERE id = 1`).Scan(&name); err != nil {
		t.Fatalf("read backfilled name: %v", err)
	}
	if name != "Widget" {
		t.Fatalf("backfilled product_name = %q, want %q", name, "Widget")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO finance_purchases.draft_purchase_lines (draft_purchase_id, product_id, product_name, rate, quantity, pre_tax_amount) VALUES (1, NULL, 'Consulting', 5, 1, 5)`); err != nil {
		t.Fatalf("product-less line after up: %v", err)
	}

	if err := runPurchaseTx(ctx, pool, func(tx pgx.Tx) error { return optionalDraftPurchaseLineProductDown(ctx, tx) }); err != nil {
		t.Fatalf("down: %v", err)
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM finance_purchases.draft_purchase_lines`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("after down, %d lines remain; want 1 (product-less line deleted, product line kept)", n)
	}
}

func TestInsertDraftPurchaseLinesWithoutProduct(t *testing.T) {
	pool := setupPurchaseLineTestDB(t)
	ctx := context.Background()
	if err := runPurchaseTx(ctx, pool, func(tx pgx.Tx) error {
		if err := optionalDraftPurchaseLineProductUp(ctx, tx); err != nil {
			return err
		}
		return purchaseLineHSNCodeUp(ctx, tx)
	}); err != nil {
		t.Fatalf("up: %v", err)
	}

	var backfilled *int64
	if err := pool.QueryRow(ctx, `SELECT hsn_code FROM finance_purchases.draft_purchase_lines WHERE id = 1`).Scan(&backfilled); err != nil {
		t.Fatalf("read backfilled hsn_code: %v", err)
	}
	if backfilled == nil || *backfilled != 8471 {
		t.Fatalf("backfilled hsn_code = %v, want 8471", backfilled)
	}

	overrideHSN := int64(998314)
	productlessHSN := int64(998315)
	err := runPurchaseTx(ctx, pool, func(tx pgx.Tx) error {
		return insertDraftLinesAndTaxes(ctx, tx, 1, DraftPurchaseInput{Lines: []LineInput{
			{ProductName: "Consulting", HSNCode: &productlessHSN, Rate: mustDecimal(t, "100"), Quantity: mustDecimal(t, "1")},
			{ProductID: 1, HSNCode: &overrideHSN, Rate: mustDecimal(t, "10"), Quantity: mustDecimal(t, "2")},
			{ProductID: 1, ProductName: "Custom Widget", HSNCode: &overrideHSN, Rate: mustDecimal(t, "10"), Quantity: mustDecimal(t, "2")},
		}}, nil)
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	rows, err := pool.Query(ctx, `SELECT product_id, product_name, hsn_code FROM finance_purchases.draft_purchase_lines WHERE id > 1 ORDER BY id`)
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
	if got[0].productID != nil || got[0].name != "Consulting" || got[0].hsn == nil || *got[0].hsn != productlessHSN {
		t.Fatalf("product-less line = (%v, %q, %v), want (nil, \"Consulting\", %d)", got[0].productID, got[0].name, got[0].hsn, productlessHSN)
	}
	if got[1].productID == nil || *got[1].productID != 1 || got[1].name != "Widget" || got[1].hsn == nil || *got[1].hsn != overrideHSN {
		t.Fatalf("product line = (%v, %q, %v), want (1, \"Widget\", %d)", got[1].productID, got[1].name, got[1].hsn, overrideHSN)
	}
	if got[2].productID == nil || *got[2].productID != 1 || got[2].name != "Custom Widget" || got[2].hsn == nil || *got[2].hsn != overrideHSN {
		t.Fatalf("overridden product line = (%v, %q, %v), want (1, \"Custom Widget\", %d)", got[2].productID, got[2].name, got[2].hsn, overrideHSN)
	}
}

func TestInsertDraftPurchaseLineRejections(t *testing.T) {
	pool := setupPurchaseLineTestDB(t)
	ctx := context.Background()
	if err := runPurchaseTx(ctx, pool, func(tx pgx.Tx) error { return optionalDraftPurchaseLineProductUp(ctx, tx) }); err != nil {
		t.Fatalf("up: %v", err)
	}

	for _, tc := range []struct {
		name    string
		line    LineInput
		wantErr string
	}{
		{
			name:    "no product and no name",
			line:    LineInput{Rate: mustDecimal(t, "1"), Quantity: mustDecimal(t, "1")},
			wantErr: "line needs a product or a product name",
		},
		{
			name:    "blank name counts as no name",
			line:    LineInput{ProductName: "   ", Rate: mustDecimal(t, "1"), Quantity: mustDecimal(t, "1")},
			wantErr: "line needs a product or a product name",
		},
		{
			name:    "unknown product id",
			line:    LineInput{ProductID: 999, Rate: mustDecimal(t, "1"), Quantity: mustDecimal(t, "1")},
			wantErr: "product 999 not found",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := runPurchaseTx(ctx, pool, func(tx pgx.Tx) error {
				return insertDraftLinesAndTaxes(ctx, tx, 1, DraftPurchaseInput{Lines: []LineInput{tc.line}}, nil)
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestSettleLineProductMovesTypedNameWhenNoProduct(t *testing.T) {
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
