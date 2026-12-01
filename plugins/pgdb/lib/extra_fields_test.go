package lib

import (
	"strings"
	"testing"
)

func TestWithExtraFieldsAddsLuceneExpressionField(t *testing.T) {
	id := newField("id", required())
	number := newField("number")
	base := &Model{Schema: "inv", Table: "drafts", Fields: []ModelField{id, number}, DefaultSearchField: "number"}
	sites := &Field[string]{Column: "sites", Expression: `(SELECT string_agg(s.name, ', ') FROM sites s WHERE s.invoice_id = "inv"."drafts"."id")`}

	ext := base.WithExtraFields(sites)
	if ext == base {
		t.Fatal("WithExtraFields returned the receiver for a usable field")
	}
	if len(base.Fields) != 2 {
		t.Fatalf("receiver mutated: %d fields", len(base.Fields))
	}
	if f, ok := ext.Field("sites"); !ok || f != ModelField(sites) {
		t.Fatalf("extended model lacks sites field: %v", ok)
	}

	schema, err := ext.LuceneSchema()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(schema, `{"name":"sites"}`) {
		t.Fatalf("schema = %s, want sites", schema)
	}
	if plain, _ := base.LuceneSchema(); strings.Contains(plain, "sites") {
		t.Fatalf("base schema leaked the extra field: %s", plain)
	}

	pred, err := ext.EvaluateLucene(`sites:Foo*`)
	if err != nil {
		t.Fatalf("EvaluateLucene: %v", err)
	}
	sql, args := mustSQL(t, ext.Select(id).Where(pred))
	if !strings.Contains(sql, `string_agg(s.name`) || !strings.Contains(sql, `LIKE $1::text`) {
		t.Fatalf("sql = %s", sql)
	}
	if len(args) != 1 || args[0] != "foo%" {
		t.Fatalf("args = %#v", args)
	}
	if _, err := base.EvaluateLucene(`sites:Foo*`); err == nil {
		t.Fatal("base model accepted the extra field")
	}

	// SubstringSearch makes a quoted term an ILIKE substring match.
	sub := base.WithExtraFields(&Field[string]{Column: "sites", Expression: "'x'", SubstringSearch: true})
	spred, err := sub.EvaluateLucene(`sites:"Foo"`)
	if err != nil {
		t.Fatalf("EvaluateLucene substring: %v", err)
	}
	ssql, sargs := mustSQL(t, sub.Select(id).Where(spred))
	if !strings.Contains(ssql, "ILIKE") || len(sargs) != 1 || sargs[0] != "%foo%" {
		t.Fatalf("substring sql = %s args = %#v", ssql, sargs)
	}
}

func TestWithExtraFieldsSkipsNilAndDuplicates(t *testing.T) {
	number := newField("number")
	base := &Model{Table: "drafts", Fields: []ModelField{number}}

	var nilField *Field[string]
	dup := &Field[string]{Column: "number", Expression: "'x'"}
	a := &Field[string]{Column: "a", Expression: "'a'"}
	a2 := &Field[string]{Column: "a", Expression: "'b'"}

	if got := base.WithExtraFields(nil, nilField, dup); got != base {
		t.Fatal("expected the receiver back when nothing is usable")
	}
	got := base.WithExtraFields(a, a2, dup)
	if len(got.Fields) != 2 || got.Fields[1] != ModelField(a) {
		t.Fatalf("fields = %#v", got.Fields)
	}
	if f, _ := got.Field("number"); f != ModelField(number) {
		t.Fatal("extra shadowed a real column")
	}
	var nilModel *Model
	if nilModel.WithExtraFields(a) != nil {
		t.Fatal("nil model should stay nil")
	}
}
