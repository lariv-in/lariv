# `lariv.pgdb`

`lariv.pgdb` (`v0.0.1`, fingerprint `cd31135f-df64-4153-bdba-e6b7046de967`) manages the shared PostgreSQL `*pgxpool.Pool`, exposes a typed SQL query builder with relation joins and expression predicates, compiles Lucene search queries into PostgreSQL predicates (including `pg_trgm`, JSONPath, relation `EXISTS`, and Go-evaluated computed fields), and provides domain types (`BinarySize`, `PhoneNumber`).

## Lifecycle & Dependencies

Depends on **`lariv.config`** (`v0.0.1`, fingerprint `8f8349e5-1d0e-4265-86b9-1ae4db49919d`).

```mermaid
flowchart LR
    subgraph Provide
        P1["lariv.pgdb.provide<br/>(init pgdb.prepare_conn map)"]
        C1["lariv.config.provide"]
    end

    subgraph Register
        R1["lariv.pgdb.register_config<br/>(set config.pgdb = &PgDBConfig{})"]
    end

    subgraph Run
        C2["lariv.config.parse<br/>(decode [pgdb] TOML)"]
        N1["lariv.pgdb.init_db<br/>(validate country, build pool + hooks,<br/>CREATE COLLATION natural_sort,<br/>publish db.pg)"]
    end

    subgraph Teardown["End (LIFO)"]
        E1["init_db.End<br/>(pop & close db.pg)"]
        E2["provide.End<br/>(delete pgdb namespace)"]
    end

    C1 --> R1
    P1 --> N1
    R1 --> N1
    C2 --> N1
    N1 --> E1 --> E2
```

Phase metadata exported from `plugins/pgdb/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePgDBPhaseMeta` | `lariv.pgdb.provide` | Provide | `ce06de02-b6cf-4d83-97bf-35162220ebff` |
| `RegisterPgDBConfigPhaseMeta` | `lariv.pgdb.register_config` | Register | `b6660380-7090-46a7-92ea-312b24858152` |
| `InitialiseDatabaseConnectionMeta` | `lariv.pgdb.init_db` | Run | `bb737b2d-ad94-4ba2-b37d-d2aecc6788c9` |

## Bus Keys

| Key Path | Go Type | Access | Stage |
| --- | --- | --- | --- |
| `pgdb.prepare_conn` (`BusNamespace`, `PrepareConnKey`) | `*map[string]any` (entries: `PrepareConnHook`) | Written (init), Read (sorted by key), Deleted | Provide `Begin` creates; other plugins register before Run; `init_db` reads once; Provide `End` deletes `pgdb` |
| `config.pgdb` | `*PgDBConfig` | Written, Read | Register `Begin` stores zero value; `lariv.config.parse` populates; `init_db` reads & normalizes `DefaultCountry` |
| `db.pg` | `*pgxpool.Pool` | Written, Popped | `init_db` `Begin` publishes; `init_db` `End` pops & closes |

## Surface Area

### Configuration (`[pgdb]`)

| Field | TOML Key | Notes |
| --- | --- | --- |
| `PgDBConfig.DSN` | `DSN` (default TOML match) | Passed directly to `pgxpool.ParseConfig`. |
| `PgDBConfig.DefaultCountry` | `defaultCountry` | **Required.** Validated with `phonenumbers.GetCountryCodeForRegion`; trimmed, uppercased, written back, and passed to `SetDefaultPhoneCountry`. |

### Lifecycle & Pool Hooks

- `GetPlugin() core.Plugin` (also exported from `plugins/pgdb/main.go` for dynamic `.so` loading).
- `ProvidePgDBPhase`, `RegisterPgDBConfigPhase`, `InitialiseDatabaseConnection`.
- `PrepareConnHook` (`= func(context.Context, *pgx.Conn) (bool, error)`), `RegisterPrepareConn(app, key, fn)`, `PrepareConnHooks(app)`.

### Models, Fields & Relations

- `Model` (`Table`, `Schema`, `Fields`, `DefaultSearchField`, `LuceneExclude`) with `Title()`, `Field(name)`, `SearchField()`, `WithExtraFields(...)`, `TableIdent()`, `TextColumns()`, `PlainTextMatch(alias, n)`, `LuceneSchema()`, `TrigramIndexSQL(...)`.
- `ModelField`, `Field[T]` (typed column with `Computed`/`Compute`/`ComputeNeeds`, `Expression`, `SubstringSearch`, `JSONSchema`, `DefaultCountry`), `Row`, `FieldValues`, `SqlType`, `DBTX`.
- `Field[T]` helpers: `Value`, `WithDefault`, `WithConstraints`, `Eq`, `NotEq`, `Gt`, `Gte`, `Lt`, `Lte`, `In`, `Like`, `ILike`, `IsNull`, `IsNotNull`.
- Relations (`Constraint`, `Cardinality`, `Link`, `Relation`): `ManyToOne`, `OneToOne`, `OneToMany`, `ManyToMany`.

