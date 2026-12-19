# `lariv.finance_invoices_log`

`lariv.finance_invoices_log` (`v0.0.1`, fingerprint `7daea665-0338-4ef4-97bd-8e06bd5807c3`) attaches audit-log viewing to `lariv.finance_invoices`. It registers a **Logs** sidebar link on invoice detail pages, mounts superuser-only audit-log viewer routes for all four invoice lifecycle kinds (`quotation`, `draft`, `posted`, `cancelled`), and installs a transactional transition hook that copies header audit logs when invoices change lifecycle state.

## Lifecycle & Dependencies

`lariv.finance_invoices_log` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.finance_invoices_log.register`, fingerprint `10ed6f60-f16a-477c-a793-eaf5f9cc86de`) with no `Provide`, `Run`, or teardown work (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph Deps["Plugin & Phase Dependencies"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        LG["lariv.logging<br/>(register)"]
        FA["lariv.finance_accounts<br/>(provide, register)"]
        FI["lariv.finance_invoices<br/>(provide, register)"]
    end

    subgraph Reg["Register Stage"]
        R["lariv.finance_invoices_log.register<br/>(Install)"]
    end

    subgraph Installed["Installed on core.App"]
        FR["3 HTML fragments<br/>(document, nav, body)"]
        RT["4 route specs<br/>(20 handlers)"]
        MI["finance_invoices.detail_menu_items.logs"]
        TH["finance_invoices.transition_hooks.<br/>finance_invoices_log"]
    end

    PG --> R
    HS --> R
    WC --> R
    US --> R
    LG --> R
    FA --> R
    FI --> R
    R --> FR
    R --> RT
    R --> MI
    R --> TH
```

Plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.logging` | `v0.0.1` | `3570ffac-3188-4d5e-98db-74b682d46e95` |
| `lariv.finance_accounts` | `v0.0.1` | `aead75db-d96a-4b23-aa6b-258a52e758b9` |
| `lariv.finance_invoices` | `v0.0.1` | `0c5955d2-1cdc-471b-a94a-8f8c704d72c6` |

`RegisterPhaseMeta` declares 12 phase dependencies: `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `logginglib.RegisterPhaseMeta`, `financeaccountslib.ProvidePhaseMeta`, `financeaccountslib.RegisterPhaseMeta`, `financeinvoiceslib.ProvidePhaseMeta`, and `financeinvoiceslib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `finance_invoices.detail_menu_items.logs` | `financeinvoices.DetailMenuItem` | Written (Register) | Adds the **Logs** link (`Order: 20`) to every invoice detail sidebar, routing by `DetailKind`. |
| `finance_invoices.transition_hooks.finance_invoices_log` | `financeinvoices.TransitionHook` | Written (Register) | Copies header-table audit log rows inside the transition transaction (`copyDocumentLogsTx`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 20 route handlers and registers 3 HTML fragments. |
| `route_keys.finance_invoices_log.*` | `string` | Written (Register), Read | Reverse-lookup keys recorded by `httplib.Mount`. |
| `route_keys.logging.detail` | `string` | Read (request time) | Builds links to `/dashboard/logs/{id}` (falls back to literal path if absent). |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Wraps every mounted route with session authentication. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Reads effective actor to enforce superuser-only access. |
| `db.pg` | `*pgxpool.Pool` | Read (request time) | Shared PostgreSQL pool for invoice number lookup, log queries, and user name resolution. |

`lariv.finance_invoices_log` owns no models, migrations, configuration keys, or service functions.

## Surface Area

### HTTP Routes (`routeOwner = "finance_invoices_log"`)

`installRoutes` mounts **4 route specs** (**20 total handlers**: each spec registers `GET`, `QUERY`, `GET _partial`, `QUERY _partial`, and `GET _nav`). Every handler is wrapped by `users.guards.auth` and `guardedHandler`, returning `401` when unauthenticated and `403` when `!actor.Superuser`.

| Route Name | Path | Kind | Guard |
| --- | --- | --- | --- |
| `quotation_logs` | `/dashboard/finance-invoices/quotations/{id}/logs` | `KindQuotation` | Auth + Superuser |
| `draft_logs` | `/dashboard/finance-invoices/i/{id}/logs` | `KindDraft` | Auth + Superuser |
| `posted_logs` | `/dashboard/finance-invoices/posted/{id}/logs` | `KindPosted` | Auth + Superuser |
| `cancelled_logs` | `/dashboard/finance-invoices/cancelled/{id}/logs` | `KindCancelled` | Auth + Superuser |

### Exported API (`plugins/finance_invoices_log/lib`)

- `GetPlugin() core.Plugin`
- `Install(app *core.App) error`
- `RegisterPhaseMeta` (`core.PhaseMeta`)
- `RegisterPhase` (`Begin`, `End`)

### Models & Migrations

None. Reads invoice numbers from `finance_invoices.{quotation,draft,posted,cancelled}_invoices` and reads/writes audit entries in `logging.log_tables` and `logging.logs`.

### Services & Transition Hook

- **No bus services** are published.
- **`copyDocumentLogsTx`** (unexported, registered as `finance_invoices.transition_hooks.finance_invoices_log`): runs inside the invoice transition transaction, upserts source and destination table records in `logging.log_tables`, and executes a single set-based `INSERT INTO logging.logs ... SELECT ... WHERE NOT EXISTS (...)` to copy header-table logs deduplicated by `(created_at, log_kind)`.

### PDF / Typst Templates

None.

### HTML Fragments (`plugins/finance_invoices_log/lib/fragments`)

Registers 3 named fragments:

- `FragDocument` (`"lariv.finance_invoices_log.document"`) — `Shell`
- `FragNav` (`"lariv.finance_invoices_log.nav"`) — `Nav`
- `FragBody` (`"lariv.finance_invoices_log.body"`) — `Body`

Exported templ components and helpers: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `LogListPage`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SortHeader`, `LogRow`, `LogListView`).

