# `lariv.hr_id_cards`

`lariv.hr_id_cards` (`v0.0.1`, fingerprint `4c9b2e8e-6f4a-4e2c-9a1e-8c7b6d5e4f3a`) generates single and bulk portrait CR80 employee identity cards using Go `text/template`-rendered Typst sources, Ed25519-signed PASETO v4.public verification tokens, and client-side Aztec barcodes (`<lariv-aztec>`). It plugs into `lariv.hr` via Preferences, employee detail action, and bulk action extension points and exposes the signing public key for offline verification.

## Lifecycle & Dependencies

`lariv.hr_id_cards` declares a `Provide` phase that seeds default template/asset bus keys and a `Register` phase that installs migrations, web components, HTTP routes, and `lariv.hr` extensions. Both `End` hooks are no-ops.

```mermaid
flowchart LR
    subgraph External["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        HR["lariv.hr<br/>(provide, register)"]
        FS["lariv.filesystem<br/>(provide, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        TY["lariv.typst<br/>(register_route, register_component)"]
        AZ["lariv.aztec<br/>(register)"]
    end

    subgraph P["Provide"]
        ICP["lariv.hr_id_cards.provide<br/>(SeedBus)"]
    end

    subgraph R["Register"]
        ICR["lariv.hr_id_cards.register<br/>(Install)"]
        MI["migrations v1-v3<br/>(hr_id_card_preferences)"]
        COMP["2 web components<br/>(sheet + preview)"]
        RT["6 route specs / 17 routes<br/>(5 guarded + 1 public)"]
        EXT["hr preferences addon,<br/>detail action, bulk action"]
    end

    ICP --> ICR
    PG --> ICR
    MG --> ICR
    HS --> ICR
    WC --> ICR
    US --> ICR
    HR --> ICR
    FS --> ICR
    CM --> ICR
    TY --> ICR
    AZ --> ICR
    ICR --> MI --> COMP --> RT --> EXT
```

Phase metadata exported from `plugins/hr_id_cards/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.hr_id_cards.provide` | Provide | `8f3b2a10-5c4d-4e9f-a1b2-3c4d5e6f7a8b` |
| `RegisterPhaseMeta` | `lariv.hr_id_cards.register` | Register | `46ee1614-0553-4628-9ae0-fbf0d8037179` |

Plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.hr` | `v0.0.1` | `d8021f80-2c78-4979-b5a1-716ab84d74f1` |
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.typst` | `v0.0.1` | `577a6b92-f242-4cc7-a70f-76b7a5a428bf` |
| `lariv.aztec` | `v0.0.1` | `a1c4e829-6d13-4f92-b571-2e9a4c6d8f01` |

