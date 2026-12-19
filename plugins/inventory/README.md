# `lariv.inventory`

`lariv.inventory` (`v0.0.1`, fingerprint `0c29c0e8-890a-4980-9c0c-4aeb4567165e`) provides stock definitions, three stock movement workflows (`in`, `out`, and `process`), unit-aware on-hand quantity calculations using `lariv.formula`, Indian fiscal-year movement numbering, JSONB key-value references, Typst PDF generation for stock-in receipts and delivery challans, `pgdb` models and migrations, guarded HTTP routes, HTML fragments, and the embedded `lariv-input-movement-lines` web component.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    subgraph External["External Plugin Phases"]
        CFG["lariv.config<br/>(provide_config)"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide_apps, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        TY["lariv.typst<br/>(register_route, register_component)"]
        CO["lariv.companies<br/>(provide, register)"]
        CT["lariv.contacts<br/>(register)"]
        TP["lariv.transacting_party<br/>(register)"]
        FS["lariv.filesystem<br/>(provide, register)"]
    end

    subgraph P["Provide"]
        IP["lariv.inventory.provide<br/>(RegisterComponents)"]
    end

    subgraph R["Register"]
        IR["lariv.inventory.register<br/>(Install)"]
        IM["installModels (4 pgdb.Models)"]
        IMI["installMigration (v1, v2)"]
        IF["installFragments (3 html_frags)"]
        IRT["installRoutes (39 specs / 88 routes)"]
        IA["SetAllowlist (view, mutate → admin)"]
        IT["dashboard.apps.p_inventory"]
    end

    IP --> IR
    CFG --> IR
    PG --> IR
    MG --> IR
    HS --> IR
    WC --> IR
    US --> IR
    DB --> IR
    CM --> IR
    TY --> IR
    CO --> IR
    CT --> IR
    TP --> IR
    FS --> IR
    IR --> IM --> IMI --> IF --> IRT --> IA --> IT
```

Phase metadata exported from `plugins/inventory/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.inventory.provide` | Provide | `865dd5e9-74d8-492b-90ea-b259955b8e7a` |
| `RegisterPhaseMeta` | `lariv.inventory.register` | Register | `b445df56-7870-4325-9541-92f9d964bbca` |

`ProvidePhase.Begin` registers `lariv-input-movement-lines`; `ProvidePhase.End` deletes any top-level `"inventory"` entry on the bus. `RegisterPhase.Begin` calls `Install`; `RegisterPhase.End` is a no-op.

Plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.config` | `v0.0.1` | `8f8349e5-1d0e-4265-86b9-1ae4db49919d` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.formula` | `v0.0.1` | `77541b17-aa69-46ac-9b37-58c00ad6857b` |
| `lariv.typst` | `v0.0.1` | `577a6b92-f242-4cc7-a70f-76b7a5a428bf` |
| `lariv.companies` | `v0.0.1` | `332f61c9-30eb-4840-919e-6ed77db50542` |
| `lariv.contacts` | `v0.0.1` | `d5be0c53-600e-45c9-9299-646209a8d13e` |
| `lariv.transacting_party` | `v0.0.1` | `7c277483-50aa-40cd-86ec-12a56c829a91` |
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |

`RegisterPhaseMeta` declares 22 phase dependencies: `ProvidePhaseMeta`, `configlib.ProvideConfigPhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `larivtypstlib.RegisterTypstRoutePhaseMeta`, `larivtypstlib.RegisterTypstComponentPhaseMeta`, `companieslib.ProvideCompaniesPhaseMeta`, `companieslib.RegisterPhaseMeta`, `contactslib.RegisterPhaseMeta`, `transactingpartylib.RegisterPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, and `filesystemlib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request time) | Shared PostgreSQL pool for stocks, movements, preferences, and user names. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (Register / route build) | Wraps every mounted route to enforce authenticated sessions. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves the effective `users.Actor` on each request. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Seeds `inventory.view` and `inventory.mutate` with `RoleAdmin`. |
| `transacting_party.services.get_transacting_party` | `customer.GetTransactingPartyFunc` | Read (request/PDF) | Loads party record to populate PDF party details and detail hrefs. |
| `transacting_party.services.require_existing` | `customer.RequireExistingTransactingPartyFunc` | Read (request) | Validates `transacting_party_id` on movement create/update. |
| `transacting_party.services.display_name` | `customer.TransactingPartyDisplayNameFunc` | Read (request) | Resolves party display label for tables, forms, and detail views. |
| `transacting_party.services.detail_href` | `customer.TransactingPartyDetailHrefFunc` | Read (request) | Builds link to the party's detail page. |
| `contacts.services.get_contact` | `contacts.GetContactFunc` | Read (request/PDF) | Validates driver IDs and populates individual party/driver details. |
| `companies.services.get_company` | `companies.GetCompanyFunc` | Read (PDF) | Populates company party name, phone, email, and GSTIN in Typst context. |
| `companies.services.formatted_address_for_typst` | `companies.FormattedAddressForTypstFunc` | Read (PDF) | Formats company address as Typst markup in PDF context. |
| `filesystem.services.get_node` | `filesystem.GetNodeFunc` | Read (request) | Validates delivery challan files and resolves logo/signature/challan names. |
| `models.inventory.stock` | `*pgdb.Model` | Written (Register), Read | Column catalog for `inventory.inventory_stocks` (default search: `name`). |
| `models.inventory.movement_in` | `*pgdb.Model` | Written (Register), Read | Column catalog for `inventory.inventory_stock_movements_in` (default search: `number`). |
| `models.inventory.movement_out` | `*pgdb.Model` | Written (Register), Read | Column catalog for `inventory.inventory_stock_movements_out` (default search: `number`). |
| `models.inventory.movement_process` | `*pgdb.Model` | Written (Register), Read | Column catalog for `inventory.inventory_stock_movements_process` (default search: `number`). |
| `dashboard.apps.p_inventory` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "p_inventory"`, `VerboseName: "Inventory"`, `Route: "GET /dashboard/inventory"`, `Icon: "cube"`, `Type: PluginTypeApp`, `Roles: ["admin"]`). |
| `route_keys.inventory.*` | `string` | Written (Register) | Reverse-lookup keys recorded by `httplib.Mount`. |
| `route_keys.{transacting_party,contacts,filesystem,users}.*` | `string` | Read (request) | Resolved via `httplib.Path` for picker/detail links (`transacting_party.select`, `contacts.select`, `contacts.detail`, `filesystem.file_select`, `filesystem.node`, `users.user`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Adds `inventory` migrations v1 and v2. |
| `routes` / `html_frags` / `web_components` | Registry maps | Mutated (Provide/Register) | Mounts routes, registers 3 HTML fragments, and registers `lariv-input-movement-lines`. |

`lariv.inventory` publishes **no** `inventory.services.*` functions on the bus.

## Surface Area

### Configuration

None. Runtime settings (movement number format, company branding, default references, logo/signature node IDs, and custom Typst templates) are stored in PostgreSQL table `inventory.inventory_preferences` (singleton row `id = 1`) and edited via `/dashboard/inventory/preferences`.

### Services

None. All persistence and PDF rendering helpers in `plugins/inventory/lib` are unexported.

### Exported API (`plugins/inventory/lib`)

- **Lifecycle**: `GetPlugin`, `Install`, `RegisterComponents`, `ProvidePhaseMeta`, `RegisterPhaseMeta`, `ProvidePhase`, `RegisterPhase`.
- **Allowlists**: `AllowView` (`"inventory.view"`), `AllowMutate` (`"inventory.mutate"`).
- **Quantity & Line Types**: `LineInput`, `QtySign` (`QtyAdd`, `QtySubtract`), `QtyLine`.

### HTTP Routes (`routeOwner = "inventory"`)

`installRoutes` mounts **39 route specs** (**88 total handlers**: 20 `GET` × 3 including `_partial`/`_nav`, 9 `QUERY` × 2 including `_partial`, and 10 `POST`). Every route is wrapped by `users.guards.auth` and checks `AllowView` (`inventory.view`) or `AllowMutate` (`inventory.mutate`), with superusers always bypassing the allowlist.

| Route Name | Method | Path | Allowlist |
| --- | --- | --- | --- |
| `stocks` / `stocks_query` | `GET` / `QUERY` | `/dashboard/inventory` | `AllowView` |
| `stock_create` / `stock_create_submit` | `GET` / `POST` | `/dashboard/inventory/create` | `AllowMutate` |
| `stock_pick` / `stock_pick_query` | `GET` / `QUERY` | `/dashboard/inventory/pick` | `AllowView` |
| `preferences` / `preferences_submit` | `GET` / `POST` | `/dashboard/inventory/preferences` | `AllowMutate` |
| `preferences_preview` | `POST` | `/dashboard/inventory/preferences/preview` | `AllowMutate` |
| `movements` | `GET` | `/dashboard/inventory/movements` | `AllowView` (redirects 303 to `movements_in`) |
| `movements_in` / `movements_in_query` | `GET` / `QUERY` | `/dashboard/inventory/movements/in` | `AllowView` |
| `movements_out` / `movements_out_query` | `GET` / `QUERY` | `/dashboard/inventory/movements/out` | `AllowView` |
| `movements_process` / `movements_process_query` | `GET` / `QUERY` | `/dashboard/inventory/movements/process` | `AllowView` |
| `movement_in_pick` / `movement_in_pick_query` | `GET` / `QUERY` | `/dashboard/inventory/movements/in/pick` | `AllowView` |
| `movement_process_pick` / `movement_process_pick_query` | `GET` / `QUERY` | `/dashboard/inventory/movements/process/pick` | `AllowView` |
| `movement_in_selected` / `movement_in_selected_query` | `GET` / `QUERY` | `/dashboard/inventory/movements/in/selected` | `AllowView` |
| `movement_process_selected` / `movement_process_selected_query` | `GET` / `QUERY` | `/dashboard/inventory/movements/process/selected` | `AllowView` |
| `movement_create` | `GET` | `/dashboard/inventory/movements/{kind}/create` | `AllowMutate` |
| `movement_create_in` | `POST` | `/dashboard/inventory/movements/create/in` | `AllowMutate` |
| `movement_create_out` | `POST` | `/dashboard/inventory/movements/create/out` | `AllowMutate` |
| `movement_create_process` | `POST` | `/dashboard/inventory/movements/create/process` | `AllowMutate` |
| `movement_pdf` | `GET` | `/dashboard/inventory/movements/{kind}/{id}/pdf` | `AllowView` (`in`/`out` only) |
| `movement_edit` / `movement_edit_submit` | `GET` / `POST` | `/dashboard/inventory/movements/{kind}/{id}/edit` | `AllowMutate` |
| `movement_delete` / `movement_delete_submit` | `GET` / `POST` | `/dashboard/inventory/movements/{kind}/{id}/delete` | `AllowMutate` |
| `movement` | `GET` | `/dashboard/inventory/movements/{kind}/{id}` | `AllowView` |
| `stock_edit` / `stock_edit_submit` | `GET` / `POST` | `/dashboard/inventory/{id}/edit` | `AllowMutate` |
| `stock_delete` / `stock_delete_submit` | `GET` / `POST` | `/dashboard/inventory/{id}/delete` | `AllowMutate` |
| `stock` | `GET` | `/dashboard/inventory/{id}` | `AllowView` |

### Models & Migrations

Schema migrations registered under `"inventory"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_inventory` | Enables `pg_trgm` in `public`; creates `inventory_stocks`, `inventory_stock_movements_{in,out,process}`, `inventory_stock_movement_{in,out,process}_lines` (`numeric(19,6)` qty), link tables `inventory_stock_movement_out_ins` and `inventory_stock_movement_out_processes`, indexes, and `inventory_preferences` (seeded with `id = 1`, `movement_number_format = 'SM-{{YYYY}}-{{SEQ}}'`). |
| 2 | `inventory_references_jsonb` | Replaces legacy `eway_bill` text column on `in`/`out` movements with `"references" jsonb NOT NULL DEFAULT '[]'::jsonb` (migrating non-blank values to `['E-Way Bill No.', value]`), and adds `"references"` to `inventory_stock_movements_process` and `default_references` to `inventory_preferences`. |

`Down` for v2 restores `eway_bill` from the first `'E-Way Bill No.'` entry and drops the JSONB columns; `Down` for v1 drops all 10 tables in FK-safe order.

Foreign keys on movements reference `transacting_party.transacting_parties(id)`, `contacts.contacts(id)` (`driver_id`), `filesystem.filesystem_nodes(id)` (`delivery_challan`), and `users.users(id)` (`created_by_id`) with `ON DELETE RESTRICT`. Line tables cascade on movement delete (`ON DELETE CASCADE`) and restrict stock delete (`ON DELETE RESTRICT`).

### Web Component & HTML Fragments (`plugins/inventory/lib/fragments`)

- **Web component**: `lariv-input-movement-lines` (embedded from `lib/js/lariv-input-movement-lines.js`), a form-associated custom element that edits JSON arrays of `{stock_id, stock_label, qty, qty_unit, qty_type}` rows with a stock picker and unit selector for `length`/`weight` types.
- **Registered HTML fragments**:
  - `FragDocument` (`"lariv.inventory.document"`) — `Shell`
  - `FragNav` (`"lariv.inventory.nav"`) — `Nav`
  - `FragBody` (`"lariv.inventory.body"`) — `Body` (wraps `Main` in `<lariv-modal>` only for `GET` partial requests)
- **Templ components & helpers**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `StockTable`, `MovementTable`, `LineTable`, `DetailPage`, `PDFPage`, `DeleteForm`, `StockForm`, `MovementForm`, `PreferencesForm`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `StockRow`, `SortHeader`, `MovementRow`, `LineRow`, `TableView`, `Field`, `DetailView`, `FormView`, `DeleteView`, `PDFView`).

### PDF / Typst Templates

Two embedded Go `text/template` Typst files (converted from the Rust templates):

- `lib/templates/movement_in.typ.tmpl` — stock movement **in** receipt.
- `lib/templates/movement_out.typ.tmpl` — stock movement **out** delivery challan.

Both render against `pdfDoc` (`Number`, `Datetime`, `MovementType`, `Customer`, `Driver`, `VehicleType`, `VehicleNumber`, `References`, `Lines`, `CompanyName`, `CompanyAddress`, `CompanyPhone`, `CompanyEmail`, `CompanyGstin`, `Terms`, `Logo`, `Signature`) using `financecommon.PDFFuncs` with `AllowURLImages: true` and collected `vnodeImage` assets JSON. `CompanyAddress` and `Customer.Address` are pre-formatted Typst markup; free-text fields are escaped via `typst`.

Custom templates saved in `inventory_preferences.movement_in_template` / `movement_out_template` override the embedded defaults and can be previewed with `POST /dashboard/inventory/preferences/preview` (or `preview=in|out` on preferences submit).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := invlib.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("provide:", p.Provide[0].Name)
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.inventory
version: v0.0.1
fingerprint: 0c29c0e8-890a-4980-9c0c-4aeb4567165e
dependencies: 15
provide: lariv.inventory.provide
register: lariv.inventory.register
```

