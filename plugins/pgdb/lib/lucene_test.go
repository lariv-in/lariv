package lib

import (
	"errors"
	"strings"
	"testing"
)

func mustLucene(t *testing.T, m *Model, query string) Expr {
	t.Helper()
	ex, err := m.EvaluateLucene(query)
	if err != nil {
		t.Fatalf("EvaluateLucene(%q) unexpected error: %v", query, err)
	}
	return ex
}

func TestSearchField(t *testing.T) {
	title := newField("title")
	posts := &Model{
		Table:              "posts",
		Fields:             []ModelField{title, newField("id")},
		DefaultSearchField: "title",
	}
	got, ok := posts.SearchField()
	if !ok || got != title {
		t.Fatalf("SearchField() = %#v, %v", got, ok)
	}

	posts.DefaultSearchField = "missing"
	if _, ok := posts.SearchField(); ok {
		t.Fatal("SearchField() found a missing field")
	}
	var nilModel *Model
	if _, ok := nilModel.SearchField(); ok {
		t.Fatal("nil SearchField() ok")
	}
}

func TestEvaluateLuceneDefaultField(t *testing.T) {
	color := newField("color")
	posts := &Model{
		Table:              "posts",
		Fields:             []ModelField{color},
		DefaultSearchField: "color",
	}
	if got, ok := posts.SearchField(); !ok || got != color {
		t.Fatalf("SearchField() = %#v, %v", got, ok)
	}

	sql, args := mustSQL(t, posts.Select().Where(mustLucene(t, posts, "red OR green")))
	want := `SELECT "posts"."color" FROM "posts" WHERE ((word_similarity($1::text, LOWER("posts"."color")) >= $2::real OR LOWER("posts"."color") LIKE $3::text) OR (word_similarity($4::text, LOWER("posts"."color")) >= $5::real OR LOWER("posts"."color") LIKE $6::text))`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 6 || args[0] != "red" || args[2] != "%red%" || args[3] != "green" {
		t.Fatalf("args = %#v", args)
	}
}

func TestEvaluateLuceneColumn(t *testing.T) {
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title}}

	sql, args := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:hello")))
	want := `SELECT "posts"."title" FROM "posts" WHERE (word_similarity($1::text, LOWER("posts"."title")) >= $2::real OR LOWER("posts"."title") LIKE $3::text)`
	if sql != want {
		t.Fatalf("fuzzy sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 3 || args[0] != "hello" || args[1] != fuzzyThreshold || args[2] != "%hello%" {
		t.Fatalf("fuzzy args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:hel*")))
	want = `SELECT "posts"."title" FROM "posts" WHERE LOWER("posts"."title") LIKE $1::text`
	if sql != want {
		t.Fatalf("wildcard sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "hel%" {
		t.Fatalf("wildcard args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:H?LLO")))
	if sql != want {
		t.Fatalf("single-char wildcard sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "h_llo" {
		t.Fatalf("single-char wildcard args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, `title:100\%*`)))
	if sql != want {
		t.Fatalf("escaped wildcard sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != `100\%%` {
		t.Fatalf("escaped wildcard args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:/ab.*/")))
	want = `SELECT "posts"."title" FROM "posts" WHERE "posts"."title" ~ $1`
	if sql != want {
		t.Fatalf("regexp sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "ab.*" {
		t.Fatalf("regexp args = %#v", args)
	}
}

func TestEvaluateLuceneExact(t *testing.T) {
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title}}
	want := `SELECT "posts"."title" FROM "posts" WHERE LOWER("posts"."title") = LOWER($1::text)`

	for _, query := range []string{"title:Hello~", "title:Hello~1"} {
		sql, args := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, query)))
		if sql != want {
			t.Fatalf("%s sql\n got: %s\nwant: %s", query, sql, want)
		}
		if len(args) != 1 || args[0] != "Hello" {
			t.Fatalf("%s args = %#v", query, args)
		}
	}
}

func TestEvaluateLuceneFuzzyDistance(t *testing.T) {
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title}}

	sql, args := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:hello~2")))
	want := `SELECT "posts"."title" FROM "posts" WHERE (word_similarity($1::text, LOWER("posts"."title")) >= $2::real OR LOWER("posts"."title") LIKE $3::text)`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 3 || args[1] != fuzzyThreshold/2 {
		t.Fatalf("args = %#v, want threshold %v", args, fuzzyThreshold/2)
	}
}

