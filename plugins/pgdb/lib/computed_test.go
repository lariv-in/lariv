package lib

import (
	"errors"
	"strings"
	"testing"
)

func computedField() func(*testField) {
	return func(f *testField) { f.computed = true }
}

func TestComputedFieldIsNotSelectedByDefault(t *testing.T) {
	id := newField("id", required())
	size := newField("size", computedField())
	files := &Model{Table: "files", Fields: []ModelField{id, size}}

	sql, _ := mustSQL(t, files.Select())
	want := `SELECT "files"."id" FROM "files"`
	if sql != want {
		t.Fatalf("default select = %q, want %q", sql, want)
	}
}

func TestComputedFieldRejectedInSQL(t *testing.T) {
	id := newField("id", required())
	size := newField("size", computedField())
	files := &Model{Table: "files", Fields: []ModelField{id, size}}

	cases := map[string]*Query{
		"select":    files.Select(size),
		"where":     files.Select(id).Where(Eq(size, 1)),
		"order":     files.Select(id).OrderBy(size, Asc),
		"returning": files.Delete().Where(Eq(id, 1)).Returning(size),
	}
	for name, q := range cases {
		if _, _, err := q.SQL(); !errors.Is(err, ErrComputedField) {
			t.Errorf("%s: err = %v, want ErrComputedField", name, err)
		}
	}
}

func TestComputedFieldRejectedOnWrite(t *testing.T) {
	id := newField("id", required())
	size := newField("size", computedField())
	files := &Model{Table: "files", Fields: []ModelField{id, size}}

	if _, _, err := files.Insert(FieldValues{Field: size, Value: 7}).SQL(); !errors.Is(err, ErrComputedField) {
		t.Errorf("insert: err = %v, want ErrComputedField", err)
	}
	if _, _, err := files.Update(FieldValues{Field: size, Value: 7}).Where(Eq(id, 1)).SQL(); !errors.Is(err, ErrComputedField) {
		t.Errorf("update: err = %v, want ErrComputedField", err)
	}
}

func TestComputedFieldHiddenFromLucene(t *testing.T) {
	name := newField("name")
	size := newField("size", computedField())
	files := &Model{Table: "files", Fields: []ModelField{name, size}, DefaultSearchField: "name"}

	schema, err := files.LuceneSchema()
	if err != nil {
		t.Fatalf("LuceneSchema() error: %v", err)
	}
	if strings.Contains(schema, `"size"`) {
		t.Fatalf("schema lists computed field: %s", schema)
	}
	if _, err := files.EvaluateLucene("size:>10"); !errors.Is(err, ErrUnknownField) {
		t.Fatalf("lucene size err = %v, want ErrUnknownField", err)
	}
}
