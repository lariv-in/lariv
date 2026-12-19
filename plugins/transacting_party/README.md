# `lariv.transacting_party`

`lariv.transacting_party` (`v0.0.1`, fingerprint `7c277483-50aa-40cd-86ec-12a56c829a91`) provides a unified party abstraction wrapping either a company (`companies.companies`) or an individual contact (`contacts.contacts`), enforcing strict 1-of-2 uniqueness in PostgreSQL, exposing 10 bus CRUD/lookup services, and serving picker and creation routes for downstream plugins such as `lariv.crm`.

## Lifecycle & Dependencies

`lariv.transacting_party` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.transacting_party.register`, fingerprint `165021b1-f890-4026-b429-9121f3fc858a`) with no `Provide`, `Run`, or teardown work (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph Deps["Plugin & Phase Dependencies"]
        PG["lariv.pgdb<br/>(provide_pgdb, register_pgdb_config)"]
        MG["lariv.migration<br/>(provide_migration)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_routes)"]
        US["lariv.users<br/>(lariv.users.register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        CO["lariv.companies<br/>(provide, register)"]
        CT["lariv.contacts<br/>(register)"]
        HT["lariv.html_template"]
    end

    R["Register: lariv.transacting_party.register<br/>(Install)"]

    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    CM --> R
    CO --> R
    CT --> R
    HT -.->|"plugin dep"| R

    R --> M["models.lariv.transacting_party +<br/>migration v1 (create_customers)"]
    R --> S["10 transacting_party.services.*<br/>bus functions"]
    R --> UI["3 HTML fragments,<br/>9 mounted routes"]
    R --> AL["transacting_party.access<br/>allowlist"]
```

