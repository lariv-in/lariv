# `lariv.finance_taxes`

`lariv.finance_taxes` (`v0.0.1`, fingerprint `9559bb24-fe18-4ee4-a0a2-2c912eb1f31a`) provides levied and withholding tax definitions, journal entry template storage and evaluation services using `lariv.formula` and `lariv.finance_common`, the `finance_taxes.taxes` `pgdb` model and migration, guarded HTTP routes (CRUD, single/multi picker, and selected-lines table), HTML fragments, a `dashboard` addon tile, and Accounting sidebar and preferences addons.

## Lifecycle & Dependencies

`lariv.finance_taxes` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.finance_taxes.register`, fingerprint `e99a06de-52e9-43b8-9214-5d85e6f3ee84`) with no `Provide` phase and no teardown work (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph Deps["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        FA["lariv.finance_accounts<br/>(provide, register)"]
    end

    subgraph R["Register Stage"]
        REG["lariv.finance_taxes.register<br/>(Install)"]
    end

    subgraph Installed["Registered on core.App"]
        M["models.finance_taxes.tax &<br/>migration v1 (create_finance_taxes)"]
        S["finance_taxes.services.*<br/>(4 service funcs)"]
        F["3 html_frags"]
        RT["30 routes (13 specs +<br/>/partials, /nav) & AllowAccess"]
        UI["Accounting sidebar/prefs addons &<br/>dashboard.apps.lariv.finance_taxes"]
    end

    PG --> REG
    MG --> REG
    HS --> REG
    WC --> REG
    US --> REG
    DB --> REG
    CM --> REG
    FA --> REG
    REG --> M
    REG --> S
    REG --> F
    REG --> RT
    REG --> UI
```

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
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.formula` | `v0.0.1` | `77541b17-aa69-46ac-9b37-58c00ad6857b` |
| `lariv.finance_common` | `v0.0.1` | `ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9` |
| `lariv.finance_accounts` | `v0.0.1` | `aead75db-d96a-4b23-aa6b-258a52e758b9` |

`RegisterPhaseMeta` declares 14 phase dependencies: `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `financeaccountslib.ProvidePhaseMeta`, and `financeaccountslib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request/service) | Shared PostgreSQL pool for taxes, templates, and preferences. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Wraps every mounted route to enforce authenticated sessions. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request) | Resolves the effective `users.Actor` on each request. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Seeds `finance_taxes.access` (`AllowAccess`) empty (fail-closed except superusers). |
| `finance_accounts.sidebar_items` | `*map[string]any` | Read, Mutated (`taxes`) | Registers `taxes` (`Order: 70`, `Icon: "receipt-tax"`, `External: true`) and reads all entries to render the Accounting sidebar. |
| `finance_accounts.preferences_addons` | `*map[string]any` | Mutated (`finance-taxes`) | Registers the `Taxes` preferences section (`Order: 70`) for default journal and template lines. |
| `finance_accounts.services.ensure_leaf_accounts` | `financeaccounts.EnsureLeafAccountsFunc` | Read (submit) | Optional check verifying template line accounts are leaf accounts (no-op if absent). |
| `finance_accounts.services.account_labels` | `financeaccounts.AccountLabelsFunc` | Read (detail/prefs) | Resolves account IDs to display labels. |
| `finance_accounts.services.journal_labels` | `financeaccounts.JournalLabelsFunc` | Read (detail/create/prefs) | Resolves journal IDs to display labels. |
| `models.finance_taxes.tax` | `*pgdb.Model` | Written (Register), Read | Column catalog for `finance_taxes.taxes` (default search: `name`). |
| `finance_taxes.services.load_taxes_by_ids` | `LoadTaxesByIDsFunc` | Written (Register) | Batch-loads `Tax` records keyed by ID. |
| `finance_taxes.services.load_all_taxes` | `LoadAllTaxesFunc` | Written (Register) | Lists all `Tax` records ordered by `name ASC, id ASC`. |
| `finance_taxes.services.evaluate_tax` | `EvaluateTaxFunc` | Written (Register) | Evaluates one tax's journal template against `base`; returns `(journalID, lines, err)`. |
| `finance_taxes.services.evaluate_withholding` | `EvaluateWithholdingFunc` | Written (Register) | Evaluates withholding taxes in `taxIDs` against `base` (skips levied taxes). |
| `dashboard.apps.lariv.finance_taxes` | `dashboard.AppTile` | Written (Register) | Addon tile (`Key: "lariv.finance_taxes"`, `VerboseName: "Finance taxes"`, `Icon: "receipt-tax"`, `Type: PluginTypeAddon`, `Route: routeKey(app, nameList)`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Adds `finance_taxes` migration v1 (`create_finance_taxes`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 30 routes and registers 3 HTML fragments. |

## Surface Area

### HTTP Routes (`routeOwner = "finance_taxes"`)

`installRoutes` mounts **13 route specs** (**30 total handlers**: 7 `GET` × 3 including `_partial`/`_nav`, 3 `QUERY` × 2 including `_partial`, and 3 `POST`). Every route is wrapped by `users.guards.auth` and checks `actor.Superuser || usersLib.Allowed(a, AllowAccess, actor.Role)` (`401` if unauthenticated, `403` if forbidden).

| Route Name | Method | Path | Handler |
| --- | --- | --- | --- |
| `list` / `list_query` | `GET` / `QUERY` | `/dashboard/finance-taxes` | `listPage` |
| `create` / `create_submit` | `GET` / `POST` | `/dashboard/finance-taxes/create` | `createForm` / `createSubmit` |
| `detail` | `GET` | `/dashboard/finance-taxes/t/{id}` | `detailPage` |
| `edit` / `edit_submit` | `GET` / `POST` | `/dashboard/finance-taxes/t/{id}/edit` | `editForm` / `editSubmit` |
| `delete` / `delete_submit` | `GET` / `POST` | `/dashboard/finance-taxes/t/{id}/delete` | `deleteForm` / `deleteSubmit` |
| `multi_select` / `multi_select_query` | `GET` / `QUERY` | `/dashboard/finance-taxes/multi-select` | `multiSelectPage` |
| `selected` / `selected_query` | `GET` / `QUERY` | `/dashboard/finance-taxes/selected` | `selectedPage` |

### Model & Migration

- **Model**: `models.finance_taxes.tax` (`*pgdb.Model`, schema `finance_taxes`, table `taxes`, `DefaultSearchField: "name"`). Columns: `id` (`int64`, `HasDef`), `created_at`, `updated_at`, `name`, `percentage` (`Expression: "percentage::text"`), `tax_type` (`Expression: "tax_type::text"`).
- **Migration** (`finance_taxes`, v1 `create_finance_taxes`):
  - Enables `pg_trgm` in `public` and creates enum `tax_kind ('levied', 'withholding')`.
  - Creates `taxes` (`name text NOT NULL UNIQUE`, `percentage numeric(19,6) NOT NULL`, `tax_type tax_kind NOT NULL DEFAULT 'levied'`) with GIN trigram index `taxes_name_trgm_idx` on `lower(name)`.
  - Creates `tax_journal_entry_item_templates` (`ON DELETE CASCADE` on `tax_id`; `ON DELETE RESTRICT` on `finance_accounts.journals` and `finance_accounts.accounts`).
  - Creates `tax_preferences` and `tax_preference_journal_items`.
  - Seeds `'Service Tax'` (`18%`, `'levied'`) via `ON CONFLICT (name) DO NOTHING` and singleton `tax_preferences` row `id = 1`.
  - `Down` drops all four tables and `tax_kind` with `CASCADE`.

### Services & Exported API (`plugins/finance_taxes/lib`)

- **Lifecycle**: `GetPlugin`, `Install`, `RegisterPhaseMeta`, `RegisterPhase`.
- **Allowlist**: `AllowAccess` (`"finance_taxes.access"`).
- **Types & Helpers**: `TaxKind` (`TaxKindLevied`, `TaxKindWithholding`), `ParseTaxKind`, `Tax` (`Label()`).
- **Bus Service Signatures**: `LoadTaxesByIDsFunc`, `LoadAllTaxesFunc`, `EvaluateTaxFunc`, `EvaluateWithholdingFunc`.
- **Formula Schema (`taxFormulaSchema`)**: exposes `base` (`TypeDecimal`, unit `"None"`) and `percentage` (`TypePercent`, unit `"%"`).

### HTML Fragments (`plugins/finance_taxes/lib/fragments`)

Registers 3 HTML fragments: `FragDocument` (`"lariv.finance_taxes.document"`), `FragNav` (`"lariv.finance_taxes.nav"`), and `FragBody` (`"lariv.finance_taxes.body"`). Exports `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ListPage`, `PickerPage`, `DetailPage`, `TaxForm`, `DeleteForm`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `TaxRow`, `ListView`, `PickerView`, `DetailView`, `FormView`, `DeleteView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := taxeslib.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.finance_taxes
version: v0.0.1
fingerprint: 9559bb24-fe18-4ee4-a0a2-2c912eb1f31a
dependencies: 11
register: lariv.finance_taxes.register
```

### 2. Parsing `TaxKind` and formatting `Tax.Label`

```go
levied, err1 := taxeslib.ParseTaxKind("  LEVIED ")
withholding, err2 := taxeslib.ParseTaxKind("withholding")
_, err3 := taxeslib.ParseTaxKind("vat")