Table columns (`invoiceLogColumnSpecs`): `when` (Time), `table` (Table), `kind` (Action), `user` (User). Supports Lucene search (`lariv-codemirror-singleline`), sorting (`CreatedAt`, `TableName`, `LogKind`), column toggling, and pagination via `lariv.logging` and `lariv.web_components`.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := invlog.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.finance_invoices_log
version: v0.0.1
fingerprint: 7daea665-0338-4ef4-97bd-8e06bd5807c3
dependencies: 8
register: lariv.finance_invoices_log.register
```

### 2. Installing routes, fragments, sidebar item, and transition hook

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
frags := map[string]httplib.HTMLFrag{}
app.SetItem(&routes, "routes")
app.SetItem(&frags, "html_frags")
app.SetItem(&map[string]any{}, "finance_invoices", "detail_menu_items")
app.SetItem(&map[string]any{}, "finance_invoices", "transition_hooks")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
app.SetItem(func(context.Context) (int64, string, bool, bool) { return 0, "", false, false }, "users", "current_user")

err := invlog.Install(app)
item, hasItem := app.GetItem[financeinvoices.DetailMenuItem]("finance_invoices", "detail_menu_items", "logs")
hook, hasHook := app.GetItem[financeinvoices.TransitionHook]("finance_invoices", "transition_hooks", "finance_invoices_log")

fmt.Println("err:", err)
fmt.Println("routes:", len(routes))
fmt.Println("fragments:", len(frags))
fmt.Println("menu item:", hasItem, item.Title, item.Order, item.Href(app, financeinvoices.KindPosted, 42))
fmt.Println("transition hook:", hasHook, hook.ID)
```

Output:

```text
err: <nil>
routes: 20
fragments: 3
menu item: true Logs 20 /dashboard/finance-invoices/posted/42/logs
transition hook: true finance_invoices_log
```

### 3. Enforcing superuser-only access

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
app.SetItem(&routes, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&map[string]any{}, "finance_invoices", "detail_menu_items")
app.SetItem(&map[string]any{}, "finance_invoices", "transition_hooks")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
app.SetItem(func(context.Context) (int64, string, bool, bool) { return 7, "admin", false, true }, "users", "current_user")

_ = invlog.Install(app)
key, _ := httplib.Key(app, "finance_invoices_log", "posted_logs")
rt, _ := routes[key](app)
req := httptest.NewRequest(http.MethodGet, "/dashboard/finance-invoices/posted/1/logs", nil)
rec := httptest.NewRecorder()
rt.Handler.ServeHTTP(rec, req)

fmt.Println("status:", rec.Code)
```

Output:

```text
status: 403
```

## Key Design Decisions

- **Superuser-only access (no role allowlist)**: Unlike `lariv.finance_invoices`, this plugin does not register a `users.allowlists` key. `guardedHandler` checks `actor.Superuser` directly after `users.guards.auth`, returning `401` when unauthenticated and `403` for non-superusers.
- **Set-based header log propagation**: `copyDocumentLogsTx` runs inside `finance_invoices`'s database transaction and copies header logs in a single `INSERT INTO logging.logs ... SELECT ... WHERE NOT EXISTS (...)` query (deduplicated by `created_at` and `log_kind`), avoiding per-row round-trips. Line-table audit logs are **not** copied on transition.
- **Line-table scope quirk in `logsPage`**: The `pgdb` filter ORs `(table_name = headerTable AND row_id = id)` with `table_name = lineTable` without restricting the line-table branch to `row_id` or the requested invoice ID. Documented as-is without changing runtime behavior.
- **Chrome reuse from `lariv.finance_invoices`**: `logsPage` calls `financeinvoices.InvoiceLogChrome` so the audit-log page displays the exact same document sidebar (with **Logs** highlighted), accounting menu, and breadcrumb trail as the invoice detail page.
- **Conditional user-name lookup**: `logging.LookupUserNames` is skipped when the `user` column is disabled in `colEnabled`; lookup failures log a warning and fall back to numeric user IDs rather than failing the page.
- **Log-kind badge styling**: `logKindColor` colors `create` (`#16a34a`), `update` (`#2563eb`), and `delete` (`#dc2626`) badges using `color-mix(in srgb, ...)` in inline styles.