Plugin dependencies:

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.companies` | `v0.0.1` | `332f61c9-30eb-4840-919e-6ed77db50542` |
| `lariv.contacts` | `v0.0.1` | `d5be0c53-600e-45c9-9299-646209a8d13e` |

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `models.lariv.transacting_party` | `*pgdb.Model` | Written (Register), Read | Column catalog for `transacting_party.transacting_parties` (`DefaultSearchField: "id"`) with optional `company` and `individual` many-to-one relations. |
| `transacting_party.services.create_transacting_party` | `CreateTransactingPartyFunc` | Written (Register) | Validates party choice & remote existence; idempotently finds or creates a row for the company or contact. |
| `transacting_party.services.update_transacting_party` | `UpdateTransactingPartyFunc` | Written (Register) | Re-points an existing transacting party at a different company or contact (rejects claiming another row's party). |
| `transacting_party.services.delete_transacting_party` | `DeleteTransactingPartyFunc` | Written (Register) | Deletes a transacting party by ID (`NotFoundError` if absent). |
| `transacting_party.services.get_transacting_party` | `GetTransactingPartyFunc` | Written (Register) | Loads `TransactingPartyRecord` with resolved `Name`, `Kind` (`"Company"` or `"Contact"`), and `Href`. |
| `transacting_party.services.search_transacting_parties` | `SearchTransactingPartiesFunc` | Written (Register) | Case-insensitive name search sorted by `Name ASC` (limit default `20`, max `50`). |
| `transacting_party.services.list_transacting_parties` | `ListTransactingPartiesFunc` | Written (Register) | Paginated listing (name fast-path or Lucene query) using `ParsePageSize`. |
| `transacting_party.services.list_transacting_parties_query` | `ListTransactingPartiesQueryFunc` | Written (Register) | Same as `list_transacting_parties` with explicit `Sort` via `ListTransactingPartiesParams`; invalid searches return `ValidationError`. |
| `transacting_party.services.require_existing` | `RequireExistingTransactingPartyFunc` | Written (Register) | Verifies a transacting party ID exists; returns `ValidationError` if missing or `<= 0`. |
| `transacting_party.services.display_name` | `TransactingPartyDisplayNameFunc` | Written (Register) | Returns the resolved display name for an ID, or `""` if not found/invalid. |
| `transacting_party.services.detail_href` | `TransactingPartyDetailHrefFunc` | Written (Register) | Resolves `companies.detail` or `contacts.detail` URL for a `TransactingParty`. |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `transacting_party` migration v1 (`create_customers`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts routes (via `httplib.Mount`) and registers HTML fragments (via `httplib.Register`). |
| `users.allowlists` | `*allowlists` | Mutated (Register) | Seeds empty `transacting_party.access` allowlist via `usersLib.SetAllowlist`. |
| `db.pg` | `*pgxpool.Pool` | Read (request/service) | Shared PostgreSQL connection pool. |
| `models.lariv.company` / `models.lariv.contact` | `*pgdb.Model` | Optional read (Register) | Attached as `company` and `individual` relations for Lucene traversal when present on the bus. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route resolution) | Wraps every transacting party route for authentication. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves `(id, role, superuser, ok)` for `transacting_party.access` enforcement. |
| `companies.services.company_display_label` | `CompanyDisplayLabelFunc` | Read (form/redirect) | Looks up company display name for 422 re-renders and `FinishFkeyOrRedirect`. |
| `companies.services.get_company` | `GetCompanyFunc` | Read (create/update) | Verifies company existence before creating/updating a company party. |
| `contacts.services.get_contact` | `GetContactFunc` | Read (create/update/form) | Verifies contact existence and reads contact display name. |

## Surface Area

### Configuration

`lariv.transacting_party` defines no plugin-specific TOML config. Route access is controlled through `AllowAccess` (`"transacting_party.access"`), seeded empty on install (superuser-only until roles are granted via `users.GrantAllowlist` or `users.SetAllowlist`).

### HTTP Routes (`routeOwner = "transacting_party"`)

`installRoutes` mounts 4 route specs (2 `GET`, 1 `QUERY`, 1 `POST`) = **9 total mounted routes** including `/partials/...` for every `GET`/`QUERY` route and `/nav/...` for every `GET` route. Every route is wrapped by `guardedHandler` (requires `users.guards.auth`, then checks `actor.Superuser || usersLib.Allowed(app, AllowAccess, actor.Role)`).

| Route Name(s) | Method(s) | Path | Notes |
| --- | --- | --- | --- |
| `select` / `select_query` | `GET` / `QUERY` | `/dashboard/transacting-parties/pick` | Searchable, paginated picker (`for` or legacy `target_input`, `multi=1`, `q`, `sort`, `page`, `page_size`, `columns`). |
| `create` | `GET` | `/dashboard/transacting-parties/create` | Modal foreign-key creation form with company and contact pickers. |
| `create_submit` | `POST` | `/dashboard/transacting-parties/create` | Validates XOR party choice & remote existence, idempotently creates row, finishes with `webcomponents.FinishFkeyOrRedirect`. |

### Model & Migration (`transacting_party` schema, v1 `create_customers`)

- **Model**: `Model(app)` returns `*pgdb.Model` for `transacting_party.transacting_parties` (`DefaultSearchField: "id"`). Optional `company` (`company_id -> models.lariv.company.id`) and `individual` (`individual_id -> models.lariv.contact.id`) relations are attached at install time when those models exist on the bus, enabling Lucene queries such as `company.name:acme` or `individual.email:x`.
- **Table `transacting_party.transacting_parties`**:
  - `id` (`bigserial PK`), `created_at` (`timestamptz`), `updated_at` (`timestamptz`), `is_individual` (`boolean NOT NULL`), `company_id` (`bigint REFERENCES companies.companies(id) ON DELETE RESTRICT ON UPDATE CASCADE`), `individual_id` (`bigint REFERENCES contacts.contacts(id) ON DELETE RESTRICT ON UPDATE CASCADE`).
  - `CONSTRAINT ck_transacting_parties_party`: enforces `(is_individual AND individual_id IS NOT NULL AND company_id IS NULL) OR (NOT is_individual AND company_id IS NOT NULL AND individual_id IS NULL)`.
  - Partial unique indexes: `ux_transacting_parties_company (company_id) WHERE NOT is_individual` and `ux_transacting_parties_individual (individual_id) WHERE is_individual`.
- **Down migration**: `DROP TABLE IF EXISTS transacting_parties CASCADE`.

### HTML Fragments & Components (`plugins/transacting_party/lib/fragments`)

Registers 3 HTML fragments: `FragDocument` (`lariv.transacting_party.document`), `FragNav` (`lariv.transacting_party.nav`), and `FragBody` (`lariv.transacting_party.body`).

- **Layout components**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ErrorPage`.
- **Page & form components**: `PickerPage`, `TransactingPartyForm`.
- **Helpers & view types**: `Child`, `Fail`, `WithPage`, `PageFrom`, `Page`, `Crumb`, `SidebarView`, `SidebarSection`, `SidebarItem`, `TransactingPartyRow`, `PickerView`, `FormView`.

