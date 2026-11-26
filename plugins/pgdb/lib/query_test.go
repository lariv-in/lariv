package lib

import (
	"errors"
	"strings"
	"testing"
)

type testField struct {
	name        string
	sqlType     SqlType
	required    bool
	hasDefault  bool
	defaultVal  any
	constraints []Constraint
	computed    bool
	expression  string
}

func (f *testField) Name() string              { return f.name }
func (f *testField) SqlType() (SqlType, error) { return f.sqlType, nil }
func (f *testField) IsRequired() bool          { return f.required }
func (f *testField) Constraints() []Constraint {
	return f.constraints
}
func (f *testField) Default() any     { return f.defaultVal }
func (f *testField) HasDefault() bool { return f.hasDefault }
func (f *testField) IsComputed() bool { return f.computed }
func (f *testField) SQLExpression() string {
	return f.expression
}

func newField(name string, opts ...func(*testField)) *testField {
	f := &testField{name: name}
	for _, opt := range opts {
		opt(f)
	}
	return f
}

func required() func(*testField) {
	return func(f *testField) { f.required = true }
}

func withDefault(v any) func(*testField) {
	return func(f *testField) {
		f.hasDefault = true
		f.defaultVal = v
	}
}

func withConstraints(cs ...Constraint) func(*testField) {
	return func(f *testField) { f.constraints = cs }
}

func withSqlType(t SqlType) func(*testField) {
	return func(f *testField) { f.sqlType = t }
}

func mustSQL(t *testing.T, q interface{ SQL() (string, []any, error) }) (string, []any) {
	t.Helper()
	sql, args, err := q.SQL()
	if err != nil {
		t.Fatalf("SQL() unexpected error: %v", err)
	}
	return sql, args
}

func TestSelectAllQualified(t *testing.T) {
	id := newField("id", required())
	title := newField("title", required())
	posts := &Model{
		Schema: "blog",
		Table:  "posts",
		Fields: []ModelField{id, title},
	}

	sql, args := mustSQL(t, posts.Select())
	want := `SELECT "blog"."posts"."id", "blog"."posts"."title" FROM "blog"."posts"`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 0 {
		t.Fatalf("args = %#v, want empty", args)
	}
}

func TestSelectWhereAndOrderLimitOffset(t *testing.T) {
	id := newField("id", required())
	title := newField("title", required())
	published := newField("published")
	posts := &Model{
		Schema: "blog",
		Table:  "posts",
		Fields: []ModelField{id, title, published},
	}

	sql, args := mustSQL(t, posts.Select(title).
		Where(Eq(published, true)).
		Where(ILike(title, "%lariv%")).
		OrderBy(id, Desc).
		Limit(20).
		Offset(5))

	want := `SELECT "blog"."posts"."title" FROM "blog"."posts" WHERE "blog"."posts"."published" = $1 AND "blog"."posts"."title" ILIKE $2 ORDER BY "blog"."posts"."id" DESC LIMIT $3 OFFSET $4`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 4 || args[0] != true || args[1] != "%lariv%" || args[2] != 20 || args[3] != 5 {
		t.Fatalf("args = %#v", args)
	}
}

func TestEqNilIsNull(t *testing.T) {
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title}}

	sql, args := mustSQL(t, posts.Select(title).Where(Eq(title, nil)))
	want := `SELECT "posts"."title" FROM "posts" WHERE "posts"."title" IS NULL`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 0 {
		t.Fatalf("args = %#v, want empty", args)
	}
}

func TestInAndEmptyIn(t *testing.T) {
	id := newField("id")
	posts := &Model{Table: "posts", Fields: []ModelField{id}}

	sql, args := mustSQL(t, posts.Select(id).Where(In(id, 1, 2, 3)))
	want := `SELECT "posts"."id" FROM "posts" WHERE "posts"."id" IN ($1, $2, $3)`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 3 {
		t.Fatalf("args = %#v", args)
	}

	_, _, err := posts.Select(id).Where(In(id)).SQL()
	if !errors.Is(err, ErrEmptyIn) {
		t.Fatalf("err = %v, want ErrEmptyIn", err)
	}
}

func TestInsertOmitsDefaultAndRequiresRequired(t *testing.T) {
	id := newField("id", required(), withDefault(0))
	title := newField("title", required())
	views := newField("views", withDefault(0))
	posts := &Model{Table: "posts", Fields: []ModelField{id, title, views}}

	sql, args := mustSQL(t, posts.Insert(FieldValues{Field: title, Value: "hello"}))
	want := `INSERT INTO "posts" ("title") VALUES ($1)`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "hello" {
		t.Fatalf("args = %#v", args)
	}

	_, _, err := posts.Insert().SQL()
	if !errors.Is(err, ErrMissingRequired) {
		t.Fatalf("err = %v, want ErrMissingRequired", err)
	}
}

