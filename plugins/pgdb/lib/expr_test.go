package lib

import (
	"errors"
	"strings"
	"testing"
)

func TestOpFuncCastLtreeAndVector(t *testing.T) {
	path := &Field[string]{Column: "name", Type: "ltree", Required: true}
	embedding := &Field[string]{Column: "embedding", Type: "vector", Required: true}
	tags := &Model{Table: "tags", Fields: []ModelField{path, embedding}}

	sql, args := mustSQL(t, tags.Select(path).Where(And(
		Op(Col(path), "@>", Arg("blog.golang", "ltree")),
		Op(Col(path), "~", Arg("*.golang.*", "lquery")),
		Op(Func("nlevel", Col(path)), "<", Arg(3, "integer")),
		Op(Col(embedding), "<=>", Arg("[1,2,3]", "vector")),
	)))

	wantParts := []string{
		`"tags"."name" @> $1::ltree`,
		`"tags"."name" ~ $2::lquery`,
		`nlevel("tags"."name") < $3::integer`,
		`"tags"."embedding" <=> $4::vector`,
	}
	for _, part := range wantParts {
		if !strings.Contains(sql, part) {
			t.Fatalf("missing %q in\n%s", part, sql)
		}
	}
	if len(args) != 4 || args[0] != "blog.golang" || args[1] != "*.golang.*" || args[2] != 3 || args[3] != "[1,2,3]" {
		t.Fatalf("args = %#v", args)
	}
}

func TestCastColumn(t *testing.T) {
	path := &Field[string]{Column: "name", Type: "ltree", Required: true}
	tags := &Model{Table: "tags", Fields: []ModelField{path}}

	sql, args := mustSQL(t, tags.Select(path).Where(
		Op(Cast(Col(path), "text"), "=", Arg("blog.golang", "text")),
	))
	want := `SELECT "tags"."name" FROM "tags" WHERE "tags"."name"::text = $1::text`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "blog.golang" {
		t.Fatalf("args = %#v", args)
	}
}

func TestCastEmptySqlTypeErrors(t *testing.T) {
	path := &Field[string]{Column: "name", Type: "ltree"}
	tags := &Model{Table: "tags", Fields: []ModelField{path}}
	_, _, err := tags.Select(path).Where(Cast(Col(path), "")).SQL()
	if !errors.Is(err, ErrUnknownSqlType) {
		t.Fatalf("err = %v, want ErrUnknownSqlType", err)
	}
}

func TestInvalidOpAndFuncRejected(t *testing.T) {
	path := &Field[string]{Column: "name", Type: "ltree"}
	tags := &Model{Table: "tags", Fields: []ModelField{path}}

	_, _, err := tags.Select(path).Where(Op(Col(path), "OR 1=1 --", Arg("x", "ltree"))).SQL()
	if !errors.Is(err, ErrInvalidOp) {
		t.Fatalf("err = %v, want ErrInvalidOp", err)
	}

	_, _, err = tags.Select(path).Where(Op(Col(path), "@> ;", Arg("x", "ltree"))).SQL()
	if !errors.Is(err, ErrInvalidOp) {
		t.Fatalf("err = %v, want ErrInvalidOp", err)
	}

	_, _, err = tags.Select(path).Where(Func("nlevel;drop", Col(path))).SQL()
	if !errors.Is(err, ErrInvalidFunc) {
		t.Fatalf("err = %v, want ErrInvalidFunc", err)
	}

	_, _, err = tags.Select(path).Where(Func("nlevel (x)", Col(path))).SQL()
	if !errors.Is(err, ErrInvalidFunc) {
		t.Fatalf("err = %v, want ErrInvalidFunc", err)
	}

	sql, _ := mustSQL(t, tags.Select(path).Where(Func("public.nlevel", Col(path))))
	if !strings.Contains(sql, `public.nlevel("tags"."name")`) {
		t.Fatalf("schema-qualified func missing: %s", sql)
	}
}

func TestArgWithoutCast(t *testing.T) {
	id := &Field[int]{Column: "id", Required: true}
	posts := &Model{Table: "posts", Fields: []ModelField{id}}
	sql, args := mustSQL(t, posts.Select(id).Where(Op(Col(id), "=", Arg(1, ""))))
	want := `SELECT "posts"."id" FROM "posts" WHERE "posts"."id" = $1`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != 1 {
		t.Fatalf("args = %#v", args)
	}
}