`RegisterPhaseMeta` depends on `ProvidePhaseMeta`, `pgdblib.{ProvidePgDBPhaseMeta,RegisterPgDBConfigPhaseMeta}`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.{ProvideRoutesPhaseMeta,ProvideHTMLFragsPhaseMeta}`, `webcomponentslib.{ProvideWebComponentsPhaseMeta,RegisterWebComponentsRoutePhaseMeta}`, `userslib.RegisterPhaseMeta`, `hrlib.{ProvidePhaseMeta,RegisterPhaseMeta}`, `filesystemlib.{ProvideFilesystemPhaseMeta,RegisterPhaseMeta}`, `larivcodemirrorlib.{ProvideCodemirrorPhaseMeta,RegisterCodemirrorPhaseMeta}`, `larivtypstlib.{RegisterTypstRoutePhaseMeta,RegisterTypstComponentPhaseMeta}`, and `larivazteclib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `hr_id_cards.default_card_template` | `string` | Written (`SetDefaultCardTemplate`), Read (`DefaultCardTemplate`) | Optional Go `text/template` override used when preferences leave `card_template` blank. |
| `hr_id_cards.default_card_assets` | `*map[string]any` (values `[]byte`) | Seeded (`SeedBus`), Mutated (`AddDefaultCardAsset`), Read (`DefaultCardAssets`) | Extra static assets (e.g., logos) bundled into Typst compilation assets JSON. |
| `db.pg` | `*pgxpool.Pool` | Read (request/preferences time) | Shared PostgreSQL pool for preferences and employee/user/vnode lookups. |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `hr_id_cards` schema migrations v1–v3. |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Mutated (Register) | Mounts 6 route specs (17 total handlers including `/partials` and `/nav`). |
| `web_components` | `*map[string]webcomponents.Component` | Mutated (Register) | Registers `lariv-hr-id-cards-sheet` and `lariv-hr-id-card-preview`. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Authentication guard wrapping all non-public routes. |
| `filesystem.services.open_node` | `filesystem.OpenNodeFunc` | Read (optional, render time) | Probes `PhotographVnodeId` and `SignatureVnodeId`; clears keys returning `ErrMissingBlob`. |
| `hr.services.get_employee` | `hr.GetEmployeeFunc` | Read (request time) | Loads employee rows for single and bulk card generation. |
| `hr.preferences_addons` | Registry (via `hr.RegisterPreferencesAddon`) | Mutated (Register) | Adds the `"hr_id_cards"` (`Order: 500`, `"ID Cards"`) section to HR Preferences. |
| `hr.employee_detail_actions` | Registry (via `hr.RegisterEmployeeDetailAction`) | Mutated (Register) | Adds the `"id_card"` (`Order: 10`) modal button on employee detail headers. |
| `hr.employee_bulk_actions` | Registry (via `hr.RegisterEmployeeBulkAction`) | Mutated (Register) | Adds the `"id_cards"` (`Order: 10`, modal, icon `"id"`) bulk action on employee lists. |

## Surface Area

### HTTP Routes (`routeOwner = "hr_id_cards"`)

`Install` mounts **6 route specs** (**17 total routes**: 5 `GET` × 3 including `_partial` and `_nav`, plus 1 `QUERY` × 2 including `_partial`).

| Route Name | Method | Path | Access | Behavior |
| --- | --- | --- | --- | --- |
| `single_modal` | `GET` | `/dashboard/hr/employees/{id}/id-card` | `users.guards.auth` + `hr.AllowHrPeopleView` + row scope | Renders `SingleIDCardModal` with Typst source, assets JSON, and PASETO `qr_jwt`. |
| `bulk_modal` | `GET` | `/dashboard/hr/id-cards/bulk` | `users.guards.auth` + `hr.AllowHrPeopleView` + row scope | Renders `BulkIDCardsModal` pre-populated with `?id=...` query selections. |
| `bulk_data` | `GET` | `/dashboard/hr/id-cards/bulk-data` | `users.guards.auth` + `hr.AllowHrPeopleView` + row scope | Returns JSON `{layout_template, cards: [{id, employee_code, name, source, assets, qr_jwt}]}`. |
| `employee_picker` / `employee_picker_query` | `GET` / `QUERY` | `/dashboard/hr/id-cards/employees/select` | `users.guards.auth` + `hr.AllowHrPeopleView` + row scope | Paginated (20/page) employee picker searching name, `employee_code`, and email. |
| `public_key` | `GET` | `/hr/id-cards/public-key` | Public | Auto-provisions signing key if absent and returns raw Ed25519 public key bytes (`application/octet-stream`). |

### Migrations & Model

Schema migration registered under `"hr_id_cards"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_hr_id_cards` | Creates schema `hr_id_cards` and singleton table `hr_id_cards.hr_id_card_preferences` (`id bigint PRIMARY KEY`, `created_at`, `updated_at`, `card_template`, `layout_template`, `signing_key`). |
| 2 | `add_signing_key_to_hr_id_card_preferences` | `ADD COLUMN IF NOT EXISTS signing_key text` for upgrading pre-signing-key v1 databases. |
| 3 | `add_signature_vnode_id_to_hr_id_card_preferences` | Adds `signature_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL` and index `idx_hr_id_card_preferences_signature_vnode_id`. |

