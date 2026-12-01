package lib

import (
	"strings"
	"testing"
)

func TestTextColumnsAndPlainTextMatch(t *testing.T) {
	m := &Model{Table: "t", LuceneExclude: []string{"secret"}, Fields: []ModelField{
		&Field[int64]{Column: "id"},
		&Field[*string]{Column: "number"},
		&Field[string]{Column: "reference"},
		&Field[string]{Column: "secret"},
		&Field[*int64]{Column: "bank_account_id"},
	}}
	got := m.TextColumns()
	if strings.Join(got, ",") != "number,reference" {
		t.Fatalf("text columns %v", got)
	}
	want := "(LOWER(COALESCE(p.number::text, '')) LIKE $2 OR LOWER(COALESCE(p.reference::text, '')) LIKE $2)"
	if sql := m.PlainTextMatch("p", 2); sql != want {
		t.Fatalf("got %q", sql)
	}
	if strings.Contains(m.PlainTextMatch("p", 1), "%") {
		t.Fatal("predicate must not contain %")
	}
	if (&Model{}).PlainTextMatch("", 1) != "FALSE" || (*Model)(nil).PlainTextMatch("", 1) != "FALSE" {
		t.Fatal("no text columns must give FALSE")
	}
}

func TestLikePattern(t *testing.T) {
	if LikePattern("  ") != "" {
		t.Fatal("empty query must give empty pattern")
	}
	if got := LikePattern(" INV_1%\\ "); got != `%inv\_1\%\\%` {
		t.Fatalf("got %q", got)
	}
}
