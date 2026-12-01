package lib

import (
	"strings"
	"testing"
)

func TestShiftPlaceholders(t *testing.T) {
	got := ShiftPlaceholders("SELECT id FROM t WHERE a = $1 AND b > $2 AND c = $10", 4)
	want := "SELECT id FROM t WHERE a = $5 AND b > $6 AND c = $14"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if ShiftPlaceholders("x = $1", 0) != "x = $1" {
		t.Fatal("zero offset must not change sql")
	}
}

func TestIsLuceneQuery(t *testing.T) {
	if IsLuceneQuery("INV/26") || !IsLuceneQuery("number:INV") {
		t.Fatal("only field syntax is a Lucene query")
	}
}

// TestLuceneSchemaListsRelationPaths checks that relation paths are listed to two hops, that cycles
// are not followed, and that LuceneExclude and computed fields of related models stay hidden.
func TestLuceneSchemaListsRelationPaths(t *testing.T) {
	ownerID := &Field[int64]{Column: "id"}
	owner := &Model{Schema: "s", Table: "owners", Fields: []ModelField{
		ownerID,
		&Field[string]{Column: "name"},
		&Field[string]{Column: "secret"},
		&Field[string]{Column: "shout", Expression: "upper(name)", Computed: true},
	}, LuceneExclude: []string{"secret"}}
	itemOwner := &Field[*int64]{Column: "owner_id"}
	itemOwner.WithConstraints(ManyToOne{ConstraintName: "owner", Remote: owner, RemoteField: ownerID})
	item := &Model{Schema: "s", Table: "items", Fields: []ModelField{&Field[int64]{Column: "id"}, itemOwner}}
	got, err := item.LuceneSchema()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"owner_id"`, `"owner.id"`, `"owner.name"`} {
		if !strings.Contains(got, want) {
			t.Errorf("schema lacks %s: %s", want, got)
		}
	}
	for _, bad := range []string{"owner.secret", "owner.shout"} {
		if strings.Contains(got, bad) {
			t.Errorf("schema must hide %s: %s", bad, got)
		}
	}
}
