package lib

import (
	"errors"
	"slices"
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
	if strings.Contains(sql, `."size"`) {
		t.Fatalf("default select names the computed field: %s", sql)
	}
}

// Lucene offers size, and its value totals the cached sizes, so a size query needs the database.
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
	if strings.Contains(sel, `."size"`) {
		t.Fatalf("node select reads the computed size: %s", sel)
	}
	for _, want := range []string{`"filesystem"."filesystem_nodes"."id"`, `(path::text)`, `"filesystem"."filesystem_nodes"."permissions"`, `"filesystem"."filesystem_nodes"."size_bytes"`} {
		if !strings.Contains(sel, want) {
			t.Errorf("node select %q lacks %s", sel, want)
		}
	}
}

// The blob key and its size cache are internal, so Lucene must not offer them, while the name stays
// searchable. Lucene offers size, which totals folders.
func TestNodeLuceneSchemaHidesBlobKey(t *testing.T) {
	schema, err := testModel(t).LuceneSchema()
	if err != nil {
		t.Fatalf("LuceneSchema: %v", err)
	}
	if strings.Contains(schema, `"file_path"`) {
		t.Fatalf("schema offers the blob key: %s", schema)
	}
	if strings.Contains(schema, `"size_bytes"`) {
		t.Fatalf("schema offers the size cache: %s", schema)
	}
	if !strings.Contains(schema, `"name"`) {
		t.Fatalf("schema omits name: %s", schema)
	}
}

func TestListChildrenSQL(t *testing.T) {
	m := testModel(t)
	docs := &Node{Path: "docs"}
	sub := &Node{Path: "docs.sub"}

	tests := []struct {
		name            string
		parent          *Node
		onlyDirectories bool
		sub             string
		subArgs         []any
		wantWhere       []string
		notWhere        []string
		wantArgs        []any
	}{
		{
			name:      "browse root",
			wantWhere: []string{"WHERE public.nlevel(path) = 1"},
		},
		{
			name:      "browse folder",
			parent:    docs,
			wantWhere: []string{"path <@ $1::public.ltree", "public.nlevel(path) = public.nlevel($1::public.ltree) + 1"},
			wantArgs:  []any{"docs"},
		},
		{
			name:      "search from root",
			sub:       "SELECT id FROM t WHERE name ILIKE $1",
			subArgs:   []any{"%notes%"},
			wantWhere: []string{"id IN (SELECT id FROM t WHERE name ILIKE $1)"},
			notWhere:  []string{"path <@"},
			wantArgs:  []any{"%notes%"},
		},
		{
			name:      "search inside folder with 1 subquery arg",
			parent:    sub,
			sub:       "SELECT id FROM t WHERE name ILIKE $1",
			subArgs:   []any{"%notes%"},
			wantWhere: []string{"id IN (SELECT id FROM t WHERE name ILIKE $1)", "path <@ $2::public.ltree", "path <> $2::public.ltree"},
			wantArgs:  []any{"%notes%", "docs.sub"},
		},
		{
			name:            "search inside folder with 0 subquery args",
			parent:          sub,
			onlyDirectories: true,
			sub:             "SELECT id FROM t WHERE FALSE",
			wantWhere:       []string{"id IN (SELECT id FROM t WHERE FALSE)", "path <@ $1::public.ltree", "path <> $1::public.ltree", "is_directory"},
			wantArgs:        []any{"docs.sub"},
		},
		{
			name:      "search inside folder with 2 subquery args",
			parent:    sub,
			sub:       "SELECT id FROM t WHERE a = $1 AND b = $2",
			subArgs:   []any{"x", "y"},
			wantWhere: []string{"id IN (SELECT id FROM t WHERE a = $1 AND b = $2)", "path <@ $3::public.ltree", "path <> $3::public.ltree"},
			wantArgs:  []any{"x", "y", "docs.sub"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			query, args, err := listChildrenSQL(m, tc.parent, tc.onlyDirectories, tc.sub, tc.subArgs)
			if err != nil {
				t.Fatalf("listChildrenSQL: %v", err)
			}
			for _, w := range tc.wantWhere {
				if !strings.Contains(query, w) {
					t.Errorf("query missing %q:\n%s", w, query)
				}
			}
			for _, nw := range tc.notWhere {
				if strings.Contains(query, nw) {
					t.Errorf("query unexpectedly contains %q:\n%s", nw, query)
				}
			}
			if !slices.Equal(args, tc.wantArgs) {
				t.Errorf("args = %#v, want %#v", args, tc.wantArgs)
			}
		})
	}
}
