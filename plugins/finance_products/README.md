# `lariv.finance_products`

`lariv.finance_products` (`v0.0.1`, fingerprint `32987a82-435d-4899-8d88-5c2e41fe37a4`) provides goods and services catalog definitions, HSN/SAC codes, per-product tax associations, `lariv.formula`-driven sales price calculation and journal entry template evaluation services, the `finance_products.products` `pgdb` model and migration, guarded HTTP routes (CRUD, picker, and JSON line-pricing endpoint), HTML fragments, a `dashboard` addon tile, and Accounting sidebar and preferences addons.

## Lifecycle & Dependencies

`lariv.finance_products` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.finance_products.register`, fingerprint `d4bf3937-96d0-4ecd-960e-f0f81a0740c6`) with no `Provide` phase and no teardown work (`RegisterPhase.End` is a no-op).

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
        FT["lariv.finance_taxes<br/>(register)"]
    end

    subgraph R["Register Stage"]
        REG["lariv.finance_products.register<br/>(Install)"]
    end

    subgraph Installed["Registered on core.App"]
        M["models.finance_products.product &<br/>migration v1 (create_finance_products)"]
        S["finance_products.services.*<br/>(5 service funcs)"]
        F["3 html_frags"]
        RT["26 routes (12 specs +<br/>/partials, /nav) & AllowAccess"]
        UI["Accounting sidebar/prefs addons &<br/>dashboard.apps.lariv.finance_products"]
    end

    PG --> REG
    MG --> REG
    HS --> REG
    WC --> REG
    US --> REG
    DB --> REG
    CM --> REG
    FA --> REG
    FT --> REG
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
| `lariv.finance_taxes` | `v0.0.1` | `9559bb24-fe18-4ee4-a0a2-2c912eb1f31a` |

`RegisterPhaseMeta` declares 15 phase dependencies: `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `financeaccountslib.ProvidePhaseMeta`, `financeaccountslib.RegisterPhaseMeta`, and `financetaxeslib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request/service) | Shared PostgreSQL pool for products, taxes links, templates, and preferences. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Wraps every mounted route to enforce authenticated sessions. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request) | Resolves the effective `users.Actor` on each request. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Seeds `finance_products.access` (`AllowAccess`) empty (fail-closed except superusers). |
| `finance_accounts.sidebar_items` | `*map[string]any` | Read, Mutated (`products`) | Registers `products` (`Order: 60`, `Icon: "box"`, `External: true`) and reads all entries to render the Accounting sidebar. |
| `finance_accounts.preferences_addons` | `*map[string]any` | Mutated (`finance-products`) | Registers the `Products` preferences section (`Order: 60`) for default journal and template lines. |
| `finance_accounts.services.ensure_leaf_accounts` | `financeaccounts.EnsureLeafAccountsFunc` | Read (submit) | Optional check verifying template line accounts are leaf accounts (no-op if absent). |
| `finance_accounts.services.account_labels` | `financeaccounts.AccountLabelsFunc` | Read (detail/prefs) | Resolves account IDs to display labels. |
| `finance_accounts.services.journal_labels` | `financeaccounts.JournalLabelsFunc` | Read (detail/create/edit/prefs) | Resolves journal IDs to display labels. |
| `models.finance_products.product` | `*pgdb.Model` | Written (Register), Read | Column catalog for `finance_products.products` (default search: `name`). |
| `finance_products.services.get_product` | `GetProductFunc` | Written (Register) | Loads one `Product` by ID (`pgx.ErrNoRows` if missing). |
| `finance_products.services.load_products_by_ids` | `LoadProductsByIDsFunc` | Written (Register) | Batch-loads `Product` records keyed by ID. |
| `finance_products.services.load_product_tax_ids` | `LoadProductTaxIDsFunc` | Written (Register) | Returns linked tax IDs per product ID. |
| `finance_products.services.price_line` | `PriceLineFunc` | Written (Register) | Evaluates `SalesPriceFormula` (if set) and returns `(unitRate, qty*unitRate, err)`. |
| `finance_products.services.evaluate_template_lines` | `EvaluateProductTemplateFunc` | Written (Register) | Evaluates a product's journal template lines (must balance to zero and use one journal). |
| `dashboard.apps.lariv.finance_products` | `dashboard.AppTile` | Written (Register) | Addon tile (`Key: "lariv.finance_products"`, `VerboseName: "Finance products"`, `Icon: "box"`, `Type: PluginTypeAddon`, `Route: routeKey(app, nameList)`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Adds `finance_products` migration v1 (`create_finance_products`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 26 routes and registers 3 HTML fragments. |

## Surface Area

### HTTP Routes (`routeOwner = "finance_products"`)

`installRoutes` mounts **12 route specs** (**26 total handlers**: 6 `GET` × 3 including `_partial`/`_nav`, 2 `QUERY` × 2 including `_partial`, and 4 `POST`). Every route is wrapped by `users.guards.auth` and checks `actor.Superuser || usersLib.Allowed(a, AllowAccess, actor.Role)` (`401` if unauthenticated, `403` if forbidden).

| Route Name | Method | Path | Handler |
| --- | --- | --- | --- |
| `list` / `list_query` | `GET` / `QUERY` | `/dashboard/finance-products` | `listPage` |
| `create` / `create_submit` | `GET` / `POST` | `/dashboard/finance-products/create` | `createForm` / `createSubmit` |
| `detail` | `GET` | `/dashboard/finance-products/p/{id}` | `detailPage` |
| `edit` / `edit_submit` | `GET` / `POST` | `/dashboard/finance-products/p/{id}/edit` | `editForm` / `editSubmit` |
| `delete` / `delete_submit` | `GET` / `POST` | `/dashboard/finance-products/p/{id}/delete` | `deleteForm` / `deleteSubmit` |
| `select` / `select_query` | `GET` / `QUERY` | `/dashboard/finance-products/pick-product` | `selectPage` |
| `price_line` | `POST` | `/dashboard/finance-products/price-line` | `priceLineEndpoint` (JSON) |

`POST /dashboard/finance-products/price-line` accepts JSON `{product_id, quantity, rate, variable_values}` and returns JSON `{"rate": "...", "pre_tax": "..."}` (or `{"error": "..."}` with `400`, `404`, `422`, or `500`).

### Model & Migration

- **Model**: `models.finance_products.product` (`*pgdb.Model`, schema `finance_products`, table `products`, `DefaultSearchField: "name"`). Columns: `id` (`int64`, `HasDef`), `created_at`, `updated_at`, `product_kind` (`Expression: "product_kind::text"`), `remarks`, `name`, `hsn_code`, `variables`, `sales_price_formula`.
- **Migration** (`finance_products`, v1 `create_finance_products`):
  - Enables `pg_trgm` in `public` and creates enum `product_kind ('Goods', 'Services')`.
  - Creates `products` (`variables text NOT NULL DEFAULT '{}'`, `sales_price_formula text NOT NULL DEFAULT ''`) with GIN trigram index `products_name_trgm_idx` on `lower(name)`.
  - Creates `product_taxes` (`ON DELETE CASCADE` on `product_id`; `ON DELETE RESTRICT` on `finance_taxes.taxes`).
  - Creates `product_journal_entry_item_templates` (`ON DELETE CASCADE` on `product_id`; `ON DELETE RESTRICT` on `finance_accounts.journals` and `finance_accounts.accounts`).
  - Creates `product_preferences` (seeded with `id = 1`), `product_preferences_taxes`, and `product_preference_journal_items`.
  - `Down` drops all six tables and `product_kind` with `CASCADE`.

### Services & Exported API (`plugins/finance_products/lib`)

- **Lifecycle**: `GetPlugin`, `Install`, `RegisterPhaseMeta`, `RegisterPhase`.
- **Allowlist**: `AllowAccess` (`"finance_products.access"`).
- **Types & Helpers**: `ProductKind` (`ProductKindGoods`, `ProductKindServices`), `ParseProductKind`, `Product`.
- **Bus Service Signatures**: `GetProductFunc`, `LoadProductsByIDsFunc`, `LoadProductTaxIDsFunc`, `PriceLineFunc`, `EvaluateProductTemplateFunc`.

### HTML Fragments (`plugins/finance_products/lib/fragments`)

Registers 3 HTML fragments: `FragDocument` (`"lariv.finance_products.document"`), `FragNav` (`"lariv.finance_products.nav"`), and `FragBody` (`"lariv.finance_products.body"`). Exports `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ListPage`, `PickerPage`, `DetailPage`, `ProductForm`, `DeleteForm`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `ProductRow`, `ListView`, `PickerView`, `VariableRow`, `JournalLineRow`, `DetailView`, `FormView`, `DeleteView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := productslib.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.finance_products
version: v0.0.1
fingerprint: 32987a82-435d-4899-8d88-5c2e41fe37a4
dependencies: 12
register: lariv.finance_products.register
```

### 2. Parsing `ProductKind`

```go
blank, err1 := productslib.ParseProductKind("")
services, err2 := productslib.ParseProductKind("  SERVICES ")
_, err3 := productslib.ParseProductKind("bundle")