`Preferences` maps to row `id = 1` of `hr_id_cards.hr_id_card_preferences` and is loaded/saved via `LoadPreferences`, `SavePreferences`, `ParseSigningKeyBase64`, and `EnsureSigningKey`.

### Services & Exported API

`lariv.hr_id_cards` does not publish named `services.*` callbacks; instead it exports helper functions and bus accessors from `plugins/hr_id_cards/lib`:

- **Lifecycle**: `GetPlugin`, `ProvidePhaseMeta`, `RegisterPhaseMeta`, `ProvidePhase`, `RegisterPhase`, `Install`.
- **Bus customization**: `BusNamespace` (`"hr_id_cards"`), `SeedBus`, `SetDefaultCardTemplate`, `DefaultCardTemplate`, `AddDefaultCardAsset`, `DefaultCardAssets`.
- **Templates & signing**: `DefaultIDCardTemplate`, `DefaultLayoutTemplate`, `IDCardFormatHint`, `LayoutFormatHint`, `IDCardContext`, `RenderIDCard`, `RenderIDCardWithQR`, `BuildIDCardPaseto`, `EffectiveLayoutTemplate`.
- **Preferences & keys**: `Preferences`, `ParseSigningKeyBase64`, `LoadPreferences`, `SavePreferences`, `EnsureSigningKey`.

### Typst Templates

Embedded from `plugins/hr_id_cards/lib/templates/`:

- **`id_card.typ.tmpl` (`DefaultIDCardTemplate`)**: Portrait CR80 (`53.98mm × 85.6mm`) Go `text/template` generating two pages (front: header, photo or `PHOTO` placeholder, name, role, `ID`/`Joined`/`Phone`/`Email` rows, footer; back: header, Aztec code or `AZTEC CODE` placeholder, `PresentAddress`, optional `Authorized Signatory` image block when `SignatureVnodeId` is set, return notice). Uses `finance_common` helpers `typst`, `typstStr`, and `vnodeImage`.
- **`id_card_layout.typ.tmpl` (`DefaultLayoutTemplate`)**: Typst sheet layout reading `json("/args.json")` (`cards`, `page_size` defaulting to `"a4"`, `card_margin` defaulting to `"4mm"`, `page_margin` defaulting to `"10mm"`). Measures the first SVG card, compares upright vs. 90°-rotated grid capacity per page, and renders the layout that fits more cards per sheet. (Note: `LayoutFormatHint` mentions `cards`, `card_margin`, and `page_margin`, omitting `page_size`.)

### Web Components & Fragments

- **Web components** (both backed by embedded `lib/js/lariv-hr-id-cards-sheet.js`): `lariv-hr-id-cards-sheet` and `lariv-hr-id-card-preview`.
- **`plugins/hr_id_cards/lib/fragments`**: No `html_frags` entries are registered directly on the global registry; handlers render `templ` components directly (`PreferencesSection`, `SingleIDCardModal`, `DetailButton`, `BulkIDCardsModal`, `EmployeePicker`) with view structs (`PreferencesSectionView`, `SingleCardView`, `BulkModalView`, `PickerRow`, `PickerView`). Includes a Typst paper-size list (`typstPaperSizes`) for the bulk sheet selector.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres or `typst` binary required).

### 1. Inspecting plugin metadata

```go
p := idcards.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("provide:", p.Provide[0].Name)
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.hr_id_cards
version: v0.0.1
fingerprint: 4c9b2e8e-6f4a-4e2c-9a1e-8c7b6d5e4f3a
dependencies: 11
provide: lariv.hr_id_cards.provide
register: lariv.hr_id_cards.register
```

### 2. Overriding the default template and registering assets

```go
app := &core.App{}
idcards.SetDefaultCardTemplate(app, "Hello {{ typst .Name }}")
idcards.AddDefaultCardAsset(app, "logo.png", []byte("png"))

fmt.Println("template:", idcards.DefaultCardTemplate(app))
assets := idcards.DefaultCardAssets(app)
fmt.Println("asset len:", len(assets["logo.png"]))
```