pct, _ := formula.ParseDecimal("18")
t := taxeslib.Tax{Name: "Service Tax", Percentage: pct, TaxType: levied}

fmt.Println("levied:", levied, err1)
fmt.Println("withholding:", withholding, err2)
fmt.Println("invalid:", err3)
fmt.Println("label:", t.Label())
```

Output:

```text
levied: levied <nil>
withholding: withholding <nil>
invalid: invalid tax type "vat"
label: Service Tax (18%)
```

### 3. Installing model, migration, routes, fragments, addons, and tile

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)

err := taxeslib.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
model, hasModel := app.GetItem[*pgdb.Model]("models", "finance_taxes", "tax")
sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "taxes")
addon, _ := app.GetItem[financeaccounts.PreferencesAddon]("finance_accounts", "preferences_addons", "finance-taxes")
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_taxes")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("model:", hasModel, model.Schema+"."+model.Table)
fmt.Println("sidebar:", sidebar.Key, sidebar.Label, sidebar.Order, sidebar.External)
fmt.Println("addon:", addon.ID, addon.Title, addon.Order)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Type == dashboard.PluginTypeAddon)
fmt.Println("allow admin/superuser:",
	userslib.Allowed(app, taxeslib.AllowAccess, userslib.RoleAdmin),
	userslib.Allowed(app, taxeslib.AllowAccess, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 30
fragments: 3
model: true finance_taxes.taxes
sidebar: taxes Taxes 70 true
addon: finance-taxes Taxes 70
tile: lariv.finance_taxes Finance taxes true
allow admin/superuser: false true
```

