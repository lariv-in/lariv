# `lariv.finance_creditnotes`

`lariv.finance_creditnotes` (`v0.0.1`, fingerprint `9a962de3-b7bc-41b4-b0d2-c56714353ef3`) provides credit note persistence, reversing journal entry creation and regeneration integrated with `lariv.finance_accounts`, deletion hook registries, Accounting sidebar and preferences add-ons, a `pgdb` model and migration, guarded read-only HTTP routes, and HTML fragments.

## Lifecycle & Dependencies

`lariv.finance_creditnotes` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.finance_creditnotes.register`, fingerprint `95f19cea-4e3a-44ef-b0d8-c92707afbdd4`) with no `Provide` phase. `RegisterPhase.Begin` calls `Install`; `RegisterPhase.End` is a no-op.

```mermaid
flowchart LR
    subgraph External["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        FA["lariv.finance_accounts<br/>(provide, register)"]
    end

    subgraph R["Register"]
        IR["lariv.finance_creditnotes.register<br/>(Install)"]
        IM["installModels (1 pgdb.Model)"]
        IMI["installMigration (v1)"]
        IS["installServices (create_credit_note)"]
        IF["installFragments (3 html_frags)"]
        IRT["installRoutes (3 specs / 8 handlers)"]
        IA["Accounting sidebar, preferences addon,<br/>delete hooks, source_docs handler,<br/>dashboard addon tile"]
    end

    PG --> IR
    MG --> IR
    HS --> IR
    WC --> IR
    US --> IR
    DB --> IR
    CM --> IR
    FA --> IR
    IR --> IM --> IMI --> IS --> IF --> IRT --> IA
```

Plugin dependencies (`GetPlugin().Dependencies`, 11):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.formula` | `v0.0.1` | `77541b17-aa69-46ac-9b37-58c00ad6857b` |
| `lariv.finance_common` | `v0.0.1` | `ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9` |
| `lariv.finance_accounts` | `v0.0.1` | `aead75db-d96a-4b23-aa6b-258a52e758b9` |

`RegisterPhaseMeta` declares 14 phase dependencies: `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `financeaccountslib.ProvidePhaseMeta`, and `financeaccountslib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request / preferences / `LoadLabel`) | Shared PostgreSQL pool for credit note queries and preference rendering. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (Register / route build) | Wraps every mounted route to enforce authenticated sessions. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves the effective `users.Actor` on each request. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Initializes `finance_creditnotes.access` empty (`nil`, superuser-only until granted). |
| `finance_creditnotes.services.create_credit_note` | `CreateCreditNoteFunc` | Written (Register) | Creates a source doc link, reversing journal entry, formatted credit note row, and updates the source doc ID inside the caller's `pgx.Tx`. |
| `finance_creditnotes.before_delete_hooks` | `*map[string]any` (values: `BeforeDeleteCreditNoteHook`) | Written (Register), Read (delete) | Hook map invoked in-transaction before deleting a `credit_notes` row. |
| `finance_creditnotes.preview_delete_hooks` | `*map[string]any` (values: `PreviewDeleteCreditNoteHook`) | Written (Register), Read (delete preview) | Hook map returning `[]financeaccounts.DependentDoc` for deletion previews. |
| `models.finance_creditnotes.credit_note` | `*pgdb.Model` | Written (Register), Read | Column catalog for `finance_creditnotes.credit_notes` (default search: `credit_note_number`). |
| `finance_accounts.services.create_source_doc` | `financeaccounts.CreateSourceDocFunc` | Read (`create_credit_note`) | Inserts placeholder source doc (`id = 0`) before the credit note row exists. |
| `finance_accounts.services.create_reversing_journal_entry` | `financeaccounts.CreateReversingJournalEntryFunc` | Read (`create_credit_note`) | Creates the reversing journal entry (accepting optional `OverrideLines`). |
| `finance_accounts.services.update_source_doc_id` | `financeaccounts.UpdateSourceDocIDFunc` | Read (`create_credit_note`) | Backfills the source doc's target ID with the newly inserted credit note ID. |
| `finance_accounts.sidebar_items` | `*map[string]any` (values: `financeaccounts.SidebarItem`) | Mutated (Register), Read | Registers `"credit-notes"` (`Order: 90`, `Icon: "file-minus"`, `External: true`) and collects all Accounting sidebar items for navigation. |
| `finance_accounts.preferences_addons.finance-creditnotes` | `financeaccounts.PreferencesAddon` | Written (Register) | Adds the Credit Note Number Format field (`Order: 90`) to Accounting Preferences. |
| `finance_accounts.source_docs.p_finance_creditnotes.CreditNote` | `financeaccounts.SourceDocHandler` | Written (Register) | Supplies `DisplayName`, `DetailHref`, `LoadLabel`, `GenerateJournalEntryItems`, `DeleteSourceDoc`, and `DependentDocs`. |
| `dashboard.apps.lariv.finance_creditnotes` | `dashboard.AppTile` | Written (Register) | Add-on tile (`Key: "lariv.finance_creditnotes"`, `VerboseName: "Finance credit notes"`, `Icon: "file-minus"`, `Type: dashboard.PluginTypeAddon`). |
| `route_keys.finance_creditnotes.*` | `string` | Written (Register), Read | Reverse-lookup keys recorded by `httplib.Mount` and resolved via `httplib.PathForKey` / `financecommon.RoutePath`. |
| `migrations` | `*migration.Registry` | Mutated (Register) | Adds `finance_creditnotes` migration v1 (`create_finance_creditnotes`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 8 route handlers and registers 3 HTML fragments. |

## Surface Area

### Configuration

None. The credit note number format template is stored in PostgreSQL table `finance_creditnotes.credit_note_preferences` (singleton row `id = 1`, default `'CN/{{FISCAL_CODE}}/{{POSTED_SEQ}}'`) and edited through the Accounting Preferences add-on (`credit_note_number_format`).

### Services & Hooks

- `finance_creditnotes.services.create_credit_note` (`CreateCreditNoteFunc`): runs inside caller's `pgx.Tx`, requires `finance_accounts.services.{create_source_doc,create_reversing_journal_entry,update_source_doc_id}`, sequences numbers via `finance_creditnotes.credit_note_number_seq`, renders template with type code `"CN"`, and trims optional `Reason` / `OriginalNoteNumber` (storing blanks as `NULL`).
- `finance_creditnotes.before_delete_hooks` (`BeforeDeleteCreditNoteHook`): invoked by `SourceDocHandler.DeleteSourceDoc` before `DELETE FROM finance_creditnotes.credit_notes`.
- `finance_creditnotes.preview_delete_hooks` (`PreviewDeleteCreditNoteHook`): aggregated by `SourceDocHandler.DependentDocs`.

### Exported API (`plugins/finance_creditnotes/lib`)

- **Lifecycle**: `GetPlugin`, `Install`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Constants**: `AllowAccess` (`"finance_creditnotes.access"`), `CreditNoteSourceDocType` (`"p_finance_creditnotes.CreditNote"`).
- **Service & Hook Types**: `CreateCreditNoteInput`, `CreateCreditNoteFunc`, `BeforeDeleteCreditNoteHook`, `PreviewDeleteCreditNoteHook`.

### HTTP Routes (`routeOwner = "finance_creditnotes"`)

`installRoutes` mounts **3 route specs** (**8 total handlers**: 2 `GET` × 3 including `_partial`/`_nav`, and 1 `QUERY` × 2 including `_partial`). All routes are read-only; credit notes are created programmatically via `create_credit_note` and deleted through `lariv.finance_accounts` source-doc handling. Every handler runs behind `users.guards.auth` and enforces `AllowAccess` (returning `401` if no actor is present and `403` for non-superusers without the role).

| Route Name | Method | Path | Allowlist |
| --- | --- | --- | --- |
| `list` | `GET` | `/dashboard/finance-credit-notes` | `AllowAccess` |
| `list_query` | `QUERY` | `/dashboard/finance-credit-notes` | `AllowAccess` |
| `detail` | `GET` | `/dashboard/finance-credit-notes/c/{id}` | `AllowAccess` |

### Models & Migrations

Schema migration registered under `"finance_creditnotes"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_finance_creditnotes` | Creates sequence `credit_note_number_seq`, table `credit_notes` (with `public.natural_sort` collation on `credit_note_number` and `original_note_number`, unique `credit_note_number`, and `ON UPDATE CASCADE ON DELETE RESTRICT` FKs to `finance_accounts.journal_entries(id)` for both `journal_entry_id` and `reversed_journal_entry_id`), two FK indexes, and `credit_note_preferences` seeded with `id = 1` and `'CN/{{FISCAL_CODE}}/{{POSTED_SEQ}}'`. |

`Down` drops `credit_note_preferences`, `credit_notes` (`CASCADE`), and `credit_note_number_seq`.

`models.finance_creditnotes.credit_note` maps all 10 columns of `finance_creditnotes.credit_notes` with `DefaultSearchField: "credit_note_number"`.

### HTML Fragments (`plugins/finance_creditnotes/lib/fragments`)

- **Registered HTML fragments**:
  - `FragDocument` (`"lariv.finance_creditnotes.document"`) — `Shell`
  - `FragNav` (`"lariv.finance_creditnotes.nav"`) — `Nav`
  - `FragBody` (`"lariv.finance_creditnotes.body"`) — `Body`
- **Templ components & helpers**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ListPage`, `DetailPage`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `CreditNoteRow`, `ListView`, `DetailView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := cnlib.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("provide:", len(p.Provide))
fmt.Println("register:", p.Register[0].Name)
fmt.Println("register phase deps:", len(p.Register[0].Dependencies))
```

Output:

```text
name: lariv.finance_creditnotes
version: v0.0.1
fingerprint: 9a962de3-b7bc-41b4-b0d2-c56714353ef3
dependencies: 11
provide: 0
register: lariv.finance_creditnotes.register
register phase deps: 14
```

### 2. Installing models, migration, service, fragments, routes, and add-ons

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)

err := cnlib.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
model, hasModel := app.GetItem[*pgdb.Model]("models", "finance_creditnotes", "credit_note")
_, hasCreate := app.GetItem[cnlib.CreateCreditNoteFunc]("finance_creditnotes", "services", "create_credit_note")
sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "credit-notes")
sd, _ := app.GetItem[financeaccounts.SourceDocHandler]("finance_accounts", "source_docs", cnlib.CreditNoteSourceDocType)
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_creditnotes")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("model:", hasModel, model.Schema+"."+model.Table)
fmt.Println("create_credit_note:", hasCreate)
fmt.Println("sidebar:", sidebar.Key, sidebar.Order, sidebar.External)
fmt.Println("source_doc:", sd.Type, sd.DisplayName)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Type == dashboard.PluginTypeAddon)
fmt.Println("access admin/superuser:",
	userslib.Allowed(app, cnlib.AllowAccess, userslib.RoleAdmin),
	userslib.Allowed(app, cnlib.AllowAccess, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 8
fragments: 3
model: true finance_creditnotes.credit_notes
create_credit_note: true
sidebar: credit-notes 90 true
source_doc: p_finance_creditnotes.CreditNote Credit Note
tile: lariv.finance_creditnotes Finance credit notes file-minus true
access admin/superuser: false true
```

## Key Design Decisions

- **Two-step source-doc linking**: `create_credit_note` calls `create_source_doc(..., 0)` before inserting into `credit_notes`, creates the reversing journal entry against that placeholder source doc, inserts the credit note row with the new `journal_entry_id`, and finally calls `update_source_doc_id` with the new credit note ID so both records cross-reference each other atomically inside the caller's `pgx.Tx`.
- **Regeneration always reverses live original lines**: `generateCreditNoteJournalEntryItems` recomputes the reversing journal entry by negating the *current* items of `reversed_journal_entry_id` via `financeaccounts.ReversedJournalLines`, keeping the credit note's own `datetime`. `OverrideLines` passed at creation time are not persisted on `credit_notes`.
- **Fail-closed allowlist**: `installRoutes` seeds `finance_creditnotes.access` with `nil` (empty), so non-superusers receive `403 forbidden` until a deployment explicitly grants a role. Missing actors return `401 unauthenticated`.
- **Read-only UI surface**: Credit notes expose only list (`GET`/`QUERY`) and detail (`GET`) routes. Creation is programmatic via `finance_creditnotes.services.create_credit_note`; deletion flows through `lariv.finance_accounts`'s source-doc handler, which runs registered `before_delete_hooks` in-transaction before deleting the row.
- **Invalid Lucene query behavior**: `listPage` compiles Lucene queries through `pgdb.Model.EvaluateLuceneQuery` into `id IN (SELECT id ...)`. On parse/evaluation error, it surfaces `filterErr` in the UI while leaving `whereSQL` as `TRUE` (unfiltered).
- **Natural-sorted document numbers & `NULLS LAST` dates**: `credit_note_number` and `original_note_number` use `COLLATE public.natural_sort`, and sorting by `original_note_date` applies `NULLS LAST` with `id` as a deterministic tie-breaker.
- **Hardcoded cross-plugin links**: Breadcrumbs link `"Accounting"` to `/dashboard/finance` and detail pages link journal entries to `/dashboard/finance/journal-entries/{id}` rather than using `httplib.Path` reverse lookups.