fmt.Println("blank:", blank, err1)
fmt.Println("services:", services, err2)
fmt.Println("invalid:", err3)
```

Output:

```text
blank: Goods <nil>
services: Services <nil>
invalid: invalid product kind "bundle"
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

err := productslib.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
model, hasModel := app.GetItem[*pgdb.Model]("models", "finance_products", "product")
sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "products")
addon, _ := app.GetItem[financeaccounts.PreferencesAddon]("finance_accounts", "preferences_addons", "finance-products")
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_products")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("model:", hasModel, model.Schema+"."+model.Table)
fmt.Println("sidebar:", sidebar.Key, sidebar.Label, sidebar.Order, sidebar.External)
fmt.Println("addon:", addon.ID, addon.Title, addon.Order)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Type == dashboard.PluginTypeAddon)
fmt.Println("allow admin/superuser:",
	userslib.Allowed(app, productslib.AllowAccess, userslib.RoleAdmin),
	userslib.Allowed(app, productslib.AllowAccess, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 26
fragments: 3
model: true finance_products.products
sidebar: products Products 60 true
addon: finance-products Products 60
tile: lariv.finance_products Finance products true
allow admin/superuser: false true
```

## Key Design Decisions

- **Fail-closed allowlist**: `installRoutes` seeds `finance_products.access` (`AllowAccess`) with `nil`, so only superusers can access product routes until a deployment explicitly grants roles.
- **Built-in formula variables**: `productTemplateSchema` and `evaluate_template_lines` add four decimal variables (`quantity`, `unit_rate`, `pre_tax`, `sales_price`) to each product's variable schema; `sales_price` aliases `unit_rate`. In `priceProductLine`, `quantity` is injected only when not already declared in `p.Variables`.
- **Single-journal balanced templates**: `evaluate_template_lines` enforces that all lines of a product's journal template share one `journal_id` and balance to zero (`mustBalance = true`). On create/edit, template lines are validated against `productTemplateSchema(schema)` and `ensureLeafAccounts` (no-op if unregistered).
- **Ordered variable table rendering**: `productVariableRows` streams the stored JSON schema with `json.NewDecoder` instead of unmarshaling into a Go map, preserving key declaration order for `DetailPage`. Both `{"type","accepted_unit"}` objects and bare type-name strings are accepted.
- **Inline 422 re-renders without modal nesting**: `renderPage` enables `page.Modal` only for `GET` partial requests; `renderFormError` forces `page.Modal = false` and returns HTTP `422` directly.
- **Bounded HTTP `QUERY` body merging**: `requestValues` reads up to `1 MiB` per body/multipart part for RFC 10008 `QUERY` requests and backfills missing keys from URL query parameters.
- **FK-picker payload enrichment**: On `createSubmit`, `FinishFkeyOrRedirect` attaches `has_formula`, `variables`, `remarks`, `hsn_code`, and (when `sales_price_formula` is set) `sales_price_formula` plus parsed constant `sales_price` so invoice/quotation line editors can populate fields immediately.
- **Unused `product_preferences_taxes` table**: The v1 migration creates `product_preferences_taxes`, though the current Accounting preferences addon (`renderPreferencesAddon` / `savePreferencesAddon`) reads and writes only `product_preference_journal_items`.
- **Fixed cross-plugin picker/detail URLs**: While `finance_products` resolves its own links via `routePath`, cross-plugin links reference `/dashboard/finance`, `/dashboard/finance/journals/select?for=...`, `/dashboard/finance/journals/{id}`, `/dashboard/finance/accounts/select?leaf=1`, `/dashboard/finance-taxes/multi-select?multi=1&for=taxes`, `/dashboard/finance-taxes/create`, and `/dashboard/finance-taxes/selected`.