## Key Design Decisions

- **Fail-closed allowlist**: `installRoutes` seeds `finance_taxes.access` (`AllowAccess`) with `nil`, so only superusers can access tax routes until a deployment explicitly grants roles.
- **Levied vs. withholding balancing**: On create, edit, and `evaluate_tax`, levied tax journal templates are evaluated against a sample base (`100` on save) and **must** balance to zero (`mustBalance = true`). Withholding taxes skip zero-balance enforcement in both validation and `evaluate_withholding`.
- **Single-journal template invariant**: `evaluate_tax` rejects any tax whose `tax_journal_entry_item_templates` rows span multiple `journal_id` values. `createForm` pre-populates the journal and template lines from `tax_preference_journal_items` (singleton `tax_preferences_id = 1`).
- **Over-100% percentage warning**: Percentages must be non-negative decimals; `detailPage` surfaces a warning banner when `percentage > 100` without blocking creation or editing.
- **Inline 422 re-renders without modal nesting**: `renderPage` enables `page.Modal` only on `GET` partial requests. `renderFormError` forces `page.Modal = false` and writes HTTP `422` directly so `<lariv-form>` replaces itself inline and preserves `?for=` picker targets.
- **Bounded HTTP `QUERY` body merging**: `requestValues` reads up to `1 MiB` per body/multipart part for RFC 10008 `QUERY` requests and backfills missing keys from URL query parameters.
- **Optional leaf-account check**: `ensureLeafAccounts` delegates to `finance_accounts.services.ensure_leaf_accounts` when present and becomes a no-op if the service is unregistered.
- **Fixed cross-plugin picker/breadcrumb URLs**: While `finance_taxes` resolves its own links via `routePath`, Accounting breadcrumbs and picker hrefs reference `/dashboard/finance`, `/dashboard/finance/journals/select?for=...`, and `/dashboard/finance/accounts/select?leaf=1`.
- **Edit form journal display**: Unlike `createForm` and `detailPage`, `editForm` populates `JournalID` without querying `finance_accounts.services.journal_labels` for `JournalDisplay`.
- **Selected-lines table pagination clamping**: `selectedPage` clamps `page` to `webcomponents.PageCount(total, q.PageSize)` so removing the last item on the final page never renders an empty page.