### Query Builder & Expressions

- Entry points on `*Model`: `Select(cols...)`, `Insert(values...)`, `Update(values...)`, `Delete()`.
- `*Query`: `Where`, `OrderBy`, `Limit`, `Offset`, `Returning`, `AllowAll`, `Join`, `SQL`, `Query`, `QueryRow`, `Exec`.
- `*Joined`: `Col`, `Eq`, `Query`, `Select`, `Where`, `OrderBy`, `Limit`, `Offset`, `Join`, `SQL`.
- Expressions (`Expr`, `ColumnRef`, `Direction` `Asc`/`Desc`): `Col`, `Arg`, `Op`, `Func`, `Cast`, `Eq`, `NotEq`, `Gt`, `Gte`, `Lt`, `Lte`, `In`, `Like`, `ILike`, `IsNull`, `IsNotNull`, `And`, `Or`, `Not`, `Exists`.
- Sentinel errors: `ErrUnknownField`, `ErrAmbiguousField`, `ErrDuplicateField`, `ErrUnknownRelation`, `ErrRepeatedAlias`, `ErrJoinOnWrite`, `ErrMissingRequired`, `ErrEmptyUpdate`, `ErrMissingWhere`, `ErrEmptyIn`, `ErrFieldNotOnJoined`, `ErrNilModel`, `ErrUnknownSqlType`, `ErrInvalidOp`, `ErrInvalidFunc`, `ErrNotSelect`, `ErrComputedField`, `ErrExpressionField`, `ErrExpressionJoin`, `ErrUnknownLuceneExclude`, `ErrComputedQuery`, `ErrComputedEval`, `ErrUnsupportedComputed`.

### Lucene & Plain-Text Search

- `(*Model).EvaluateLucene(query)` and `(*Model).EvaluateLuceneQuery(ctx, q, query)`.
- `(*Model).LuceneSchema()` and `LuceneSchemaJSON(m)`.
- `(*Model).TrigramIndexSQL(fields...)` — emits `CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public` and `CREATE INDEX ... USING gin (LOWER(col) public.gin_trgm_ops)`.
- `IsLuceneQuery(query)`, `LuceneIDSubquery(ctx, q, m, query)` (returns `SearchError` on bad query), `ShiftPlaceholders(sql, offset)`, `LikePattern(query)`, `(*Model).TextColumns()`, `(*Model).PlainTextMatch(alias, n)`.

### Domain Types

- `BinarySize` (`int64`, PostgreSQL `bigint`): IEC formatting in `String()` (`KiB`, `MiB`, ...), accepts IEC (`KiB`..`EiB`) and SI (`KB`..`EB`) literals in Lucene comparisons.
- `PhoneNumber` (`string`, PostgreSQL `text`): E.164 normalization via `nyaruka/phonenumbers`, `ParsePhoneNumber`, `SetDefaultPhoneCountry`, `DefaultPhoneCountry`.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. `Select` with `ManyToOne` join

```go
q := users.Select(userID, userEmail)
q.Join(userOrgID, orgRel).
	Select(orgName).
	Where(userEmail.ILike("%@example.com")).
	OrderBy(userEmail, pgdblib.Asc).
	Limit(25)

sql, args, err := q.SQL()
```

Output:

```text
<nil>
SELECT "users"."id", "users"."email", "org"."name" FROM "users" JOIN "orgs" AS "org" ON "users"."org_id" = "org"."id" WHERE "users"."email" ILIKE $1::text ORDER BY "users"."email" ASC LIMIT $2
[%@example.com 25]
```

### 2. `Insert` with `PhoneNumber` normalization and `RETURNING`

```go
prev := pgdblib.DefaultPhoneCountry()
pgdblib.SetDefaultPhoneCountry("US")
defer pgdblib.SetDefaultPhoneCountry(prev)

sql, args, err := contacts.Insert(
	name.Value("Ada Lovelace"),
	phone.Value("(415) 555-2671"),
).Returning(id).SQL()
```

Output:

```text
<nil>
INSERT INTO "contacts" ("name", "phone") VALUES ($1::text, $2::text) RETURNING "contacts"."id"
[Ada Lovelace +14155552671]
```

