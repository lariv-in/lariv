package lib

import (
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func TestPurchaseSearchSchemaAndFilter(t *testing.T) {
	app := &core.App{}
	installModels(app)
	for _, tab := range []string{"draft", "posted", "cancelled"} {
		schema := purchaseSearchSchema(app, tab)
		if !strings.Contains(schema, `"references"`) || !strings.Contains(schema, `"internal_number"`) || !strings.Contains(schema, `"number"`) {
			t.Fatalf("%s schema %s lacks fields", tab, schema)
		}
	}
	m := purchaseTabModel("posted")
	sub, args, err := pgdb.LuceneIDSubquery(context.Background(), nil, m, "references:PO")
	if err != nil {
		t.Fatal(err)
	}
	f := purchaseFilter{SubSQL: sub, SubArgs: args}

	count, extra := f.apply("SELECT COUNT(*) FROM finance_purchases.posted_purchases p\n\t\t\tWHERE ($1 = '')", "posted", 1, false)
	if !strings.Contains(count, "p.id IN (") || strings.Contains(count, "IN (SELECT id FROM finance_purchases.posted_purchases WHERE references") || len(extra) != len(args) {
		t.Fatalf("count sql %q", count)
	}
	page, _ := f.apply("SELECT 1\n\t\t\tWHERE x\n\t\t\tGROUP BY p.id ORDER BY p.id LIMIT $2 OFFSET $3", "posted", 3, true)
	if strings.Index(page, "p.id IN (") > strings.Index(page, "GROUP BY") || !strings.Contains(page, "$4") {
		t.Fatalf("page sql %q", page)
	}
	if _, err := newPurchaseFilter(context.Background(), app, nil, "posted", "bogus:1"); err == nil {
		t.Fatal("expected search error")
	}
}
