package lib_test

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func ExampleModel_Select() {
	orgID := &pgdblib.Field[int64]{Column: "id", Required: true}
	orgName := &pgdblib.Field[string]{Column: "name", Required: true}
	orgs := &pgdblib.Model{
		Table:  "orgs",
		Fields: []pgdblib.ModelField{orgID, orgName},
	}

	orgRel := pgdblib.ManyToOne{
		ConstraintName: "org",
		Remote:         orgs,
		RemoteField:    orgID,
	}

	userID := &pgdblib.Field[int64]{Column: "id", Required: true}
	userEmail := &pgdblib.Field[string]{Column: "email", Required: true}
	userOrgID := &pgdblib.Field[int64]{
		Column:         "org_id",
		Required:       true,
		ConstraintList: []pgdblib.Constraint{orgRel},
	}
	users := &pgdblib.Model{
		Table:  "users",
		Fields: []pgdblib.ModelField{userID, userEmail, userOrgID},
	}

	q := users.Select(userID, userEmail)
	q.Join(userOrgID, orgRel).
		Select(orgName).
		Where(userEmail.ILike("%@example.com")).
		OrderBy(userEmail, pgdblib.Asc).
		Limit(25)

	sql, args, err := q.SQL()
	fmt.Println(err)
	fmt.Println(sql)
	fmt.Println(args)

	// Output:
	// <nil>
	// SELECT "users"."id", "users"."email", "org"."name" FROM "users" JOIN "orgs" AS "org" ON "users"."org_id" = "org"."id" WHERE "users"."email" ILIKE $1::text ORDER BY "users"."email" ASC LIMIT $2
	// [%@example.com 25]
}

func ExampleModel_Insert() {
	prev := pgdblib.DefaultPhoneCountry()
	pgdblib.SetDefaultPhoneCountry("US")
	defer pgdblib.SetDefaultPhoneCountry(prev)

	id := &pgdblib.Field[int64]{Column: "id", Required: true, HasDef: true}
	name := &pgdblib.Field[string]{Column: "name", Required: true}
	phone := &pgdblib.Field[pgdblib.PhoneNumber]{Column: "phone", Required: true}
	contacts := &pgdblib.Model{
		Table:  "contacts",
		Fields: []pgdblib.ModelField{id, name, phone},
	}

	sql, args, err := contacts.Insert(
		name.Value("Ada Lovelace"),
		phone.Value("(415) 555-2671"),
	).Returning(id).SQL()

	fmt.Println(err)
	fmt.Println(sql)
	fmt.Println(args)

	// Output:
	// <nil>
	// INSERT INTO "contacts" ("name", "phone") VALUES ($1::text, $2::text) RETURNING "contacts"."id"
	// [Ada Lovelace +14155552671]
}

func ExampleModel_EvaluateLucene() {
	id := &pgdblib.Field[int64]{Column: "id"}
	title := &pgdblib.Field[string]{Column: "title"}
	size := &pgdblib.Field[pgdblib.BinarySize]{Column: "size"}
	meta := &pgdblib.Field[string]{Column: "meta", Type: "jsonb"}
	docs := &pgdblib.Model{
		Table:              "docs",
		DefaultSearchField: "title",
		Fields:             []pgdblib.ModelField{id, title, size, meta},
	}

	pred, err := docs.EvaluateLucene(`title:report~ AND size:>="2 KiB" AND meta.tags[any]:"q1"`)
	if err != nil {
		fmt.Println("err:", err)
		return
	}
	sql, args, err := docs.Select(id).Where(pred).SQL()
	fmt.Println(err)
	fmt.Println(sql)
	fmt.Println(args)

	// Output:
	// <nil>
	// SELECT "docs"."id" FROM "docs" WHERE ((LOWER("docs"."title") = LOWER($1::text) AND "docs"."size" >= $2::bigint) AND "docs"."meta" @? $3::jsonpath)
	// [report 2 KiB $.tags[*] ? (@ like_regex "q1" flag "i")]
}

func ExampleModel_TrigramIndexSQL() {
	title := &pgdblib.Field[string]{Column: "title"}
	notes := &pgdblib.Field[string]{Column: "notes"}
	docs := &pgdblib.Model{
		Table:  "docs",
		Schema: "public",
		Fields: []pgdblib.ModelField{title, notes},
	}

	stmts, err := docs.TrigramIndexSQL(title, notes)
	fmt.Println(err)
	for _, stmt := range stmts {
		fmt.Println(stmt)
	}

	// Output:
	// <nil>
	// CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public
	// CREATE INDEX IF NOT EXISTS "docs_title_trgm" ON "public"."docs" USING gin (LOWER("title") public.gin_trgm_ops)
	// CREATE INDEX IF NOT EXISTS "docs_notes_trgm" ON "public"."docs" USING gin (LOWER("notes") public.gin_trgm_ops)
}

func ExampleRegisterPrepareConn() {
	app := &core.App{}
	_ = pgdblib.RegisterPrepareConn(app, "20_second", func(context.Context, *pgx.Conn) (bool, error) {
		return true, nil
	})
	_ = pgdblib.RegisterPrepareConn(app, "10_first", func(context.Context, *pgx.Conn) (bool, error) {
		return true, nil
	})

	hooks, err := pgdblib.PrepareConnHooks(app)
	fmt.Println("count:", len(hooks), "err:", err)

	// Output:
	// count: 2 err: <nil>
}