### Exported Go API (`plugins/transacting_party/lib`)

- **Lifecycle & helpers**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`, `AllowAccess`, `Model`, `ParsePageSize`.
- **Types & errors**: `TransactingParty`, `TransactingPartyRecord`, `TransactingPartyWrite`, `ListTransactingPartiesParams`, `ValidationError`, `NotFoundError`, `ForbiddenError`.
- **Service type aliases**: `CreateTransactingPartyFunc`, `UpdateTransactingPartyFunc`, `DeleteTransactingPartyFunc`, `GetTransactingPartyFunc`, `SearchTransactingPartiesFunc`, `ListTransactingPartiesFunc`, `ListTransactingPartiesQueryFunc`, `RequireExistingTransactingPartyFunc`, `TransactingPartyDisplayNameFunc`, `TransactingPartyDetailHrefFunc`.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Validating table page sizes

```go
for _, raw := range []string{"", "12", "25", "50", "100", "13", "abc"} {
	fmt.Printf("%q -> %d\n", raw, tplib.ParsePageSize(raw))
}
```

Output:

```text
"" -> 12
"12" -> 12
"25" -> 25
"50" -> 50
"100" -> 100
"13" -> 12
"abc" -> 12
```

### 2. Installing the model, routes, fragments, and services in memory

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
frags := map[string]httplib.HTMLFrag{}
app.SetItem(&routes, "routes")
app.SetItem(&frags, "html_frags")
app.SetItem(&migrationlib.Registry{}, "migrations")

if err := tplib.Install(app); err != nil {
	fmt.Println("error:", err)
	return
}
model, err := tplib.Model(app)
fmt.Println("model:", model.Schema+"."+model.Table, "err:", err)
fmt.Println("mounted routes:", len(routes))
fmt.Println("registered fragments:", len(frags))
```

Output:

```text
model: transacting_party.transacting_parties err: <nil>
mounted routes: 9
registered fragments: 3
```

### 3. Inspecting plugin metadata

```go
p := tplib.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("deps:", len(p.Dependencies))
```

Output:

```text
name: lariv.transacting_party
version: v0.0.1
fingerprint: 7c277483-50aa-40cd-86ec-12a56c829a91
deps: 9
```

## Key Design Decisions

- **Database-enforced XOR party identity**: The `ck_transacting_parties_party` check constraint guarantees every row points to *either* a company or a contact matching `is_individual`, while partial unique indexes guarantee at most one transacting party per company or contact.
- **Idempotent race-safe creation**: `createForParty` checks for an existing row before inserting and catches PostgreSQL unique-violation errors (`23505`) to re-read and return the winner's ID under concurrent creation.
- **Optional Lucene relations**: `attachRelation` links `company` and `individual` only when `models.lariv.company` / `models.lariv.contact` are already registered on the bus, so the plugin still installs cleanly in isolated unit tests without those models.
- **Name search fast-path vs. Lucene fallback**: `listTransactingParties` routes bare text or a single `name:...` token (`extractNameNeedle`) directly to a case-insensitive `LIKE` filter against the coalesced company/contact name; complex queries are compiled through `model.EvaluateLuceneQuery` with `shiftPlaceholders`. `searchTransactingParties` passes a `nil` model to use the name path exclusively and clamps limits to `[1, 50]`.
- **Fail-closed allowlist & 422 modal replacement**: `transacting_party.access` starts empty (superuser-only until roles are granted). `renderPage` wraps `page.Modal` in `<lariv-modal>` only on partial `GET` fetches, and `createSubmit` converts non-500 errors to HTTP `422` so `<lariv-form>` replaces itself in place while preserving selected display labels.
- **Exact `QUERY` body handling**: `requestValues` reads RFC 10008 `QUERY` bodies up to `10 MiB` (`url.ParseQuery` or `multipart/form-data`) and fills only missing keys from URL query parameters.
- **Shared page-size allowlist**: `ParsePageSize` accepts only `{12, 25, 50, 100}` (default `12`) so server queries always match the `<lariv-table>` control.