func TestEvaluateLuceneQuotedPhrase(t *testing.T) {
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title}}

	_, args := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, `title:"hello world"`)))
	if len(args) != 3 || args[0] != "hello world" || args[2] != "%hello world%" {
		t.Fatalf("phrase args = %#v", args)
	}
}

func TestEvaluateLuceneNumbersStayEqual(t *testing.T) {
	count := newField("count", withSqlType("integer"))
	posts := &Model{Table: "posts", Fields: []ModelField{count}}

	sql, args := mustSQL(t, posts.Select(count).Where(mustLucene(t, posts, "count:5")))
	want := `SELECT "posts"."count" FROM "posts" WHERE "posts"."count" = $1::integer`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != 5 {
		t.Fatalf("args = %#v", args)
	}
}

func TestEvaluateLuceneBinarySize(t *testing.T) {
	size := &Field[BinarySize]{Column: "size"}
	posts := &Model{Table: "posts", Fields: []ModelField{size}}

	sql, args := mustSQL(t, posts.Select(size).Where(mustLucene(t, posts, `size:"1.5 KiB"`)))
	want := `SELECT "posts"."size" FROM "posts" WHERE "posts"."size" = $1::bigint`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != BinarySize(1536) {
		t.Fatalf("args = %#v", args)
	}

	cases := []struct {
		query string
		want  any
	}{
		{"size:1024", BinarySize(1024)},
		{"size:-5", BinarySize(-5)},
		{`size:"2048"`, BinarySize(2048)},
		{`size:" 2048 "`, BinarySize(2048)},
		{`size:"1 KiB"`, BinarySize(1024)},
		{`size:"0.5 MiB"`, BinarySize(512 * 1024)},
		{`size:"1.5 GiB"`, BinarySize(3 << 29)},
		{`size:"2 TiB"`, BinarySize(2 << 40)},
		{`size:"1 PiB"`, BinarySize(1 << 50)},
		{`size:"1 EiB"`, BinarySize(1 << 60)},
		{`size:"-1 KiB"`, BinarySize(-1024)},
		{`size:"0.1 KiB"`, BinarySize(102)}, // 102.4 bytes, rounded to nearest
		{`size:"0.001 KiB"`, BinarySize(1)}, // 1.024 bytes, rounded to nearest
		{`size:"1.5KiB"`, BinarySize(1536)}, // unquoted form, no space
		{`size:"1 kib"`, BinarySize(1024)},  // case-insensitive unit matching
		{`size:"1 KIB"`, BinarySize(1024)},
		{`size:"2 mIb"`, BinarySize(2 << 20)},
		{`size:"1 B"`, BinarySize(1)},
		{`size:"512 b"`, BinarySize(512)},
		{`size:"512b"`, BinarySize(512)},
		{`size:"1.5 KB"`, BinarySize(1500)}, // SI decimal units (1000-based)
		{`size:"1 kb"`, BinarySize(1000)},
		{`size:"2.5 mb"`, BinarySize(2_500_000)},
		{`size:"1.5 GB"`, BinarySize(1_500_000_000)},
		{`size:"2 tb"`, BinarySize(2_000_000_000_000)},
		{`size:"1 PB"`, BinarySize(1_000_000_000_000_000)},
		{`size:"1 eb"`, BinarySize(1_000_000_000_000_000_000)},
		{`size:"-1.5kb"`, BinarySize(-1500)},
		{`size:"1e3 KiB"`, "1e3 KiB"}, // exponent is not a decimal
		{`size:"9 EiB"`, "9 EiB"},     // 9 EiB does not fit in int64
		{`size:"10 EB"`, "10 EB"},     // 10 EB does not fit in int64
		{`size:"1 XB"`, "1 XB"},       // unknown unit
		{`size:"1 k"`, "1 k"},         // single-letter prefix is not supported
		{`size:"abc"`, "abc"},         // not a size: left for the database
		{`size:1.5`, 1.5},             // a float is not a byte count
	}
	for _, tc := range cases {
		_, args := mustSQL(t, posts.Select(size).Where(mustLucene(t, posts, tc.query)))
		if len(args) != 1 || args[0] != tc.want {
			t.Fatalf("%s args = %#v, want %#v", tc.query, args, tc.want)
		}
	}

	sql, args = mustSQL(t, posts.Select(size).Where(mustLucene(t, posts, `size:>"1.5 KiB"`)))
	want = `SELECT "posts"."size" FROM "posts" WHERE "posts"."size" > $1::bigint`
	if sql != want {
		t.Fatalf("greater sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != BinarySize(1536) {
		t.Fatalf("greater args = %#v", args)
	}

	_, args = mustSQL(t, posts.Select(size).Where(mustLucene(t, posts, `size:["1 KiB" TO "2 MiB"]`)))
	if len(args) != 2 || args[0] != BinarySize(1024) || args[1] != BinarySize(2<<20) {
		t.Fatalf("range args = %#v", args)
	}

	_, args = mustSQL(t, posts.Select(size).Where(mustLucene(t, posts, `size:[1 TO 2]`)))
	if len(args) != 2 || args[0] != BinarySize(1) || args[1] != BinarySize(2) {
		t.Fatalf("int range args = %#v", args)
	}

	_, args = mustSQL(t, posts.Select(size).Where(mustLucene(t, posts, `size:(1 OR "2 KiB")`)))
	if len(args) != 2 || args[0] != BinarySize(1) || args[1] != BinarySize(2048) {
		t.Fatalf("in args = %#v", args)
	}
}

func TestEvaluateLuceneInList(t *testing.T) {
	title := newField("title")
	count := newField("count", withSqlType("integer"))
	posts := &Model{Table: "posts", Fields: []ModelField{title, count}}

	sql, args := mustSQL(t, posts.Select(count).Where(mustLucene(t, posts, "count:(1 OR 2)")))
	want := `SELECT "posts"."count" FROM "posts" WHERE "posts"."count" IN ($1::integer, $2::integer)`
	if sql != want {
		t.Fatalf("number IN sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 2 || args[0] != 1 || args[1] != 2 {
		t.Fatalf("number IN args = %#v", args)
	}

	_, args = mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:(a OR b)")))
	if len(args) != 6 || args[0] != "a" || args[3] != "b" {
		t.Fatalf("text IN args = %#v", args)
	}
}

func TestEvaluateLuceneJSONPath(t *testing.T) {
	labels := newField("labels", withSqlType("jsonb"))
	metadata := newField("metadata", withSqlType("jsonb"))
	posts := &Model{Table: "posts", Fields: []ModelField{labels, metadata}}

	sql, args := mustSQL(t, posts.Select(labels).Where(mustLucene(t, posts, "labels.category:fruit")))
	want := `SELECT "posts"."labels" FROM "posts" WHERE "posts"."labels" @? $1::jsonpath`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if strings.Contains(sql, "->>") || strings.Contains(sql, "->") {
		t.Fatalf("json sql uses an accessor: %s", sql)
	}
	if len(args) != 1 || args[0] != `$.category ? (@ like_regex "fruit" flag "i")` {
		t.Fatalf("args = %#v", args)
	}

	_, args = mustSQL(t, posts.Select(labels).Where(mustLucene(t, posts, "labels.category:fruit~")))
	if len(args) != 1 || args[0] != `$.category ? (@ like_regex "^fruit$" flag "i")` {
		t.Fatalf("exact args = %#v", args)
	}

	_, args = mustSQL(t, posts.Select(labels).Where(mustLucene(t, posts, "labels.category:fr*")))
	if len(args) != 1 || args[0] != `$.category ? (@ like_regex "^fr.*$" flag "i")` {
		t.Fatalf("wildcard args = %#v", args)
	}

	_, args = mustSQL(t, posts.Select(labels).Where(mustLucene(t, posts, "labels.category:fruit~2")))
	if len(args) != 1 || args[0] != `$.category ? (@ like_regex "fruit" flag "i")` {
		t.Fatalf("distance args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(metadata).Where(mustLucene(t, posts, "metadata.address.city:Boston")))
	want = `SELECT "posts"."metadata" FROM "posts" WHERE "posts"."metadata" @? $1::jsonpath`
	if sql != want {
		t.Fatalf("nested sql\n got: %s\nwant: %s", sql, want)
	}
	if strings.Contains(sql, "->>") {
		t.Fatalf("nested json sql uses ->>: %s", sql)
	}
	if len(args) != 1 || args[0] != `$.address.city ? (@ like_regex "Boston" flag "i")` {
		t.Fatalf("nested args = %#v", args)
	}

	_, args = mustSQL(t, posts.Select(labels).Where(mustLucene(t, posts, "labels.count:>5")))
	if len(args) != 1 || args[0] != `$.count ? (@ > 5)` {
		t.Fatalf("compare args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(labels).Where(mustLucene(t, posts, "labels.category:null")))
	want = `SELECT "posts"."labels" FROM "posts" WHERE NOT("posts"."labels" @? $1::jsonpath)`
	if sql != want {
		t.Fatalf("null sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "$.category" {
		t.Fatalf("null args = %#v", args)
	}
}

func TestEvaluateLuceneJSONArrayAndSchema(t *testing.T) {
	refs := &Field[[][2]string]{
		Column:     "references",
		Type:       "jsonb",
		JSONSchema: []string{"[any][0]", "[any][1]"},
	}
	meta := newField("meta", withSqlType("jsonb"))
	invoices := &Model{Table: "invoices", Fields: []ModelField{refs, meta}}

	cases := []struct {
		query string
		col   string
		want  string
	}{
		{`references[any][1]:"sdf"`, `"references"`, `$[*][1] ? (@ like_regex "sdf" flag "i")`},
		{`references[*][0]:"Reference"`, `"references"`, `$[*][0] ? (@ like_regex "Reference" flag "i")`},
		{`references[0][1]:"PO-123"`, `"references"`, `$[0][1] ? (@ like_regex "PO-123" flag "i")`},
		{`meta.items[any].name:widget`, `"meta"`, `$.items[*].name ? (@ like_regex "widget" flag "i")`},
		{`references:PO`, `"references"`, `$.** ? (@ like_regex "PO" flag "i")`},
		{`references:123`, `"references"`, `$.** ? (@ like_regex "123" flag "i")`},
		{`meta.count:[1 TO 10]`, `"meta"`, `$.count ? (@ >= 1 && @ <= 10)`},
	}
	for _, tc := range cases {
		sql, args := mustSQL(t, invoices.Select(refs).Where(mustLucene(t, invoices, tc.query)))
		wantSQL := `SELECT "invoices"."references" FROM "invoices" WHERE "invoices".` + tc.col + ` @? $1::jsonpath`
		if sql != wantSQL {
			t.Fatalf("%s: sql\n got: %s\nwant: %s", tc.query, sql, wantSQL)
		}
		if len(args) != 1 || args[0] != tc.want {
			t.Fatalf("%s: args = %#v, want %q", tc.query, args, tc.want)
		}
	}

	schema, err := invoices.LuceneSchema()
	if err != nil {
		t.Fatalf("LuceneSchema: %v", err)
	}
	for _, want := range []string{`"references"`, `"references[any][0]"`, `"references[any][1]"`} {
		if !strings.Contains(schema, want) {
			t.Fatalf("LuceneSchema missing %s in %s", want, schema)
		}
	}
}

func TestEvaluateLuceneManyToOne(t *testing.T) {
	userID := newField("id", required())
	userName := newField("name", required())
	users := &Model{Schema: "blog", Table: "users", Fields: []ModelField{userID, userName}}

	authorRel := ManyToOne{ConstraintName: "author", Remote: users, RemoteField: userID}
	title := newField("title")
	authorID := newField("author_id", withConstraints(authorRel))
	posts := &Model{Schema: "blog", Table: "posts", Fields: []ModelField{title, authorID}}

	sql, args := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "author.name:Ada")))
	want := `SELECT "blog"."posts"."title" FROM "blog"."posts" WHERE EXISTS (SELECT "blog"."users"."id" FROM "blog"."users" WHERE "blog"."posts"."author_id" = "blog"."users"."id" AND (word_similarity($1::text, LOWER("blog"."users"."name")) >= $2::real OR LOWER("blog"."users"."name") LIKE $3::text))`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 3 || args[0] != "ada" {
		t.Fatalf("args = %#v", args)
	}
}

func TestEvaluateLuceneManyToMany(t *testing.T) {
	tagID := newField("id", required())
	tagName := newField("name", required())
	tags := &Model{Schema: "blog", Table: "tags", Fields: []ModelField{tagID, tagName}}

	title := newField("title")
	throughPostID := newField("post_id", required())
	throughTagID := newField("tag_id", required())
	through := &Model{Schema: "blog", Table: "post_tags", Fields: []ModelField{throughPostID, throughTagID}}
	tagsRel := ManyToMany{
		ConstraintName: "tags",
		Through:        through,
		ThroughLocal:   throughPostID,
		ThroughRemote:  throughTagID,
		Remote:         tags,
		RemoteField:    tagID,
	}
	postID := newField("id", required(), withConstraints(tagsRel))
	posts := &Model{Schema: "blog", Table: "posts", Fields: []ModelField{postID, title}}

	sql, args := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "tags.name:go~")))
	want := `SELECT "blog"."posts"."title" FROM "blog"."posts" WHERE EXISTS (SELECT "blog"."post_tags"."post_id" FROM "blog"."post_tags" JOIN "blog"."tags" AS "tags" ON "blog"."post_tags"."tag_id" = "tags"."id" WHERE "blog"."posts"."id" = "blog"."post_tags"."post_id" AND LOWER("tags"."name") = LOWER($1::text))`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "go" {
		t.Fatalf("args = %#v", args)
	}
}

func TestEvaluateLuceneNestedRelationAndJSON(t *testing.T) {
	companyID := newField("id", required())
	companyName := newField("name", required())
	companies := &Model{Schema: "blog", Table: "companies", Fields: []ModelField{companyID, companyName}}

	userID := newField("id", required())
	userCompany := newField("company_id", withConstraints(ManyToOne{
		ConstraintName: "company",
		Remote:         companies,
		RemoteField:    companyID,
	}))
	meta := newField("meta", withSqlType("jsonb"))
	users := &Model{Schema: "blog", Table: "users", Fields: []ModelField{userID, userCompany, meta}}

	title := newField("title")
	authorID := newField("author_id", withConstraints(ManyToOne{
		ConstraintName: "author",
		Remote:         users,
		RemoteField:    userID,
	}))
	posts := &Model{Schema: "blog", Table: "posts", Fields: []ModelField{title, authorID}}

	sql, args := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "author.company.name:Acme")))
	want := `SELECT "blog"."posts"."title" FROM "blog"."posts" WHERE EXISTS (SELECT "blog"."users"."id" FROM "blog"."users" WHERE "blog"."posts"."author_id" = "blog"."users"."id" AND EXISTS (SELECT "blog"."companies"."id" FROM "blog"."companies" WHERE "blog"."users"."company_id" = "blog"."companies"."id" AND (word_similarity($1::text, LOWER("blog"."companies"."name")) >= $2::real OR LOWER("blog"."companies"."name") LIKE $3::text)))`
	if sql != want {
		t.Fatalf("nested sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 3 || args[0] != "acme" {
		t.Fatalf("nested args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "author.meta.city:Pune")))
	want = `SELECT "blog"."posts"."title" FROM "blog"."posts" WHERE EXISTS (SELECT "blog"."users"."id" FROM "blog"."users" WHERE "blog"."posts"."author_id" = "blog"."users"."id" AND "blog"."users"."meta" @? $1::jsonpath)`
	if sql != want {
		t.Fatalf("json sql\n got: %s\nwant: %s", sql, want)
	}
	if strings.Contains(sql, "->>") {
		t.Fatalf("related json sql uses ->>: %s", sql)
	}
	if len(args) != 1 || args[0] != `$.city ? (@ like_regex "Pune" flag "i")` {
		t.Fatalf("json args = %#v", args)
	}
}

func TestEvaluateLuceneBoolean(t *testing.T) {
	title := newField("title")
	body := newField("body")
	posts := &Model{Table: "posts", Fields: []ModelField{title, body}}

	sql, args := mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:hello AND body:world")))
	want := `SELECT "posts"."title" FROM "posts" WHERE ((word_similarity($1::text, LOWER("posts"."title")) >= $2::real OR LOWER("posts"."title") LIKE $3::text) AND (word_similarity($4::text, LOWER("posts"."body")) >= $5::real OR LOWER("posts"."body") LIKE $6::text))`
	if sql != want {
		t.Fatalf("and sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 6 || args[0] != "hello" || args[3] != "world" {
		t.Fatalf("and args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "title:hello~ OR title:bye*")))
	want = `SELECT "posts"."title" FROM "posts" WHERE (LOWER("posts"."title") = LOWER($1::text) OR LOWER("posts"."title") LIKE $2::text)`
	if sql != want {
		t.Fatalf("or sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 2 || args[0] != "hello" || args[1] != "bye%" {
		t.Fatalf("or args = %#v", args)
	}

	sql, args = mustSQL(t, posts.Select(title).Where(mustLucene(t, posts, "NOT title:secret~")))
	want = `SELECT "posts"."title" FROM "posts" WHERE NOT(LOWER("posts"."title") = LOWER($1::text))`
	if sql != want {
		t.Fatalf("not sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "secret" {
		t.Fatalf("not args = %#v", args)
	}
}

func TestEvaluateLuceneDefaultFieldExact(t *testing.T) {
	color := newField("color")
	posts := &Model{Table: "posts", Fields: []ModelField{color}, DefaultSearchField: "color"}

	sql, args := mustSQL(t, posts.Select().Where(mustLucene(t, posts, "red~")))
	want := `SELECT "posts"."color" FROM "posts" WHERE LOWER("posts"."color") = LOWER($1::text)`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "red" {
		t.Fatalf("args = %#v", args)
	}
}

func TestEvaluateLuceneErrors(t *testing.T) {
	title := newField("title")
	posts := &Model{Table: "posts", Fields: []ModelField{title}}

	_, err := posts.EvaluateLucene("missing:x")
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("err = %v, want ErrUnknownField", err)
	}

	posts.DefaultSearchField = "missing"
	_, err = posts.EvaluateLucene("hello")
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("default err = %v, want ErrUnknownField", err)
	}

	// A bare ~ on a term with no field has nowhere to go.
	posts.DefaultSearchField = ""
	_, err = posts.EvaluateLucene("hello~")
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("bare ~ err = %v, want ErrUnknownField", err)
	}

	// A wildcard cannot be exact or distance-scaled.
	_, err = posts.EvaluateLucene("title:hel*~")
	if err == nil {
		t.Fatal("wildcard with ~ accepted")
	}

	var nilModel *Model
	_, err = nilModel.EvaluateLucene("title:x")
	if !errors.Is(err, ErrNilModel) {
		t.Fatalf("nil err = %v, want ErrNilModel", err)
	}

	authorRel := ManyToOne{ConstraintName: "author", Remote: &Model{Table: "users"}, RemoteField: newField("id")}
	otherRel := ManyToOne{ConstraintName: "author", Remote: &Model{Table: "people"}, RemoteField: newField("id")}
	ambiguous := &Model{Table: "posts", Fields: []ModelField{
		newField("author_id", withConstraints(authorRel)),
		newField("editor_id", withConstraints(otherRel)),
	}}
	_, err = ambiguous.EvaluateLucene("author.name:Ada")
	if !errors.Is(err, ErrAmbiguousField) {
		t.Fatalf("ambiguous err = %v, want ErrAmbiguousField", err)
	}

	bare := &Model{Table: "posts", Fields: []ModelField{
		newField("author_id", withConstraints(authorRel)),
	}}
	_, err = bare.EvaluateLucene("author:Ada")
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("bare relation err = %v, want ErrUnknownField", err)
	}
}

func TestEvaluateLuceneSubstringSearchUsesILike(t *testing.T) {
	ifsc := &Field[string]{Column: "ifsc", SubstringSearch: true}
	name := newField("name")
	banks := &Model{Table: "banks", Fields: []ModelField{ifsc, name}}

	sql, args := mustSQL(t, banks.Select(ifsc).Where(mustLucene(t, banks, "ifsc:hdfc00")))
	want := `SELECT "banks"."ifsc" FROM "banks" WHERE "banks"."ifsc" ILIKE $1::text`
	if sql != want {
		t.Fatalf("sql\n got: %s\nwant: %s", sql, want)
	}
	if len(args) != 1 || args[0] != "%hdfc00%" {
		t.Fatalf("args = %#v", args)
	}

	sql, args = mustSQL(t, banks.Select(ifsc).Where(mustLucene(t, banks, "ifsc:HDFC*")))
	want = `SELECT "banks"."ifsc" FROM "banks" WHERE "banks"."ifsc" ILIKE $1::text`
	if sql != want || len(args) != 1 || args[0] != "hdfc%" {
		t.Fatalf("wildcard sql %s args %#v", sql, args)
	}

	// ~ stays exact, and other fields keep trigram matching.
	sql, _ = mustSQL(t, banks.Select(ifsc).Where(mustLucene(t, banks, "ifsc:HDFC0001234~")))
	if !strings.Contains(sql, `LOWER("banks"."ifsc") = LOWER(`) {
		t.Fatalf("exact sql: %s", sql)
	}
	sql, _ = mustSQL(t, banks.Select(ifsc).Where(mustLucene(t, banks, "name:hdfc")))
	if !strings.Contains(sql, "word_similarity") {
		t.Fatalf("other fields keep fuzzy matching: %s", sql)
	}
}

func TestEvaluateLuceneNumericTokensOnTextField(t *testing.T) {
	id := &Field[int64]{Column: "id"}
	pincode := &Field[string]{Column: "pincode", Required: true, SubstringSearch: true}
	pinCodes := &Model{Table: "pin_codes", DefaultSearchField: "pincode", Fields: []ModelField{id, pincode}}

	for _, tc := range []struct {
		query   string
		wantArg string
	}{
		{"1", "%1%"},
		{"504", "%504%"},
		{"504273", "%504273%"},
		{"00123", "%00123%"},
		{"pincode:1", "%1%"},
		{"pincode:504", "%504%"},
		{"pincode:504273", "%504273%"},
	} {
		sql, args := mustSQL(t, pinCodes.Select(id).Where(mustLucene(t, pinCodes, tc.query)))
		wantSQL := `SELECT "pin_codes"."id" FROM "pin_codes" WHERE "pin_codes"."pincode" ILIKE $1::text`
		if sql != wantSQL {
			t.Fatalf("query %q:\n got: %s\nwant: %s", tc.query, sql, wantSQL)
		}
		if len(args) != 1 || args[0] != tc.wantArg {
			t.Fatalf("query %q: args = %#v, want [%q]", tc.query, args, tc.wantArg)
		}
	}

	// IN list with unquoted numbers on a text column also matches as text.
	sql, args := mustSQL(t, pinCodes.Select(id).Where(mustLucene(t, pinCodes, "pincode:(504 OR 400053)")))
	if !strings.Contains(sql, `ILIKE $1::text`) || !strings.Contains(sql, `ILIKE $2::text`) || len(args) != 2 || args[0] != "%504%" || args[1] != "%400053%" {
		t.Fatalf("IN numeric text sql=%s args=%#v", sql, args)
	}

	// Ordering and range comparisons on text columns encode unquoted numbers as strings for pgx.
	sql, args = mustSQL(t, pinCodes.Select(id).Where(mustLucene(t, pinCodes, "pincode:>504")))
	if sql != `SELECT "pin_codes"."id" FROM "pin_codes" WHERE "pin_codes"."pincode" > $1::text` || len(args) != 1 || args[0] != "504" {
		t.Fatalf("gt numeric text sql=%s args=%#v", sql, args)
	}
	sql, args = mustSQL(t, pinCodes.Select(id).Where(mustLucene(t, pinCodes, "pincode:[500000 TO 599999]")))
	if sql != `SELECT "pin_codes"."id" FROM "pin_codes" WHERE ("pin_codes"."pincode" >= $1::text AND "pin_codes"."pincode" <= $2::text)` || len(args) != 2 || args[0] != "500000" || args[1] != "599999" {
		t.Fatalf("range numeric text sql=%s args=%#v", sql, args)
	}

	// Non-text columns keep typed comparisons.
	sql, args = mustSQL(t, pinCodes.Select(id).Where(mustLucene(t, pinCodes, "id:504")))
	if sql != `SELECT "pin_codes"."id" FROM "pin_codes" WHERE "pin_codes"."id" = $1::bigint` {
		t.Fatalf("int field sql = %s", sql)
	}
	if len(args) != 1 || args[0] != int64(504) && args[0] != 504 {
		t.Fatalf("int field args = %#v", args)
	}
}
