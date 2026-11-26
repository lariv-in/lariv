package lib

import (
	"errors"
	"strings"
	"testing"
)

func TestLuceneExcludeHidesColumnFromParser(t *testing.T) {
	title := newField("title")
	secret := newField("secret")
	posts := &Model{
		Table:         "posts",
		Fields:        []ModelField{title, secret},
		LuceneExclude: []string{"secret"},
	}

	_, err := posts.EvaluateLucene("secret:x")
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("excluded column err = %v, want ErrUnknownField", err)
	}

	sql, _ := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:hello")))
	if sql == "" {
		t.Fatal("visible column produced no sql")
	}
}

func TestLuceneExcludeDoesNotChangeModelFields(t *testing.T) {
	title := newField("title")
	secret := newField("secret")
	posts := &Model{
		Table:         "posts",
		Fields:        []ModelField{title, secret},
		LuceneExclude: []string{"secret"},
	}

	if _, ok := posts.Field("secret"); !ok {
		t.Fatal("Field() lost an excluded column; exclusion must only affect Lucene")
	}
	if len(posts.Fields) != 2 {
		t.Fatalf("Fields len = %d, want 2", len(posts.Fields))
	}
}

func TestLuceneSchemaOmitsExcludedFields(t *testing.T) {
	posts := &Model{
		Table:         "posts",
		Fields:        []ModelField{newField("id"), newField("title"), newField("secret"), newField("body")},
		LuceneExclude: []string{"id", "secret"},
	}

	got, err := posts.LuceneSchema()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"fields":[{"name":"title"},{"name":"body"}]}`
	if got != want {
		t.Fatalf("LuceneSchema() = %s, want %s", got, want)
	}
}

func TestLuceneSchemaWithoutExcludeListsAllFields(t *testing.T) {
	posts := &Model{Table: "posts", Fields: []ModelField{newField("title"), newField("id")}}

	got, err := posts.LuceneSchema()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"fields":[{"name":"title"},{"name":"id"}]}`
	if got != want {
		t.Fatalf("LuceneSchema() = %s, want %s", got, want)
	}
}

func TestLuceneExcludeTypoFailsLoudly(t *testing.T) {
	posts := &Model{
		Table:         "posts",
		Fields:        []ModelField{newField("title"), newField("password")},
		LuceneExclude: []string{"passwrod"},
	}

	_, err := posts.EvaluateLucene("title:hello")
	if !errors.Is(err, ErrUnknownLuceneExclude) {
		t.Fatalf("EvaluateLucene err = %v, want ErrUnknownLuceneExclude", err)
	}

	_, err = posts.LuceneSchema()
	if !errors.Is(err, ErrUnknownLuceneExclude) {
		t.Fatalf("LuceneSchema err = %v, want ErrUnknownLuceneExclude", err)
	}
}

func TestLuceneExcludeAppliesToRelatedModel(t *testing.T) {
	userID := newField("id", required())
	userName := newField("name", required())
	users := &Model{
		Schema:        "blog",
		Table:         "users",
		Fields:        []ModelField{userID, userName},
		LuceneExclude: []string{"name"},
	}

	authorRel := ManyToOne{ConstraintName: "author", Remote: users, RemoteField: userID}
	title := newField("title")
	authorID := newField("author_id", withConstraints(authorRel))
	posts := &Model{Schema: "blog", Table: "posts", Fields: []ModelField{title, authorID}}

	_, err := posts.EvaluateLucene("author.name:Ada")
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("excluded related column err = %v, want ErrUnknownField", err)
	}
}

func TestEvaluateLuceneStringOnNonTextColumn(t *testing.T) {
	active := newField("active", withSqlType("boolean"))
	created := newField("created", withSqlType("timestamptz"))
	posts := &Model{Table: "posts", Fields: []ModelField{active, created}}

	sql, args := mustSQL(t, posts.Select(active).Where(mustLucene(t, posts, "active:true")))
	want := `SELECT "posts"."active" FROM "posts" WHERE "posts"."active" = $1::boolean`
	if sql != want {
		t.Fatalf("boolean sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "true" {
		t.Fatalf("boolean args = %#v", args)
	}

	sql, _ = mustSQL(t, posts.Select(created).Where(mustLucene(t, posts, "created:>2000-01-01")))
	if strings.Contains(sql, "LOWER") || strings.Contains(sql, "LIKE") {
		t.Fatalf("timestamp compare used text matching: %s", sql)
	}
}

func TestLuceneSchemaNilModel(t *testing.T) {
	var nilModel *Model
	if _, err := nilModel.LuceneSchema(); !errors.Is(err, ErrNilModel) {
		t.Fatalf("nil LuceneSchema err = %v, want ErrNilModel", err)
	}
}
