package lib

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func TestPaymentSearchSchemaAndLucene(t *testing.T) {
	app := &core.App{}
	installModels(app)
	schema := paymentSearchSchema(app)
	for _, f := range []string{"number", "amount", "datetime", "transacting_party_id"} {
		if !strings.Contains(schema, `"`+f+`"`) {
			t.Fatalf("schema %s missing %s", schema, f)
		}
	}
	m, _ := app.GetItem[*pgdb.Model]("models", busNamespace, "payment")
	sub, args, err := financecommon.LuceneIDSubquery(context.Background(), nil, m, "number:PAY-1 AND amount:[100 TO 500]")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sub, "finance_payments") || len(args) == 0 {
		t.Fatalf("unexpected subquery %q %v", sub, args)
	}
	_, _, err = financecommon.LuceneIDSubquery(context.Background(), nil, m, "bogus:1")
	if _, ok := errors.AsType[financecommon.SearchError](err); !ok {
		t.Fatalf("want SearchError, got %v", err)
	}
}