### 2. Registering the embedded web component

```go
app := &core.App{}
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

err := (invlib.ProvidePhase{}).Begin(app)
reg, _ := app.GetItem[*map[string]webcomponents.Component]("web_components")
_, hasEditor := (*reg)["lariv-input-movement-lines"]
fmt.Println("err:", err)
fmt.Println("registered:", hasEditor)
```

Output:

```text
err: <nil>
registered: true
```

### 3. Installing models, migrations, routes, fragments, allowlists, and dashboard tile

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)

err := invlib.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
stockModel, hasStock := app.GetItem[*pgdb.Model]("models", "inventory", "stock")
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_inventory")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("stock model:", hasStock, stockModel.Table)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
fmt.Println("view admin/unassigned:",
	userslib.Allowed(app, invlib.AllowView, userslib.RoleAdmin),
	userslib.Allowed(app, invlib.AllowView, userslib.RoleUnassigned))
fmt.Println("mutate admin/unassigned:",
	userslib.Allowed(app, invlib.AllowMutate, userslib.RoleAdmin),
	userslib.Allowed(app, invlib.AllowMutate, userslib.RoleUnassigned))
```

Output:

```text
err: <nil>
routes: 88
fragments: 3
stock model: true inventory_stocks
tile: p_inventory Inventory cube GET /dashboard/inventory
view admin/unassigned: true false
mutate admin/unassigned: true false
```

### 4. Constructing signed quantity lines

```go
inQty, _ := formula.ParseDecimal("10.5")
outQty, _ := formula.ParseDecimal("250")
lines := []invlib.QtyLine{
	{Sign: invlib.QtyAdd, Qty: inQty, QtyUnit: "kg", QtyType: string(formula.TypeWeight)},
	{Sign: invlib.QtySubtract, Qty: outQty, QtyUnit: "g", QtyType: string(formula.TypeWeight)},
}
for _, line := range lines {
	fmt.Printf("sign=%d qty=%s %s (%s)\n", line.Sign, line.Qty, line.QtyUnit, line.QtyType)
}
```

Output:

```text
sign=0 qty=10.5 kg (weight)
sign=1 qty=250 g (weight)
```

## Key Design Decisions

- **Derived on-hand balances (no mutable counter column)**: `onHandFor` computes stock balances dynamically by summing `in` lines and `process` outputs (`QtyAdd`) and subtracting `out` lines and `process` inputs (`QtySubtract`), converting `length`/`weight` units into each stock's display unit via `lariv.formula`.
- **Unit normalization and immutability**: `unitAliases` maps common names (e.g. `kilogram`/`kilograms` → `kg`, `metre`/`meter` → `m`, `pound` → `lb`). Blank weight units default to `kg`; length units are required; `quantity` stocks reject fractional numbers. `updateStock` forbids changing `qty_type` once any movement line references the stock.
- **Source-bounded `out` movements**: Every `out` movement must link at least one `in` or `process` movement (`inventory_stock_movement_out_ins` / `inventory_stock_movement_out_processes`). `ensureOutWithinSources` verifies every line's stock appears on the selected sources and does not exceed their combined quantity (after unit conversion). Referenced `in` and `process` movements cannot be deleted while linked by an `out` movement.
- **Cross-table movement numbering**: When `number` is blank, `nextMovementNumber` counts rows across all three movement tables inside the write transaction — both globally (`{{SEQ}}`) and within the Indian April–March fiscal year UTC range (`{{FISCAL_SEQ}}`, `{{FISCAL_CODE}}`). Other placeholders are `{{YYYY}}`, `{{YY}}`, and `{{TYPE}}` (`IN`, `OUT`, `PROCESS`); default format is `SM-{{YYYY}}-{{SEQ}}`.
- **Duplicate `references` entry in `pgdb.Model`**: In `lib/model.go`, `movementFields` currently lists the `references` JSONB field twice (inherited by both `movement_in` and `movement_out`). Documentation preserves it as-is without modifying runtime code.
- **Admin-only baseline allowlists**: `Install` seeds both `inventory.view` and `inventory.mutate` with `[RoleAdmin]`, excluding `unassigned` roles. Superusers always pass `guarded`. Action context menus (`Edit` / `Delete`) render on table rows only when the actor can mutate and the table is not in picker mode.
- **Status-preserving fragment rendering**: `renderPage` delegates HTTP 200 responses to `httplib.HTMLFragHandler`, but renders non-200 responses (such as 422 validation errors) directly so the status code is preserved. `page.Modal` is enabled only for `GET` partial requests, so failed modal submissions re-render inline inside `<lariv-form>` rather than nesting a second modal.
- **Bounded HTTP `QUERY` body merging**: `requestValues` reads up to `1 MiB` from the request body for RFC 10008 `QUERY` requests (supporting both URL-encoded and multipart bodies) and fills any missing keys from URL query parameters.
- **Lucene filtering via `id IN (...)`**: `luceneWhere` compiles Lucene filter expressions through `pgdb.Model.EvaluateLuceneQuery` into an `id IN (SELECT id ...)` subquery so list queries keep explicit column lists and joins.
- **PDF support scoped to `in` and `out`**: Only `in` and `out` movements expose `/pdf` and preview templates (`kindHasPDF`); `process` movements have no PDF route. `pdfFilename` replaces non-alphanumeric characters (other than `-` and `_`) with `-`.
- **No-import bus integration**: `lariv.inventory` consumes `users`, `transacting_party`, `contacts`, `companies`, and `filesystem` exclusively through bus service functions and `httplib.Path` reverse-lookups; it does not import their store internals or expose any `inventory.services.*` keys.