### 3. `EvaluateLucene` with exact text, `BinarySize`, and JSON array path

```go
pred, err := docs.EvaluateLucene(`title:report~ AND size:>="2 KiB" AND meta.tags[any]:"q1"`)
sql, args, err := docs.Select(id).Where(pred).SQL()
```

Output:

```text
<nil>
SELECT "docs"."id" FROM "docs" WHERE ((LOWER("docs"."title") = LOWER($1::text) AND "docs"."size" >= $2::bigint) AND "docs"."meta" @? $3::jsonpath)
[report 2 KiB $.tags[*] ? (@ like_regex "q1" flag "i")]
```

### 4. Generating `pg_trgm` GIN index DDL

```go
stmts, err := docs.TrigramIndexSQL(title, notes)
```

Output:

```text
<nil>
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public
CREATE INDEX IF NOT EXISTS "docs_title_trgm" ON "public"."docs" USING gin (LOWER("title") public.gin_trgm_ops)
CREATE INDEX IF NOT EXISTS "docs_notes_trgm" ON "public"."docs" USING gin (LOWER("notes") public.gin_trgm_ops)
```

### 5. Registering `PrepareConn` hooks

```go
app := &core.App{}
_ = pgdblib.RegisterPrepareConn(app, "20_second", func(context.Context, *pgx.Conn) (bool, error) {
	return true, nil
})
_ = pgdblib.RegisterPrepareConn(app, "10_first", func(context.Context, *pgx.Conn) (bool, error) {
	return true, nil
})

hooks, err := pgdblib.PrepareConnHooks(app)
fmt.Println("count:", len(hooks), "err:", err)
```

Output:

```text
count: 2 err: <nil>
```

## Key Design Decisions

- **Pointer identity for fields**: `Model.containsField` compares `ModelField` values via `slices.Contains`, so callers must reuse the exact `*Field[T]` pointers stored in `Model.Fields`.
- **Single-read `PrepareConn` hooks**: `InitialiseDatabaseConnection.Begin` snapshots `PrepareConnHooks(app)` sorted by key when constructing the `pgxpool.Pool`. Hooks registered after `init_db` starts have no effect; returning `false` or an error stops remaining hooks and tells `pgxpool` to discard the connection.
- **Global collation and country setup at startup**: `init_db` sets the process-wide default phone country via `SetDefaultPhoneCountry` and executes `CREATE COLLATION IF NOT EXISTS public.natural_sort (provider = icu, locale = 'en-u-kn-true')`, closing the pool immediately if collation creation fails.
- **Strict teardown ownership**: `init_db.End` pops `("db", "pg")` and returns an error if another plugin already removed it. `provide.End` deletes the entire `pgdb` namespace key from `*app`.
- **Deferred query errors & write guards**: Builder errors (nil model, invalid `Join`, `Joined.Col` mismatch) are recorded on `Query.err` and surfaced at `SQL()`/`Query()`/`QueryRow()`/`Exec()`. `UPDATE` and `DELETE` fail with `ErrMissingWhere` unless `Where` or `AllowAll()` is called.
- **Computed vs. Expression fields**: `Computed` fields have no column, are omitted from default `SELECT`, reject SQL references with `ErrComputedField`, and are only searchable in Lucene via `EvaluateLuceneQuery` on their owning model (with `Compute` defined; never through relation paths). `Expression` fields substitute trusted SQL in reads, are rejected on writes (`ErrExpressionField`), and cannot be used through joins (`ErrExpressionJoin`).
- **Custom Lucene compilation**: `go-lucene`'s built-in Postgres driver is intentionally bypassed so JSON paths compile to `@?` `jsonpath`, bracketed array segments (`[any]`, `[0]`) are normalized before parsing, and placeholders integrate with the query builder's `$1..$N` sequence.
- **Phone validation split**: `PhoneNumber.Value()` normalizes with the global `DefaultPhoneCountry()`, while `validateAndNormalize` runs during `Insert`/`Update` to honor `Field.DefaultCountry`, enforce `Field.Required` on empty/nil values, and accept plain `string` or `*PhoneNumber` inputs.
- **Strict `LuceneExclude` validation**: Every name in `Model.LuceneExclude` must match an existing field on the model; typos fail with `ErrUnknownLuceneExclude` instead of silently leaving a column searchable.
- **`ShiftPlaceholders` is lexical-naive**: It shifts every `$` followed by ASCII digits without skipping SQL string literals or comments.
