# `lariv.logging`

`lariv.logging` (`v0.0.1`, fingerprint `3570ffac-3188-4d5e-98db-74b682d46e95`) records PostgreSQL row-level audit trails (`Create`, `Update`, `Delete`) using automatic triggers and serves a role-gated audit log browser with Lucene search, column selection, pagination, and JSON diffs.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    PG["lariv.pgdb<br/>(provide_pgdb, register_pgdb_config)"]
    MG["lariv.migration<br/>(provide_migration)"]
    HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
    WC["lariv.web_components<br/>(provide_web_components, register_routes)"]
    US["lariv.users<br/>(lariv.users.register)"]
    DB["lariv.dashboard<br/>(provide, register)"]
    CM["lariv.codemirror<br/>(provide, register)"]
    JD["lariv.jsondiff<br/>(provide)"]
    HT["lariv.html_template"]

    R["Register: lariv.logging.register<br/>(Install)"]

    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    DB --> R
    CM --> R
    JD --> R
    HT -.->|"plugin dep"| R

    R --> I1["SetAllowedRoles([RoleAdmin]) + register models"]
    I1 --> I2["Register pgdb.prepare_conn hook (app.user_id)"]
    I2 --> I3["Register migrations v1/v2 + AfterMigrate trigger hook"]
    I3 --> I4["Mount routes, dashboard tile, and HTML fragments"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.pgdb` (`cd31135f-df64-4153-bdba-e6b7046de967`), `lariv.migration` (`4cbeb23e-f98f-4e8c-9452-d5fdb8062881`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`), `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`), `lariv.users` (`7edd2810-b778-4441-84b1-d25c3b25ea47`), `lariv.dashboard` (`cd33d91e-9170-4796-9cd0-7f71a9b6dd3e`), `lariv.codemirror` (`d6047760-0819-4294-b095-78bca2edfd61`), `lariv.jsondiff` (`04dd6b41-1caa-48c6-b259-00931fdf5c0b`).
- **Phase dependencies** (`lariv.logging.register`): `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `larivjsondifflib.ProvideJsonDiffPhaseMeta`.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `logging.allowed_roles` | `[]string` | Register (write) / Request-time read | Roles permitted to view `/dashboard/logs` (default `[users.RoleAdmin]`; superusers always allowed) |
| `models.logging.log` | `*pgdb.Model` | Register (write) | Column catalog for `logging.logs` (includes `table` and optional `user` relations) |
| `models.logging.log_table` | `*pgdb.Model` | Register (write) | Column catalog for `logging.log_tables` |
| `pgdb.prepare_conn.logging` | `pgdb.PrepareConnHook` | Register (write) | Stamps session-wide `app.user_id` on every acquired Postgres connection |
| `migrations` | `*migration.Registry` | Register (write via `Add("logging", ...)`) | Registers `create_logs` (v1) and `compact_logs` (v2) |
| `migration.after.logging` | `migration.AfterHook` | Register (write via `AddAfter`) | Runs `AfterMigrate` to install trigger functions and attach `logging_audit` |
| `dashboard.apps.lariv.logging` | `dashboard.AppTile` | Register (write) | Logs launchpad tile (`RoleAdmin`, icon `"file-description"`) |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Register (write via `Mount`) | Mounts `/dashboard/logs`, `/dashboard/logs/{id}`, plus `/partials/...` and `/nav/...` |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Register (write via `Register`) | Registers `lariv.logging.document`, `lariv.logging.nav`, `lariv.logging.body` |
| `db.pg` | `*pgxpool.Pool` | Request-time read | Executes log queries and user name lookups |
| `models.lariv.user` | `*pgdb.Model` | Register (optional read) | Links `user_id` to `users.users.id` for `user.*` Lucene queries |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Route-resolution read | Authentication guard wrapping all logging routes |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Request/conn read | Resolves `(userID, role, superuser, ok)` for access checks and `app.user_id` |

## Surface Area

### HTTP Routes (owner: `"logging"`)

All routes are wrapped in `users.guards.auth` and `requireLogsAccess` (HTTP 403 for non-superusers outside `logging.allowed_roles`). Each route auto-mounts `/partials/...` (for `GET`/`QUERY`) and `/nav/...` (for `GET`).

| Route Name | Method & Path | Behavior |
| --- | --- | --- |
| `list` | `GET /dashboard/logs` | Paginated, sortable, column-filtered audit log table with Lucene search |
| `list_query` | `QUERY /dashboard/logs` | Same handler as `list`, reading `application/x-www-form-urlencoded` or `multipart/form-data` bodies (10 MiB cap) with URL query fallback |
| `detail` | `GET /dashboard/logs/{id}` | Entry metadata, `<lariv-json-diff>` view via `LogDescriptionSides`, and pretty-printed JSONB payload |

### HTML Fragments & Views (`plugins/logging/lib/fragments`)

- `FragDocument` (`lariv.logging.document`) — full document shell with topbar, sidebar, breadcrumbs, and main content.
- `FragNav` (`lariv.logging.nav`) — sidebar layout partial carrying `data-lariv-title`.
- `FragBody` (`lariv.logging.body`) — main body partial for `QUERY` and `/partials/...` swaps.
- View models & helpers: `Page`, `Crumb`, `MenuEntry`, `SidebarSection`, `SidebarView`, `SortHeader`, `LogRow`, `DetailView`, `ListView`, `WithPage`, `PageFrom`, `Child`, `Fail`.
- Templ components: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ErrorPage`, `ListPage`, `DetailPage`.

### Database Schema & Trigger (`lib/migrate.go`)