func TestUpdateDeleteWhereGuard(t *testing.T) {
	title := newField("title")
	id := newField("id")
	posts := &Model{Table: "posts", Fields: []ModelField{id, title}}

	_, _, err := posts.Update(FieldValues{Field: title, Value: "x"}).SQL()
	if !errors.Is(err, ErrMissingWhere) {
		t.Fatalf("err = %v, want ErrMissingWhere", err)
	}

	sql, args := mustSQL(t, posts.Update(FieldValues{Field: title, Value: "x"}).Where(Eq(id, 1)))
	want := `UPDATE "posts" SET "title" = $1 WHERE "posts"."id" = $2`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 2 || args[0] != "x" || args[1] != 1 {
		t.Fatalf("args = %#v", args)
	}

	_, _, err = posts.Delete().SQL()
	if !errors.Is(err, ErrMissingWhere) {
		t.Fatalf("err = %v, want ErrMissingWhere", err)
	}

	sql, args = mustSQL(t, posts.Delete().AllowAll())
	want = `DELETE FROM "posts"`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 0 {
		t.Fatalf("args = %#v", args)
	}

	_, _, err = posts.Update().Where(Eq(id, 1)).SQL()
	if !errors.Is(err, ErrEmptyUpdate) {
		t.Fatalf("err = %v, want ErrEmptyUpdate", err)
	}
}

func TestManyToOneJoin(t *testing.T) {
	userID := newField("id", required())
	userName := newField("name", required())
	users := &Model{
		Schema: "blog",
		Table:  "users",
		Fields: []ModelField{userID, userName},
	}

	authorRel := ManyToOne{
		ConstraintName: "author",
		Remote:         users,
		RemoteField:    userID,
	}
	postID := newField("id", required())
	title := newField("title", required())
	authorID := newField("author_id", required(), withConstraints(authorRel))
	published := newField("published")
	posts := &Model{
		Schema: "blog",
		Table:  "posts",
		Fields: []ModelField{postID, title, authorID, published},
	}

	joined := posts.Select(title).Join(authorID, authorRel)
	joined.Select(userName)
	sql, args := mustSQL(t, joined.Where(Eq(published, true)).Limit(20))

	want := `SELECT "blog"."posts"."title", "author"."name" FROM "blog"."posts" JOIN "blog"."users" AS "author" ON "blog"."posts"."author_id" = "author"."id" WHERE "blog"."posts"."published" = $1 LIMIT $2`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 2 || args[0] != true || args[1] != 20 {
		t.Fatalf("args = %#v", args)
	}
}

func TestManyToManyJoin(t *testing.T) {
	tagID := newField("id", required())
	tagName := newField("name", required())
	tags := &Model{Schema: "blog", Table: "tags", Fields: []ModelField{tagID, tagName}}

	postID := newField("id", required())
	title := newField("title", required())

	throughPostID := newField("post_id", required())
	throughTagID := newField("tag_id", required())
	through := &Model{
		Schema: "blog",
		Table:  "post_tags",
		Fields: []ModelField{throughPostID, throughTagID},
	}

	tagsRel := ManyToMany{
		ConstraintName: "tags",
		Through:        through,
		ThroughLocal:   throughPostID,
		ThroughRemote:  throughTagID,
		Remote:         tags,
		RemoteField:    tagID,
	}
	postID.constraints = []Constraint{tagsRel}
	posts := &Model{
		Schema: "blog",
		Table:  "posts",
		Fields: []ModelField{postID, title},
	}

	joined := posts.Select(title).Join(postID, tagsRel)
	joined.Select(tagName)
	sql, args := mustSQL(t, joined)

	want := strings.Join([]string{
		`SELECT "blog"."posts"."title", "tags"."name" FROM "blog"."posts"`,
		`JOIN "blog"."post_tags" AS "tags__through" ON "blog"."posts"."id" = "tags__through"."post_id"`,
		`JOIN "blog"."tags" AS "tags" ON "tags__through"."tag_id" = "tags"."id"`,
	}, " ")
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 0 {
		t.Fatalf("args = %#v", args)
	}
}

