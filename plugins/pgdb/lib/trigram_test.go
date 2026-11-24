package lib

import (
	"errors"
	"testing"
)

func TestTrigramIndexSQL(t *testing.T) {
	title := newField("title")
	posts := &Model{Schema: "blog", Table: "posts", Fields: []ModelField{title}}

	stmts, err := posts.TrigramIndexSQL(title)
	if err != nil {
		t.Fatalf("TrigramIndexSQL() unexpected error: %v", err)
	}
	want := []string{
		"CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public",
		`CREATE INDEX IF NOT EXISTS "posts_title_trgm" ON "blog"."posts" USING gin (LOWER("title") public.gin_trgm_ops)`,
	}
	if len(stmts) != len(want) {
		t.Fatalf("stmts = %#v, want %#v", stmts, want)
	}
	for i := range want {
		if stmts[i] != want[i] {
			t.Fatalf("stmt %d\n got: %s\nwant: %s", i, stmts[i], want[i])
		}
	}
}

func TestTrigramIndexSQLExtensionOnly(t *testing.T) {
	posts := &Model{Table: "posts"}
	stmts, err := posts.TrigramIndexSQL()
	if err != nil {
		t.Fatalf("TrigramIndexSQL() unexpected error: %v", err)
	}
	if len(stmts) != 1 {
		t.Fatalf("stmts = %#v, want only the extension", stmts)
	}
}

func TestTrigramIndexSQLRejectsUnknownField(t *testing.T) {
	posts := &Model{Table: "posts", Fields: []ModelField{newField("title")}}
	_, err := posts.TrigramIndexSQL(newField("title"))
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("err = %v, want ErrUnknownField", err)
	}

	var nilModel *Model
	if _, err := nilModel.TrigramIndexSQL(); !errors.Is(err, ErrNilModel) {
		t.Fatalf("nil err = %v, want ErrNilModel", err)
	}
}