- **Migrations** (schema `logging`):
  - v1 `create_logs`: enables `pg_trgm` in `public`, creates initial `logs` table, GIN/trigram indexes, `logging.logging_audit_row()`, and `logging.logging_install_triggers()`.
  - v2 `compact_logs` (one-way, `Down: nil`): creates `logging.log_tables` (`id smallserial`, unique `(schema_name, table_name)`), creates enum `logging.log_kind` (`Create`, `Update`, `Delete`), compacts v1 `{"before","after"}` updates into `{"field":{"from","to"}}` diffs (dropping empty updates), recreates `logs` with `table_id smallint` FK, and builds `(table_id, row_id)`, BRIN(`created_at`), `user_id`, and `company_id` indexes.
- **Trigger attachment** (`AfterMigrate` / `logging.logging_install_triggers()`): attaches `AFTER INSERT OR UPDATE OR DELETE` trigger `logging_audit` to every base table (`relkind = 'r'`) outside system schemas (`pg_catalog`, `information_schema`, `pg_toast`, `pg_temp_%`, `pg_toast_temp_%`), excluding `schema_migrations` and `logging.{logs,log_tables,logs_new}`, whose primary key is a single `bigint` column.
- **Trigger behavior** (`logging.logging_audit_row()`): `SECURITY DEFINER` with `SET search_path = logging, pg_temp`. Skips when `app.audit_disabled = 'true'`. Reads `app.user_id` and `app.company_id` via `current_setting(..., true)` (falling back to `NULL` if empty/invalid). Suppresses no-op updates (`OLD IS NOT DISTINCT FROM NEW` or empty diff).

### Exported Go API (`plugins/logging/lib`)

- **Models & query**: `LogKind` (`KindCreate`, `KindUpdate`, `KindDelete`), `Log`, `Model`, `LogTableModel`, `ListFilter`, `ListResult`, `LoadLogs`, `GetLog`, `LookupUserNames`, `NormalizeSort`, `ValidationError`, `ErrNotFound`.
- **Diff & access**: `LogDescriptionSides`, `SetAllowedRoles`.
- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`, `AfterMigrate`.

## Examples

Focused snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Configuring allowed roles safely

```go
app := &core.App{}
roles := []string{"auditor", "admin"}
logginglib.SetAllowedRoles(app, roles)
roles[0] = "mutated" // SetAllowedRoles clones the slice

stored, _ := app.GetItem[[]string]("logging", "allowed_roles")
fmt.Println("allowed:", stored)
```

Output:

```text
allowed: [auditor admin]
```

### 2. Converting stored payloads to diff sides

```go
left, right := logginglib.LogDescriptionSides(string(logginglib.KindCreate), json.RawMessage(`{"name":"Ada"}`))
fmt.Printf("create: %s -> %s\n", left, right)

left, right = logginglib.LogDescriptionSides(string(logginglib.KindUpdate), json.RawMessage(`{"name":{"from":"Ada","to":"Grace"}}`))
fmt.Printf("update v2: %s -> %s\n", left, right)

left, right = logginglib.LogDescriptionSides(string(logginglib.KindUpdate), json.RawMessage(`{"before":{"name":"Ada"},"after":{"name":"Grace"}}`))
fmt.Printf("update v1: %s -> %s\n", left, right)

left, right = logginglib.LogDescriptionSides(string(logginglib.KindDelete), json.RawMessage(`{"name":"Grace"}`))
fmt.Printf("delete: %s -> %s\n", left, right)

_, escaped := logginglib.LogDescriptionSides(string(logginglib.KindCreate), json.RawMessage(`{"note":"</script>"}`))
fmt.Printf("escaped: %s\n", escaped)
```

Output:

```text
create: null -> {"name":"Ada"}
update v2: {"name":"Ada"} -> {"name":"Grace"}
update v1: {"name":"Ada"} -> {"name":"Grace"}
delete: {"name":"Grace"} -> null
escaped: {"note":"\u003c/script\u003e"}
```

### 3. Canonicalizing sort parameters

```go
for _, raw := range []string{"", "SchemaName", "TableName DESC", "LogKind", "unknown"} {
	fmt.Printf("%q -> %q\n", raw, logginglib.NormalizeSort(raw))
}
```

Output:

```text
"" -> "CreatedAt DESC"
"SchemaName" -> "SchemaName ASC"
"TableName DESC" -> "TableName DESC"
"LogKind" -> "LogKind ASC"
"unknown" -> "CreatedAt DESC"
```

## Key Design Decisions

- **Compact v2 storage with v1 read compatibility**: `compact_logs` stores only changed columns as `{"field":{"from","to"}}`, normalizes schema/table pairs into `logging.log_tables`, uses an enum for `log_kind`, and switches `created_at` to a BRIN index. `LogDescriptionSides` still reads legacy v1 `{"before","after"}` snapshots, requiring at least one value that is not a `{"from","to"}` object so tables with columns named `before` or `after` are not misclassified.
- **Session-scoped `app.user_id` reset**: `prepareConn` calls `set_config('app.user_id', $1, false)` on every acquired connection and clears it to `""` when unauthenticated, preventing pooled connections from attributing mutations to a previous request's user.
- **Audit trigger opt-out & safety**: Setting `app.audit_disabled = 'true'` bypasses logging inside `logging_audit_row()`. Only single-column `bigint` primary key base tables are instrumented, avoiding composite-key and non-integer PK errors.
- **Lazy joins & lookups**: `LoadLogs` joins `logging.log_tables` only when `schema`, `table`, or a sort on either is requested, clamps `PageSize` to `[1, 200]` (default 50), breaks ties by `id DESC`, and skips `LookupUserNames` when the `user` column is hidden.
- **Correlated expressions for Lucene**: `schema_name` and `table_name` fields on `models.logging.log` define correlated subquery expressions so Lucene predicates can filter by schema/table without pre-joining.