func TestAmbiguousFieldTwoAliases(t *testing.T) {
	userID := newField("id", required())
	userName := newField("name", required())
	users := &Model{Table: "users", Fields: []ModelField{userID, userName}}

	authorRel := ManyToOne{ConstraintName: "author", Remote: users, RemoteField: userID}
	editorRel := ManyToOne{ConstraintName: "editor", Remote: users, RemoteField: userID}

	authorID := newField("author_id", withConstraints(authorRel))
	editorID := newField("editor_id", withConstraints(editorRel))
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title, authorID, editorID}}

	q := posts.Select(title).Join(authorID, authorRel).Query()
	q.Join(editorID, editorRel)
	_, _, err := q.Where(Eq(userName, "x")).SQL()
	if !errors.Is(err, ErrAmbiguousField) {
		t.Fatalf("err = %v, want ErrAmbiguousField", err)
	}

	author := posts.Select(title).Join(authorID, authorRel)
	editor := author.Query().Join(editorID, editorRel)
	sql, args := mustSQL(t, author.Query().Where(author.Eq(userName, "a")).Where(editor.Eq(userName, "b")))
	if !strings.Contains(sql, `"author"."name" = $1`) {
		t.Fatalf("missing author predicate: %s", sql)
	}
	if !strings.Contains(sql, `"editor"."name" = $2`) {
		t.Fatalf("missing editor predicate: %s", sql)
	}
	if len(args) != 2 || args[0] != "a" || args[1] != "b" {
		t.Fatalf("args = %#v", args)
	}
}

func TestJoinOnWriteAndRepeatedAlias(t *testing.T) {
	userID := newField("id")
	users := &Model{Table: "users", Fields: []ModelField{userID}}
	rel := ManyToOne{ConstraintName: "author", Remote: users, RemoteField: userID}
	authorID := newField("author_id", withConstraints(rel))
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title, authorID}}

	_, _, err := posts.Update(FieldValues{Field: title, Value: "x"}).
		Where(Eq(title, "y")).
		Join(authorID, rel).
		SQL()
	if !errors.Is(err, ErrJoinOnWrite) {
		t.Fatalf("err = %v, want ErrJoinOnWrite", err)
	}

	q := posts.Select(title).Join(authorID, rel).Query()
	q.Join(authorID, rel)
	_, _, err = q.SQL()
	if !errors.Is(err, ErrRepeatedAlias) {
		t.Fatalf("err = %v, want ErrRepeatedAlias", err)
	}
}

func TestUnknownFieldAndDuplicateName(t *testing.T) {
	title := newField("title")
	other := newField("other")
	posts := &Model{Table: "posts", Fields: []ModelField{title}}

	_, _, err := posts.Select(other).SQL()
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("err = %v, want ErrUnknownField", err)
	}

	dup := &Model{Table: "posts", Fields: []ModelField{newField("title"), newField("title")}}
	_, _, err = dup.Select().SQL()
	if !errors.Is(err, ErrDuplicateField) {
		t.Fatalf("err = %v, want ErrDuplicateField", err)
	}
}

func TestModelFieldLookup(t *testing.T) {
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title}}
	f, ok := posts.Field("title")
	if !ok || f != title {
		t.Fatalf("Field(title) = %v, %v", f, ok)
	}
	if _, ok := posts.Field("missing"); ok {
		t.Fatal("expected missing field")
	}
}

func TestAndOrNot(t *testing.T) {
	id := newField("id")
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{id, title}}

	sql, args := mustSQL(t, posts.Select(id).Where(And(
		Or(Eq(id, 1), Eq(id, 2)),
		Not(Eq(title, "x")),
	)))
	want := `SELECT "posts"."id" FROM "posts" WHERE (("posts"."id" = $1 OR "posts"."id" = $2) AND NOT("posts"."title" = $3))`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 3 {
		t.Fatalf("args = %#v", args)
	}
}

func TestSqlTypeCastsOnArgs(t *testing.T) {
	id := newField("id", withSqlType("integer"))
	title := newField("title", withSqlType("text"), required())
	posts := &Model{Table: "posts", Fields: []ModelField{id, title}}

	sql, args := mustSQL(t, posts.Insert(FieldValues{Field: title, Value: "hello"}).Returning(id))
	want := `INSERT INTO "posts" ("title") VALUES ($1::text) RETURNING "posts"."id"`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "hello" {
		t.Fatalf("args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Update(FieldValues{Field: title, Value: "x"}).Where(Eq(id, 7)))
	want = `UPDATE "posts" SET "title" = $1::text WHERE "posts"."id" = $2::integer`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 2 || args[0] != "x" || args[1] != 7 {
		t.Fatalf("args = %#v", args)
	}
}
