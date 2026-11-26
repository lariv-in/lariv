package lib

import (
	"errors"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Install registers the VNode model on the app, where handlers read it.
func TestInstallRegistersNodeModel(t *testing.T) {
	app := newTestApp(t)
	if _, err := Model(app); err != nil {
		t.Fatalf("Model after Install: %v", err)
	}
}

func TestModelLookupFailsWithoutInstall(t *testing.T) {
	if _, err := Model(&core.App{}); err == nil {
		t.Fatal("Model on a bare app returned no error")
	}
}

func TestNodeModelDeclaresNameAndSize(t *testing.T) {
	m := testModel(t)

	name, ok := m.Field("name")
	if !ok || name.SQLExpression() != "filesystem.decode_label(path)" {
		t.Fatalf("name field = %v, want the decode_label expression", name)
	}
	size, ok := m.Field("size")
	if !ok || !size.IsComputed() {
		t.Fatal("size must be a computed field: it has no column")
	}
	if _, _, err := m.Select(size).SQL(); !errors.Is(err, pgdb.ErrComputedField) {
		t.Fatalf("select of size err = %v, want ErrComputedField", err)
	}
}

func TestDefaultSelectOmitsComputedSize(t *testing.T) {
	sql, _, err := testModel(t).Select().SQL()
	if err != nil {
		t.Fatalf("default select error: %v", err)
	}
	if strings.Contains(sql, "size") {
		t.Fatalf("default select names the computed field: %s", sql)
	}
}

// Lucene offers size, and its value comes from the Filestore, so a size query needs the database.
func TestNodeLuceneOffersSizeButNeedsQuery(t *testing.T) {
	m := testModel(t)
	schema, err := m.LuceneSchema()
	if err != nil {
		t.Fatalf("LuceneSchema: %v", err)
	}
	if !strings.Contains(schema, `"size"`) {
		t.Fatalf("schema omits size: %s", schema)
	}
	if _, err := m.EvaluateLucene("size:>1024"); !errors.Is(err, pgdb.ErrComputedQuery) {
		t.Fatalf("EvaluateLucene size err = %v, want ErrComputedQuery", err)
	}
}

// selectNodes is the only read path into Node, so its columns must match what scanNode expects.
func TestSelectNodesUsesModelColumns(t *testing.T) {
	sel, err := selectNodes(testModel(t))
	if err != nil {
		t.Fatalf("selectNodes: %v", err)
	}
	if strings.Contains(sel, "size") {
		t.Fatalf("node select reads the computed size: %s", sel)
	}
	for _, want := range []string{`"filesystem"."filesystem_nodes"."id"`, `(path::text)`, `"filesystem"."filesystem_nodes"."permissions"`} {
		if !strings.Contains(sel, want) {
			t.Errorf("node select %q lacks %s", sel, want)
		}
	}
}

// The blob key is internal, so Lucene must not offer it, while the name stays searchable.
func TestNodeLuceneSchemaHidesBlobKey(t *testing.T) {
	schema, err := testModel(t).LuceneSchema()
	if err != nil {
		t.Fatalf("LuceneSchema: %v", err)
	}
	if strings.Contains(schema, `"file_path"`) {
		t.Fatalf("schema offers the blob key: %s", schema)
	}
	if !strings.Contains(schema, `"name"`) {
		t.Fatalf("schema omits name: %s", schema)
	}
}
