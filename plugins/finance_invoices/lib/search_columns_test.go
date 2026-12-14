package lib

import (
	"strings"
	"testing"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// TestInvoiceSearchCoversEveryColumn checks that each tab's search model lists the table's columns
// (for autocomplete and field queries) and that plain text matches the text columns, not just number.
func TestInvoiceSearchCoversEveryColumn(t *testing.T) {
	want := map[string][]string{
		"quotations": {"number", "status", "references", "payment_reference", "remarks", "bank_account_id", "delivery_date", "quotation_payment_term_id"},
		"draft":      {"number", "status", "references", "payment_reference", "remarks", "bank_account_id", "delivery_date", "draft_payment_term_id"},
		"posted":     {"number", "status", "is_overdue", "references", "payment_reference", "remarks", "posted_at", "journal_id", "journal_entry_id", "posted_payment_term_id"},
		"cancelled":  {"number", "status", "references", "payment_reference", "remarks", "posted_invoice_id", "cancelled_at", "credit_note_id", "journal_id"},
	}
	for tab, cols := range want {
		m := invoiceTabModel(tab)
		schema := pgdb.LuceneSchemaJSON(m)
		for _, c := range cols {
			if !strings.Contains(schema, `"`+c+`"`) {
				t.Errorf("%s: schema lacks %s", tab, c)
			}
		}
		plain := invoicePlainSQL(tab, "x")
		for _, c := range []string{"number", "payment_reference", "remarks"} {
			if !strings.Contains(plain, "x."+c+"::text") {
				t.Errorf("%s: plain-text match lacks %s: %s", tab, c, plain)
			}
		}
		if !strings.Contains(plain, `x."references"::text`) {
			t.Errorf("%s: plain-text match lacks references: %s", tab, plain)
		}
		if strings.Contains(plain, "%") {
			t.Errorf("%s: plain-text SQL must not contain %%: %s", tab, plain)
		}
	}
}
