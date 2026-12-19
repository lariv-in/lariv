# `lariv.companies`

`lariv.companies` (`v0.0.1`, fingerprint `332f61c9-30eb-4840-919e-6ed77db50542`) manages company records (`companies.companies`), GST place-of-supply parsing and formatting helpers, Typst invoice address formatting, bus-published CRUD/search services, ordered `after_create` hooks, and role-gated HTML list/picker/CRUD UI routes and fragments.

## Lifecycle & Dependencies

`lariv.companies` runs a `Provide` phase (`ProvideCompaniesPhaseMeta`, `lariv.companies.provide`, fingerprint `8037bef5-4f1b-4c0a-ba26-58af60eebc11`) that seeds the `companies.after_create` hook map (and deletes the `"companies"` bus namespace on `End`), followed by a `Register` phase (`RegisterPhaseMeta`, `lariv.companies.register`, fingerprint `5a67685b-acfd-4230-9cfc-8bd9a4190a22`) that installs the model, migrations, services, fragments, routes, and dashboard tile (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph Deps["Plugin & Phase Dependencies"]
        HT["lariv.html_template<br/>(plugin dep)"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_routes)"]
        US["lariv.users<br/>(register)"]
        DB["lariv.dashboard<br/>(provide, register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        FS["lariv.filesystem<br/>(provide, register)"]
        BA["lariv.bank_accounts<br/>(register)"]
    end

    P["Provide: lariv.companies.provide<br/>(SeedExtensions)"]
    R["Register: lariv.companies.register<br/>(Install)"]

    P --> R
    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    DB --> R
    CM --> R
    FS --> R
    BA --> R
    HT -.->|"plugin dep"| R

    subgraph Installed["Registered on core.App"]
        M["models.lariv.company &<br/>migrations v1–v3"]
        S["companies.services.* &<br/>companies.after_create"]
        RT["25 routes (11 specs + /partials, /nav),<br/>AllowAccess (companies.access)"]
        UI["3 HTML fragments &<br/>dashboard.apps.lariv.companies"]
    end

    R --> M
    R --> S
    R --> RT
    R --> UI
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
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |
| `lariv.bank_accounts` | `v0.0.1` | `59165b39-004a-446d-a5f0-9da3f956fdcb` |

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `companies.after_create` | `*map[string]any` | Written (Provide), Read (Create) | Extension map of `AfterCreateFunc` hooks invoked synchronously in sorted key order after company creation. |
| `companies.services.create_company` | `CreateCompanyFunc` | Written (Register) | Validates name, inserts a row, runs `after_create` hooks, and returns any hook error. |
| `companies.services.update_company` | `UpdateCompanyFunc` | Written (Register) | Validates positive ID and non-blank name, then updates `companies.companies`. |
| `companies.services.delete_company` | `DeleteCompanyFunc` | Written (Register) | Validates positive ID and deletes the row (returns `NotFoundError` if missing). |
| `companies.services.get_company` | `GetCompanyFunc` | Written (Register) | Loads one company by positive ID (`NotFoundError` if absent). |
| `companies.services.search_companies` | `SearchCompaniesFunc` | Written (Register) | Case-insensitive substring search over `name`, `email`, and `city` (`id DESC`; limit default `20`, max `50`). |
| `companies.services.company_display_label` | `CompanyDisplayLabelFunc` | Written (Register) | Returns the company's `name` by ID, or `("", nil)` when `id <= 0` or missing. |
| `companies.services.formatted_address_for_typst` | `FormattedAddressForTypstFunc` | Written (Register) | Formats a `Company` address for Typst invoice templates (` \ ` separator). |
| `models.lariv.company` | `*pgdb.Model` | Written (Register), Read | Column catalog for `companies.companies` (`DefaultSearchField: "name"`). |
| `dashboard.apps.lariv.companies` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "lariv.companies"`, `VerboseName: "Companies"`, `Route: "GET /dashboard/companies"`, `Icon: "building"`, `Roles: [RoleAdmin]`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `companies` migrations v1–v3. |
| `users.allowlists` | `*allowlists` | Mutated (Register) | Seeds `AllowAccess` (`"companies.access"`) with `[users.RoleAdmin]`. |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts routes via `httplib.Mount` and registers `FragDocument`, `FragNav`, and `FragBody`. |
| `db.pg` | `*pgxpool.Pool` | Read (request/service time) | Shared PostgreSQL pool for all queries and FK label lookups. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route resolution) | Auth middleware wrapping every route. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves `(userID, role, superuser, ok)` for `AllowAccess` checks. |
| `filesystem.file_select` / `bank_accounts.select` | Route keys | Optional read (form render) | Resolved via `httplib.Path` to populate foreign-key picker hrefs (`?for=logo`, `?for=bank_account`). |

## Surface Area

### HTTP Routes (`routeOwner = "companies"`)

`installRoutes` mounts 11 route specs (25 total routes including `/partials/...` for all 8 `GET`/`QUERY` routes and `/nav/...` for all 6 `GET` routes). Every route is wrapped by `users.guards.auth` and checks `roleAllowed` (superuser or `users.Allowed(app, "companies.access", actor.Role)`, returning HTTP `401` if unauthenticated and `403` if disallowed).

| Route Name | Method | Path | Handler |
| --- | --- | --- | --- |
| `list` / `list_query` | `GET` / `QUERY` | `/dashboard/companies` | Paginated, sortable, column-filtered Lucene table (`storage-key="companies-list"`) |
| `create` / `create_submit` | `GET` / `POST` | `/dashboard/companies/create` | Create form (modal on partial `GET`) and submit with `FinishFkeyOrRedirect` |
| `select` / `select_query` | `GET` / `QUERY` | `/dashboard/companies/pick` | Foreign-key picker modal table (`storage-key="companies-picker"`; supports `for`/`target_input`, `multi=1`) |
| `detail` | `GET` | `/dashboard/companies/{id}` | Company detail view with formatted GST state, logo label, and bank account label |
| `edit` / `edit_submit` | `GET` / `POST` | `/dashboard/companies/{id}/edit` | Edit form (modal on partial `GET`) and submit |
| `delete` / `delete_submit` | `GET` / `POST` | `/dashboard/companies/{id}/delete` | Delete confirmation (modal on partial `GET`) and submit |

### Model & Migrations (`companies` schema)

- **Model**: `Model(app)` returns `*pgdb.Model` for `companies.companies` (`DefaultSearchField: "name"`).
- **Columns**: `id` (`bigserial PK`), `created_at` (`timestamptz`), `updated_at` (`timestamptz`), `name` (`text NOT NULL`), `address_line_1`, `address_line_2`, `city`, `pincode`, `state`, `website`, `gstin`, `cin`, `pan`, `phone`, `email` (`text`), `logo_vnode_id` (`bigint` FK → `filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE SET NULL`), `bank_account_id` (`bigint` FK → `bank_accounts.bank_accounts(id) ON UPDATE CASCADE ON DELETE SET NULL`).
- **Migrations**:
  - v1 `create_companies`: enables `pg_trgm` in `public`, creates `companies`, and adds GIN trigram indexes on `name`, `email`, and `city` (`public.gin_trgm_ops`). `Down` drops `company_user_prefs`, `company_memberships`, and `companies`.
  - v2 `company_logo_and_bank_account`: adds `logo_vnode_id` and `bank_account_id` columns and B-tree indexes (`idx_companies_logo_vnode_id`, `idx_companies_bank_account_id`).
  - v3 `drop_company_memberships_and_prefs`: drops legacy `company_user_prefs` and `company_memberships` tables so companies are globally visible to allowed roles. `Down` recreates both tables and their indexes.

### Exported Go API (`plugins/companies/lib`)

- **Lifecycle**: `GetPlugin`, `ProvideCompaniesPhaseMeta`, `RegisterPhaseMeta`, `ProvideCompaniesPhase`, `RegisterPhase`, `Install`, `SeedExtensions`.
- **Model & Errors**: `Company`, `CompanyWrite`, `Model`, `ValidationError` (422), `NotFoundError` (404), `ForbiddenError` (403).
- **GST & Address Helpers**: `StateChoice`, `GSTStateChoices` (38 entries), `ParseState`, `DropdownValue`, `GSTStateCode`, `StateWithCode`, `Company.FormattedAddressForTypst`.
- **Bus & Access**: `AllowAccess` (`"companies.access"`), `AfterCreateFunc`, `CreateCompanyFunc`, `UpdateCompanyFunc`, `DeleteCompanyFunc`, `GetCompanyFunc`, `SearchCompaniesFunc`, `CompanyDisplayLabelFunc`, `FormattedAddressForTypstFunc`.

### HTML Fragments & Views (`plugins/companies/lib/fragments`)

- **Fragment names**: `FragDocument` (`"lariv.companies.document"`), `FragNav` (`"lariv.companies.nav"`), `FragBody` (`"lariv.companies.body"`).
- **View structs & helpers**: `Page`, `Crumb`, `SidebarView`, `SidebarSection`, `SidebarItem`, `CompanyRow`, `SortHeader`, `ListView`, `PickerView`, `DetailView`, `SelectOption`, `FormView`, `DeleteView`, `WithPage`, `PageFrom`, `Child`, `Fail`.
- **Templ components**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ErrorPage`, `ListPage`, `PickerPage`, `DetailPage`, `CompanyForm`, `DeleteConfirm`.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Parsing and normalizing GST state inputs

```go
blank, err := companieslib.ParseState("   ")
fmt.Println("blank:", blank, err)

for _, raw := range []string{"07", "Karnataka", "odisha", "27 — MAHARASHTRA"} {
	code, err := companieslib.ParseState(raw)
	fmt.Printf("%q -> %q (%v)\n", raw, *code, err)
}

_, err = companieslib.ParseState("Atlantis")
fmt.Println("unknown:", err)
```

Output:

```text
blank: <nil> <nil>
"07" -> "7" (<nil>)
"Karnataka" -> "29" (<nil>)
"odisha" -> "21" (<nil>)
"27 — MAHARASHTRA" -> "27" (<nil>)
unknown: select a state from the list
```

### 2. Formatting states for detail views

```go
fmt.Println(companieslib.StateWithCode("Karnataka", ""))
fmt.Println(companieslib.StateWithCode("07", ""))
fmt.Println(companieslib.StateWithCode("odisha", ""))
fmt.Println(companieslib.StateWithCode("Custom Place", "27ABCDE1234F1Z5"))
fmt.Println(companieslib.StateWithCode("Custom Place", "not-a-gstin"))
```

Output:

```text
29 — KARNATAKA
7 — DELHI
21 — ORISSA
Custom Place (27)
Custom Place
```

### 3. Extracting two-digit GST state codes

```go
for _, raw := range []string{"Karnataka", "7", "27ABCDE1234F1Z5", "25ABCDE1234F1Z5", ""} {
	code, ok := companieslib.GSTStateCode(raw)
	fmt.Printf("%q -> (%q, %v)\n", raw, code, ok)
}
```

Output:

```text
"Karnataka" -> ("29", true)
"7" -> ("07", true)
"27ABCDE1234F1Z5" -> ("27", true)
"25ABCDE1234F1Z5" -> ("25", true)
"" -> ("", false)
```

### 4. Normalizing dropdown values

```go
fmt.Println(companieslib.DropdownValue(" maharashtra "))
fmt.Println(companieslib.DropdownValue("Custom"))
```

Output:

```text
27
Custom
```

### 5. Formatting addresses for Typst invoice templates

```go
line1 := "12 MG Road"
city := "Bengaluru"
state := "Karnataka"
c := companieslib.Company{
	AddressLine1: &line1,
	City:         &city,
	State:        &state,
}
fmt.Println(c.FormattedAddressForTypst())
```

Output:

```text
12 MG Road \ Bengaluru \ 29 — KARNATAKA
```

### 6. Seeding the `after_create` extension map

```go
app := &core.App{}
companieslib.SeedExtensions(app)

hooks, ok := app.GetItem[*map[string]any]("companies", "after_create")
fmt.Println("seeded:", ok && hooks != nil, "len:", len(*hooks))
```

Output:

```text
seeded: true len: 0
```

## Key Design Decisions

- **Global company visibility**: Migration v3 dropped `company_memberships` and `company_user_prefs`; every role passing `companies.access` (admin and superuser by default, unassigned excluded) sees and manages all companies.
- **No-import bus services & sorted hooks**: CRUD, search, display-label, and Typst address helpers are published under `companies.services.*` as function type aliases. `companies.after_create` is seeded during `Provide` and runs synchronously in lexicographical key order so downstream hooks execute deterministically. On HTTP create, hook errors are logged without failing the redirect/picker completion; via `companies.services.create_company`, hook errors are returned to the caller.
- **GST place-of-supply normalization**: `GSTStateChoices` stores unpadded codes (`"1"`–`"9"` for single-digit states) and omits retired codes (such as 25 and 28). `ParseState` accepts codes (padded or unpadded), labels, state names, and common aliases (`ODISHA`, `PONDICHERRY`, `ANDAMAN AND NICOBAR ISLANDS`). `GSTStateCode` returns two-digit zero-padded codes and falls back to the first two consecutive ASCII digits of a GSTIN or legacy string.
- **Direct cross-schema FK labels**: `vnodeLabel` calls `filesystem.decode_label(path)` on `filesystem.filesystem_nodes`, and `bankAccountLabel` joins `bank_accounts.bank_accounts` with `bank_accounts.banks` directly via `db.pg`, returning `""` on errors or missing rows.
- **Picker target preservation**: `withCompanyPickers` appends `?for=logo` and `?for=bank_account` to foreign-key picker hrefs so selection writes back to the right form input. `createSubmit` preserves `?for=...` via `webcomponents.WithFor` on 422 re-renders and finishes via `FinishFkeyOrRedirect`.
- **Modal wrapping & `Cache-Control: no-store`**: `renderPage` always sets `Cache-Control: no-store`, goes through `HTMLFragHandler` for HTTP 200, and renders directly for non-200 responses so 422 reaches the client. `<lariv-modal>` wrapping applies only on partial `GET` fetches so 422 `POST` errors never double-wrap the modal.
- **Bounded `QUERY` body & placeholder shifting**: `queryBodyValues` reads up to `10 MiB` of multipart or URL-encoded body, and `requestValues` merges URL query params only when absent from the body. `listCompanies` embeds the Lucene subquery via `shiftPlaceholders` and whitelists sort columns with `NULLS LAST` and `id` tie-breakers.
- **Phone country fallback**: `parseOptionalPhone` uses `pgdb.DefaultPhoneCountry()` and falls back to `"IN"` when empty.
- **Non-200 vs 200 search error handling**: On Lucene `ValidationError`, both `listPage` and `selectPage` return HTTP `422` with the error message rendered.
