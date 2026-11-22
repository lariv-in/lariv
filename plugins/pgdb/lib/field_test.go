package lib

import (
	"errors"
	"testing"
)

func TestFieldImplementsModelField(t *testing.T) {
	var _ ModelField = (*Field[string])(nil)

	title := &Field[string]{Column: "title", Required: true}
	id := (&Field[int]{Column: "id", Required: true}).WithDefault(0)
	views := (&Field[int]{Column: "views"}).WithDefault(0)

	if got, err := title.SqlType(); err != nil || got != "text" {
		t.Fatalf("title.SqlType() = %q, %v", got, err)
	}
	if got, err := id.SqlType(); err != nil || got != "integer" {
		t.Fatalf("id.SqlType() = %q, %v", got, err)
	}

	posts := &Model{
		Table:  "posts",
		Fields: []ModelField{id, title, views},
	}

	sql, args, err := posts.Insert(title.Value("hello")).SQL()
	if err != nil {
		t.Fatal(err)
	}
	want := `INSERT INTO "posts" ("title") VALUES ($1::text)`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "hello" {
		t.Fatalf("args = %#v", args)
	}

	sql, args, err = posts.Select(title).Where(title.ILike("%x%")).Where(id.In(1, 2)).SQL()
	if err != nil {
		t.Fatal(err)
	}
	want = `SELECT "posts"."title" FROM "posts" WHERE "posts"."title" ILIKE $1::text AND "posts"."id" IN ($2::integer, $3::integer)`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 3 || args[0] != "%x%" || args[1] != 1 || args[2] != 2 {
		t.Fatalf("args = %#v", args)
	}
}

func TestFieldExplicitSqlTypeOverridesDerivation(t *testing.T) {
	slug := &Field[string]{Column: "slug", Type: "citext", Required: true}
	got, err := slug.SqlType()
	if err != nil {
		t.Fatal(err)
	}
	if got != "citext" {
		t.Fatalf("SqlType = %q, want citext", got)
	}

	posts := &Model{Table: "posts", Fields: []ModelField{slug}}
	sql, _, err := posts.Insert(slug.Value("Hello")).SQL()
	if err != nil {
		t.Fatal(err)
	}
	want := `INSERT INTO "posts" ("slug") VALUES ($1::citext)`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
}

func TestFieldUnknownSqlTypeErrors(t *testing.T) {
	type customID struct{ n int }

	id := &Field[customID]{Column: "id", Required: true}
	_, err := id.SqlType()
	if !errors.Is(err, ErrUnknownSqlType) {
		t.Fatalf("SqlType() err = %v, want ErrUnknownSqlType", err)
	}

	posts := &Model{Table: "posts", Fields: []ModelField{id}}
	_, _, err = posts.Select(id).Where(id.Eq(customID{n: 1})).SQL()
	if !errors.Is(err, ErrUnknownSqlType) {
		t.Fatalf("SQL() err = %v, want ErrUnknownSqlType", err)
	}

	id.Type = "custom_id"
	got, err := id.SqlType()
	if err != nil || got != "custom_id" {
		t.Fatalf("SqlType() = %q, %v", got, err)
	}
}

func TestFieldLookupAndConstraints(t *testing.T) {
	userID := &Field[int]{Column: "id", Required: true}
	users := &Model{Table: "users", Fields: []ModelField{userID}}
	rel := ManyToOne{ConstraintName: "author", Remote: users, RemoteField: userID}
	authorID := (&Field[int]{Column: "author_id", Required: true}).WithConstraints(rel)
	title := &Field[string]{Column: "title", Required: true}
	posts := &Model{Table: "posts", Fields: []ModelField{title, authorID}}

	f, ok := posts.Field("author_id")
	if !ok || f != authorID {
		t.Fatalf("Field lookup failed: %v %v", f, ok)
	}
	if len(authorID.Constraints()) != 1 {
		t.Fatalf("constraints = %#v", authorID.Constraints())
	}

	_, _, err := posts.Select(title).Join(authorID, rel).SQL()
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = posts.Select(title).Where(In(authorID)).SQL()
	if !errors.Is(err, ErrEmptyIn) {
		t.Fatalf("err = %v, want ErrEmptyIn", err)
	}
}
