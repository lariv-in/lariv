# `lariv.finance_accounts`

`lariv.finance_accounts` (`v0.0.1`, fingerprint `aead75db-d96a-4b23-aa6b-258a52e758b9`) is the core double-entry accounting plugin of the Lariv Finance Suite. It manages the hierarchical chart of accounts (147 seeded accounts), ISO 4217 currencies (178 seeded currencies), journals, balanced journal entries, source documents, manual transactions, formula-based transaction templates, PostgreSQL models and migration v1, guarded HTTP routes, HTML fragments, and the bus services and extension hooks consumed by sibling finance plugins.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    subgraph External["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        FS["lariv.filesystem<br/>(provide, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
    end

    subgraph P["Provide"]
        FAP["lariv.finance_accounts.provide<br/>(SeedExtensions: 8 bus maps)"]
    end

    subgraph R["Register"]
        FAR["lariv.finance_accounts.register<br/>(Install)"]
        IM["installModels (7 pgdb.Models)"]
        IMI["installMigration (v1 + seeds)"]
        IS["installServices (11 bus funcs)"]
        IF["installFragments (3 html_frags)"]
        IRT["installRoutes (81 specs / 184 routes)"]
        IE["installBaseExtensions (6 sidebar items + SourceDocHandler)"]
        IT["dashboard.apps.lariv.finance_accounts"]
    end

    FAP --> FAR
    PG --> FAR
    MG --> FAR
    HS --> FAR
    WC --> FAR
    US --> FAR
    DB --> FAR
    FS --> FAR
    CM --> FAR
    FAR --> IM --> IMI --> IS --> IF --> IRT --> IE --> IT
```

Phase metadata exported from `plugins/finance_accounts/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.finance_accounts.provide` | Provide | `8eeefc10-4ac6-4c30-8eda-2d160d1c4d6d` |
| `RegisterPhaseMeta` | `lariv.finance_accounts.register` | Register | `716fc832-5ab8-4cfe-ad83-39c7b189bb55` |

`ProvidePhase.Begin` calls `SeedExtensions`; `ProvidePhase.End` deletes any top-level `"finance_accounts"` key on the bus. `RegisterPhase.Begin` calls `Install`; `RegisterPhase.End` is a no-op.

Plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.formula` | `v0.0.1` | `77541b17-aa69-46ac-9b37-58c00ad6857b` |
| `lariv.finance_common` | `v0.0.1` | `ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9` |

`RegisterPhaseMeta` declares 15 phase dependencies: `ProvidePhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, `filesystemlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, and `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request/service time) | Shared PostgreSQL pool for all accounting queries and transactions. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (Register / route build) | Wraps every mounted route for session authentication. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves the effective `users.Actor` for allowlist checks and `created_by_id`. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Initializes `AllowAccess` (`"finance_accounts.access"`) and `AllowPreferences` (`"finance_accounts.preferences"`) empty (superuser-only until granted). |
| `models.finance_accounts.{account,currency,journal,journal_entry,source_doc,custom_source_doc,custom_source_doc_template}` | `*pgdb.Model` | Written (Register), Read | Column catalogs (7 models) for Lucene queries and schema endpoints. |
| `finance_accounts.sidebar_items` | `*map[string]any` of `SidebarItem` | Seeded (Provide), Mutated (Register) | Shared Accounting sidebar entries (6 built-in items; external plugins append items). |
| `finance_accounts.preferences_addons` | `*map[string]any` of `PreferencesAddon` | Seeded (Provide), Read | Extra sections rendered and saved inside the `/dashboard/finance/preferences` transaction. |
| `finance_accounts.source_docs` | `*map[string]any` of `SourceDocHandler` | Seeded (Provide), Mutated (Register) | Source document handlers (seeded with `CustomSourceDocType`) used for labels, detail links, regeneration, and cascading deletes. |
| `finance_accounts.custom_doc_detail_addons` | `*map[string]any` of `DetailAddon` | Seeded (Provide), Read | Extra fields/actions/components on transaction detail pages. |
| `finance_accounts.template_detail_addons` | `*map[string]any` of `DetailAddon` | Seeded (Provide), Read | Extra fields/actions/components on template detail pages. |
| `finance_accounts.custom_doc_form_addons` | `*map[string]any` of `FormAddon` | Seeded (Provide), Read | Extra HTML inputs and save hooks on transaction create/edit/from-template forms. |
| `finance_accounts.template_form_addons` | `*map[string]any` of `FormAddon` | Seeded (Provide), Read | Extra HTML inputs and save hooks on template create/edit forms. |
| `finance_accounts.custom_doc_from_template_hooks` | `*map[string]any` of `CustomDocFromTemplateHook` | Seeded (Provide), Read | Post-commit hooks run after creating a transaction from a template. |
| `finance_accounts.services.create_source_doc` | `CreateSourceDocFunc` | Written (Register) | Inserts a `source_docs` row and returns its ID. |
| `finance_accounts.services.insert_journal_entry` | `InsertJournalEntryFunc` | Written (Register) | Validates balanced leaf lines and inserts `journal_entries` + batched `journal_entry_items`. |
| `finance_accounts.services.update_source_doc_id` | `UpdateSourceDocIDFunc` | Written (Register) | Sets `source_docs.source_doc_id` once the backing document ID is known. |
| `finance_accounts.services.create_reversing_journal_entry` | `CreateReversingJournalEntryFunc` | Written (Register) | Inserts a reversing entry (negating original items when `overrideLines` is empty). |
| `finance_accounts.services.delete_mutable_journal_entry` | `DeleteMutableJournalEntryFunc` | Written (Register) | Deletes a mutable journal entry, its items, `source_docs` row, and registered backing doc. |
| `finance_accounts.services.default_currency_format` | `DefaultCurrencyFormatFunc` | Written (Register) | Reads `accounting_preferences.default_currency_id`, falling back to ISO 356 (INR), then `{"", 2}`. |
| `finance_accounts.services.ensure_leaf_accounts` | `EnsureLeafAccountsFunc` | Written (Register) | Verifies all account IDs exist and are non-group leaf accounts. |
| `finance_accounts.services.account_labels` | `AccountLabelsFunc` | Written (Register) | Returns `"<code> — <name>"` labels keyed by account ID. |
| `finance_accounts.services.journal_labels` | `JournalLabelsFunc` | Written (Register) | Returns journal names keyed by journal ID. |
| `finance_accounts.services.default_journal_id` | `DefaultJournalIDFunc` | Written (Register) | Returns the lowest ID among active journals. |
| `finance_accounts.services.account_balance` | `AccountBalanceFunc` | Written (Register) | Computes recursive subtree sum of `journal_entry_items.amount`. |
| `dashboard.apps.lariv.finance_accounts` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "lariv.finance_accounts"`, `VerboseName: "Accounting"`, `Icon: "building-bank"`, `Route: routeKey(app, nameAccountsList)`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Adds `finance_accounts` migration v1 (`create_finance_accounts`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 184 routes and registers 3 HTML fragments. |

## Surface Area

### Configuration

None. Runtime settings live in `finance_accounts.accounting_preferences` (singleton row `id = 1`, `default_currency_id`) and are edited via `/dashboard/finance/preferences` (extended via `finance_accounts.preferences_addons`).

### Services & Extension Types

Published on the bus under `finance_accounts.services.*` (documented in [lib/bus.go](./lib/bus.go)):

- `CreateSourceDocFunc`, `InsertJournalEntryFunc`, `UpdateSourceDocIDFunc`, `CreateReversingJournalEntryFunc`, `DeleteMutableJournalEntryFunc`, `DefaultCurrencyFormatFunc`, `EnsureLeafAccountsFunc`, `AccountLabelsFunc`, `JournalLabelsFunc`, `DefaultJournalIDFunc`, `AccountBalanceFunc`.
- Exported extension types & helpers: `SeedExtensions`, `SidebarItem`, `SidebarVisible`, `PreferencesAddon`, `DetailAddon`, `DetailAddonResult`, `FormAddon`, `CustomDocFromTemplateEvent`, `CustomDocFromTemplateHook`, `DependentDoc`, `SourceDocHandler`, `GeneratedJournalEntry`, `GenerateJournalEntryItemsFunc`, `JournalLineSpec`, `CurrencyFormat`, `CustomSourceDocType` (`"p_finance_accounts.CustomSourceDoc"`), `ReversedJournalLines`.
- Allowlist constants: `AllowAccess` (`"finance_accounts.access"`), `AllowPreferences` (`"finance_accounts.preferences"`).

### HTTP Routes (`routeOwner = "finance_accounts"`)

`installRoutes` mounts **81 route specs** (**184 total handlers**: 44 `GET` × 3 including `_partial`/`_nav`, 15 `QUERY` × 2 including `_partial`, and 22 `POST`). All routes except `preferences` / `preferences_submit` require `AllowAccess`; preferences routes require `AllowPreferences`. Superusers bypass both allowlists.

| Area | Route Paths (under `/dashboard/finance`) | Notes |
| --- | --- | --- |
| Accounts | `/`, `/accounts/create`, `/accounts/select`, `/accounts/{id}`, `/accounts/{id}/children` (`GET`/`QUERY`), `/accounts/{id}/journal-entries`, `/accounts/{id}/journal-entry-items`, `/accounts/{id}/edit`, `/accounts/{id}/delete` | Tree-browsable by `parent_id` or flat via Lucene `q`. Picker supports `group=1`, `leaf=1`, `exclude=<id>`. |
| Currencies | `/currencies`, `/currencies/create`, `/currencies/select`, `/currencies/{id}`, `/currencies/{id}/edit`, `/currencies/{id}/delete` | ISO 4217 numeric code, symbol, minor unit (`0–6`). |
| Journals | `/journals`, `/journals/create`, `/journals/select`, `/journals/{id}`, `/journals/{id}/edit`, `/journals/{id}/delete`, `/journals/{id}/regenerate`, `/journals/{id}/copy` | `regenerate` recomputes entries inside one tx; `copy` clones metadata without entries. |
| Journal Entries | `/journals/{journal_id}/entries/create`, `/journal-entries/select`, `/journal-entries/{id}`, `/journal-entries/{id}/edit`, `/journal-entries/{id}/delete` | Create requires `is_mutable = true`; delete calls `delete_mutable_journal_entry` and displays dependent docs. |
| Transactions | `/custom-source-docs`, `/custom-source-docs/create`, `/custom-source-docs/from-template`, `/custom-source-docs/select`, `/custom-source-docs/{id}`, `/custom-source-docs/{id}/edit`, `/custom-source-docs/{id}/delete` | Manual transactions paired 1:1 with a `journal_entries` row. |
| Templates | `/transaction-templates`, `/transaction-templates/create`, `/transaction-templates/select`, `/transaction-templates/{id}`, `/transaction-templates/{id}/create-transaction`, `/transaction-templates/{id}/edit`, `/transaction-templates/{id}/delete` | Formula-driven posting templates using `lariv.formula` schemas and `finance_common` evaluation. |
| Source Docs | `/source-docs/select` | Read-only picker (no create button). |
| Preferences | `/preferences` (`GET`, `POST`) | Guarded by `AllowPreferences` (superuser-only by default); runs `preferences_addons` in the same tx. |

### Models & Migrations

Schema migration registered under `"finance_accounts"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_finance_accounts` | Enables `pg_trgm` in `public`; creates enum `balance_type` (`Credit`, `Debit`) and 10 tables (`accounts`, `currencies`, `journals`, `source_docs`, `journal_entries`, `journal_entry_items`, `accounting_preferences`, `custom_source_docs`, `custom_source_doc_templates`, `custom_source_doc_journal_entry_item_templates`); seeds **147 accounts** (33 groups, 114 leaves) with code-modulo parent links, **178 ISO 4217 currencies**, and singleton `accounting_preferences` row `id = 1`. |

`Down` drops all 10 tables and the `balance_type` enum with `CASCADE`.

Exported Go model structs in `lib/model.go`: `BalanceType` (`BalanceDebit`, `BalanceCredit`), `Account`, `Currency`, `Journal`, `SourceDoc`, `JournalEntry`, `JournalEntryItem`, `AccountingPreferences`, `CustomSourceDoc`, `CustomSourceDocTemplate`, `CustomSourceDocJournalItemTemplate`. Seven `*pgdb.Model` entries are published on the bus (`accounting_preferences` and `custom_source_doc_journal_entry_item_templates` have no `pgdb.Model`).

Foreign keys restrict deletion of accounts referenced by journal lines/templates, currencies referenced by journals/preferences, journals with entries, source docs referenced by entries, and `users.users(id)`. `attached_vnode_id` references `filesystem.filesystem_nodes(id)` with `ON DELETE SET NULL`.

### HTML Fragments (`plugins/finance_accounts/lib/fragments`)

- **Registered HTML fragments**:
  - `FragDocument` (`"lariv.finance_accounts.document"`) — `Shell`
  - `FragNav` (`"lariv.finance_accounts.nav"`) — `Nav`
  - `FragBody` (`"lariv.finance_accounts.body"`) — `Body` (wraps `Main` in `<lariv-modal>` only for `GET` partial requests)
- **Templ components & helpers**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ListPage`, `PickerPage`, `DetailPage`, `TemplateDetailExtras`, `AccountForm`, `CurrencyForm`, `JournalForm`, `JournalEntryForm`, `JournalEntryEditForm`, `CustomDocForm`, `TemplateForm`, `DeleteConfirmForm`, `PreferencesForm`, `TemplatePickForm`, `CustomDocFromTemplateForm`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `Column`, `TableRow`, `ListView`, `PickerView`, `DetailField`, `DetailAction`, `DetailView`, `VariableRow`, `TemplateLineRow`, `AccountFormView`, `CurrencyFormView`, `JournalFormView`, `JournalEntryFormView`, `JournalEntryEditFormView`, `CustomDocFormView`, `TemplateFormView`, `TemplatePickView`, `TemplateVarInput`, `CustomDocFromTemplateFormView`, `DeleteConfirmView`, `PreferencesAddonSection`, `PreferencesView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := fa.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("provide:", p.Provide[0].Name)
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.finance_accounts
version: v0.0.1
fingerprint: aead75db-d96a-4b23-aa6b-258a52e758b9
dependencies: 11
provide: lariv.finance_accounts.provide
register: lariv.finance_accounts.register
```

### 2. Seeding extension maps in the Provide phase

```go
app := &core.App{}
_ = (fa.ProvidePhase{}).Begin(app)

for _, key := range []string{
	"sidebar_items",
	"preferences_addons",
	"source_docs",
	"custom_doc_detail_addons",
	"template_detail_addons",
	"custom_doc_form_addons",
	"template_form_addons",
	"custom_doc_from_template_hooks",
} {
	_, ok := app.GetItem[*map[string]any]("finance_accounts", key)
	fmt.Printf("%s: %t\n", key, ok)
}
```

Output:

```text
sidebar_items: true
preferences_addons: true
source_docs: true
custom_doc_detail_addons: true
template_detail_addons: true
custom_doc_form_addons: true
template_form_addons: true
custom_doc_from_template_hooks: true
```

### 3. Installing models, migrations, services, fragments, routes, and allowlists

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)
_ = (fa.ProvidePhase{}).Begin(app)

err := fa.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
acctModel, hasAcct := app.GetItem[*pgdb.Model]("models", "finance_accounts", "account")
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_accounts")
_, hasCreateSD := app.GetItem[fa.CreateSourceDocFunc]("finance_accounts", "services", "create_source_doc")
_, hasInsertJE := app.GetItem[fa.InsertJournalEntryFunc]("finance_accounts", "services", "insert_journal_entry")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("account model:", hasAcct, acctModel.Table)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
fmt.Println("services:", hasCreateSD, hasInsertJE)
fmt.Println("access admin/superuser:",
	userslib.Allowed(app, fa.AllowAccess, userslib.RoleAdmin),
	userslib.Allowed(app, fa.AllowAccess, userslib.RoleSuperuser))
fmt.Println("prefs admin/superuser:",
	userslib.Allowed(app, fa.AllowPreferences, userslib.RoleAdmin),
	userslib.Allowed(app, fa.AllowPreferences, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 184
fragments: 3
account model: true accounts
tile: lariv.finance_accounts Accounting building-bank GET /dashboard/finance
services: true true
access admin/superuser: false true
prefs admin/superuser: false true
```

### 4. Checking allowlist-gated sidebar visibility

```go
app := &core.App{}
_ = userslib.InstallRoleCatalog(app)
_ = userslib.SetAllowlist(app, fa.AllowAccess, []string{userslib.RoleAdmin})
app.SetItem(func(ctx context.Context) (int64, string, bool, bool) {
	return 10, userslib.RoleAdmin, false, true
}, "users", "current_user")

fmt.Println("ungated:", fa.SidebarVisible(app, context.Background(), fa.SidebarItem{Key: "home"}))
fmt.Println("access:", fa.SidebarVisible(app, context.Background(), fa.SidebarItem{Key: "acct", Allow: fa.AllowAccess}))
fmt.Println("prefs:", fa.SidebarVisible(app, context.Background(), fa.SidebarItem{Key: "prefs", Allow: fa.AllowPreferences}))
```

Output:

```text
ungated: true
access: true
prefs: false
```

## Key Design Decisions

- **Double-entry & leaf-only invariants**: Every posting validated by `validateJournalLinesTx` must be non-empty, have positive `account_id`, sum strictly to zero (`financecommon.ValidateLinesBalanced`), and target non-group leaf accounts only. Accounts with children cannot be converted to leaf accounts, and group hierarchies forbid self-parenting and descendant cycles inside the write transaction.
- **Root accounts protected from deletion**: `accountDeleteSubmit` forbids deleting accounts with `parent_id IS NULL` or accounts that still have children; FK restrictions block deleting accounts referenced by journal lines or templates.
- **In-place journal entry overwriting**: `overwriteJournalEntryTx` reuses existing `journal_entry_items` rows by ascending `id` so external documents referencing an item ID keep valid foreign keys during regeneration or line edits; surplus items are deleted and additional lines are inserted.
- **Transactional journal regeneration**: `regenerateJournal` locks the journal row (`FOR UPDATE`), iterates source documents oldest-first (`ORDER BY sd.id`) so later documents see earlier regenerated entries, skips documents with `doc_id <= 0` or nil `GenerateJournalEntryItems`, and aborts the entire transaction if any source document has an unknown type, produces no lines, or has `!= 1` entry in that journal.
- **Mutability rules**: Creating a manual entry (`journalEntryCreateSubmit`), deleting a transaction (`customDocDeleteSubmit`), and `delete_mutable_journal_entry` all enforce `journals.is_mutable = true`. `journalEntryDetailPage` still shows an `Edit` action and `journalEntryEditSubmit` edits lines without checking `is_mutable`; `journalDetailPage` hides the row `Delete` link for immutable journals.
- **Fail-closed allowlists**: Both `AllowAccess` and `AllowPreferences` are seeded empty (`nil`) at install time, admitting only superusers until a deployment explicitly grants roles to `finance_accounts.access` (preferences stay superuser-only by convention).
- **Transaction editing scope**: `customDocEditSubmit` updates `title`, `content`, `attached_vnode_id`, and `custom_doc_form_addons` only; it does not alter the paired journal entry's datetime or lines.
- **Post-commit template hooks**: `customDocCreateFromTemplateSubmit` evaluates template lines with `requireBalanced = true`, commits the `source_docs`, `journal_entries`, `custom_source_docs`, and `custom_doc_form_addons` rows atomically, and invokes `custom_doc_from_template_hooks` *after* commit.
- **Status-preserving error rendering**: `renderFormError` writes HTTP `422` directly with `page.Modal = false` so failed modal submissions stay inside `<lariv-form>` without nesting a second `<lariv-modal>`, while `renderPage` only wraps `Body` in `<lariv-modal>` on `GET` partial requests.
- **Local `shiftPlaceholders` helper**: `handlers_accounts.go` defines its own `shiftPlaceholders` covering `$1..$50` in descending order rather than calling `finance_common.ShiftPlaceholders`.
- **Two-phase extension registration**: `ProvidePhase` seeds all 8 extension maps before sibling finance plugins run `Register`, so addons, sidebar items, source doc handlers, and post-commit hooks can register independently of plugin ordering within `Register`. Internal sidebar items always sort before `External: true` items.
