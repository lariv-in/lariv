package lib

import (
	"strings"
	"testing"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// TestPurchaseSearchCoversEveryColumn checks that each purchase tab's search model lists the table's
// columns and that plain text matches its text columns.
func TestPurchaseSearchCoversEveryColumn(t *testing.T) {
	want := map[string][]string{
		"draft":     {"internal_number", "number", "references", "payment_reference", "remarks", "bank_account_id", "delivery_date", "draft_payment_term_id"},
		"posted":    {"internal_number", "number", "references", "payment_reference", "remarks", "posted_at", "journal_id", "journal_entry_id", "draft_purchase_id"},
		"cancelled": {"internal_number", "number", "references", "payment_reference", "remarks", "cancelled_at", "reason", "reversed_journal_entry_id", "posted_purchase_id"},
	}
	for tab, cols := range want {
		schema := pgdb.LuceneSchemaJSON(purchaseTabModel(tab))
		for _, c := range cols {
			if !strings.Contains(schema, `"`+c+`"`) {
				t.Errorf("%s: schema lacks %s", tab, c)
			}
		}
		plain := purchasePlainSQL(tab, "x")
		for _, c := range []string{"internal_number", "number", "payment_reference", "remarks"} {
			if !strings.Contains(plain, "x."+c+"::text") {
				t.Errorf("%s: plain-text match lacks %s: %s", tab, c, plain)
			}
		}
		if !strings.Contains(plain, `x."references"::text`) {
			t.Errorf("%s: plain-text match lacks references: %s", tab, plain)
		}
	}
}