Output:

```text
template: Hello {{ typst .Name }}
asset len: 3
```

### 3. Rendering an ID card context with Typst escaping

```go
email := "asha@example.com"
joined := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
emp := hr.Employee{
	ID:            3,
	UserID:        8,
	EmployeeCode:  "202600008",
	User:          userslib.User{ID: 8, Name: "Asha <Rao>", Phone: pgdb.PhoneNumber("9000000000"), Email: &email},
	DateOfJoining: &joined,
}

data := idcards.IDCardContext(emp, "Vikram", "Engineer", "")
src, _, err := idcards.RenderIDCard(context.Background(), nil, "", data)
fmt.Println("err:", err)
fmt.Println("has escaped name:", strings.Contains(src, `Asha \<Rao\>`))
fmt.Println("has joined date:", strings.Contains(src, `row("Joined", "15/01/2026")`))
fmt.Println("has photo placeholder:", strings.Contains(src, "PHOTO"))
```

Output:

```text
err: <nil>
has escaped name: true
has joined date: true
has photo placeholder: true
```

### 4. Installing migrations, web components, and routes

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
app.SetItem(&routes, "routes")
app.SetItem(&migration.Registry{}, "migrations")
components := map[string]webcomponents.Component{}
app.SetItem(&components, "web_components")
hr.SeedExtensions(app)

err := idcards.Install(app)
pubPath, _ := httplib.Path(app, "hr_id_cards", "public_key")
singlePath, _ := httplib.Path(app, "hr_id_cards", "single_modal", "7")

fmt.Println("err:", err)
fmt.Println("routes:", len(routes))
fmt.Println("components:", len(components))
fmt.Println("public key:", pubPath)
fmt.Println("single modal:", singlePath)
```

Output:

```text
err: <nil>
routes: 17
components: 2
public key: /hr/id-cards/public-key
single modal: /dashboard/hr/employees/7/id-card
```

## Key Design Decisions

- **Template override precedence**: `RenderIDCardWithQR` selects the first non-blank source in order: database `Preferences.CardTemplate` -> bus `hr_id_cards.default_card_template` -> embedded `DefaultIDCardTemplate`. Downstream plugins can brand cards in `Register` without modifying DB rows.
- **Minimal, Ed25519-signed Aztec payload**: `BuildIDCardPaseto` signs a PASETO v4.public token containing only `Code`, `Name`, `Role` (preferring internal `RoleCode` over display `Role`), `Mobile`, and `Email`, omitting sensitive fields such as `Gender` and `DateOfBirth`. The Aztec SVG (`id-card-aztec.svg`) is rendered client-side by `<lariv-aztec>` rather than included in backend `assets` JSON.
- **Superuser-only signing key management**: Only superusers see or update `id_card_signing_key` in HR Preferences. `SavePreferences(..., updateSigningKey=false)` leaves the stored key intact during template/signature updates, and `EnsureSigningKey` lazily generates and persists a valid Ed25519 key if absent or corrupt.
- **Public key endpoint**: `GET /hr/id-cards/public-key` is intentionally unauthenticated and exposes only the Ed25519 public key bytes (`application/octet-stream`) for offline verification. Note that the route registration loop still mounts `_partial` and `_nav` aliases for it alongside the main path.
- **Missing blob graceful fallback**: When `filesystem.services.open_node` returns `filesystem.ErrMissingBlob` for `PhotographVnodeId` or `SignatureVnodeId`, `clearMissingVNode` sets the key to `""` so card generation falls back to the `PHOTO` placeholder / omits the signatory block instead of failing the entire PDF.
- **Employee self-scoping**: Even when a non-superuser holds `hr.AllowHrPeopleView`, `findScopedEmployee` and `employeePicker` restrict access to their own `emp.UserID == actor.UserID` row.
- **Orientation-optimizing sheet layout**: `id_card_layout.typ.tmpl` measures the compiled SVG dimensions once and automatically rotates cards 90° when doing so fits more cards per sheet for the selected paper size and margins.
