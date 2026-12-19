# `lariv.finance_transacting_parties`

`lariv.finance_transacting_parties` (`v0.0.1`, fingerprint `b7a3ca88-cca3-4d66-8d8d-40dc156e8d82`) provides the Accounting-scoped UI for transacting parties (list, detail, and journal views), extension slots where peer plugins contribute journal sections and party sidebar links, the `party_chrome` navigation service, and protected Excel (`statement.xlsx`) exports aggregating posted invoices and payments.

Unlike `lariv.finance_taxes` and `lariv.finance_products`, this plugin defines **no** database migration, **no** `pgdb.Model`, and **no** `dashboard.AppTile`.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    subgraph External["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        CM["lariv.codemirror<br/>(provide, register)"]
        CO["lariv.companies<br/>(provide, register)"]
        CT["lariv.contacts<br/>(register)"]
        TP["lariv.transacting_party<br/>(register)"]
        FA["lariv.finance_accounts<br/>(provide, register)"]
    end

    subgraph P["Provide Stage"]
        PP["lariv.finance_transacting_parties.provide<br/>(SeedExtensions)"]
    end

    subgraph R["Register Stage"]
        RR["lariv.finance_transacting_parties.register<br/>(Install)"]
    end

    subgraph Installed["Registered on core.App"]
        EXT["journal_sections &<br/>sidebar_items maps"]
        S["finance_transacting_parties.services.party_chrome"]
        F["3 html_frags"]
        RT["14 routes (5 specs +<br/>/partials, /nav) & AllowAccess"]
        SB["finance_accounts.sidebar_items<br/>[\"transacting_parties\"] (Order 40)"]
    end

    PP --> EXT
    PP --> RR
    PG --> RR
    HS --> RR
    WC --> RR
    US --> RR
    CM --> RR
    CO --> RR
    CT --> RR
    TP --> RR
    FA --> RR
    RR --> S
    RR --> F
    RR --> RT
    RR --> SB
```

Phase metadata exported from `plugins/finance_transacting_parties/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.finance_transacting_parties.provide` | Provide | `d35cb7ed-642b-4724-8999-5a8deb993a32` |
| `RegisterPhaseMeta` | `lariv.finance_transacting_parties.register` | Register | `5ff35527-38bd-4ece-9157-2cde4cf4f878` |

`ProvidePhase.Begin` calls `SeedExtensions(app)`; `ProvidePhase.End` deletes the top-level `"finance_transacting_parties"` key from the bus. `RegisterPhase.Begin` calls `Install(app)`; `RegisterPhase.End` is a no-op.

Plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |
| `lariv.companies` | `v0.0.1` | `332f61c9-30eb-4840-919e-6ed77db50542` |
| `lariv.contacts` | `v0.0.1` | `d5be0c53-600e-45c9-9299-646209a8d13e` |
| `lariv.transacting_party` | `v0.0.1` | `7c277483-50aa-40cd-86ec-12a56c829a91` |
| `lariv.formula` | `v0.0.1` | `77541b17-aa69-46ac-9b37-58c00ad6857b` |
| `lariv.finance_common` | `v0.0.1` | `ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9` |
| `lariv.finance_accounts` | `v0.0.1` | `aead75db-d96a-4b23-aa6b-258a52e758b9` |

`RegisterPhaseMeta` declares 16 phase dependencies: `ProvidePhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `companieslib.ProvideCompaniesPhaseMeta`, `companieslib.RegisterPhaseMeta`, `contactslib.RegisterPhaseMeta`, `transactingpartylib.RegisterPhaseMeta`, `financeaccountslib.ProvidePhaseMeta`, and `financeaccountslib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (optional, XLSX) | Loads company/contact header details for Excel statements; falls back to `partyName` only when absent. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Wraps every mounted route to enforce authenticated sessions. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request) | Resolves the effective `users.Actor` on each request. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Seeds `finance_transacting_parties.access` (`AllowAccess`) empty (fail-closed except superusers). |
| `transacting_party.services.list_transacting_parties_query` | `party.ListTransactingPartiesQueryFunc` | Read (list, preferred) | Paginated/sorted/filtered party listing. |
| `transacting_party.services.list_transacting_parties` | `party.ListTransactingPartiesFunc` | Read (list, fallback) | Legacy listing service used if the query variant is unregistered. |
| `transacting_party.services.get_transacting_party` | `party.GetTransactingPartyFunc` | Read (detail/journal/XLSX/chrome) | Loads one party's summary record and detail href. |
| `finance_accounts.sidebar_items` | `*map[string]any` | Read, Mutated (`transacting_parties`) | Registers `transacting_parties` (`Order: 40`, `Icon: "user-circle"`, `External: true`) and reads all entries to build the Accounting sidebar. |
| `finance_accounts.services.default_currency_format` | `financeaccounts.DefaultCurrencyFormatFunc` | Read (optional, journal/XLSX) | Supplies currency symbol and `MinorUnit` (defaults to `2` with blank symbol). |
| `finance_invoices.services.statement_entries` | `StatementEntriesFunc` | Read (optional, journal/XLSX) | Contributes posted invoice rows for the party. |
| `finance_payments.services.statement_entries` | `StatementEntriesFunc` | Read (optional, journal/XLSX) | Contributes posted payment rows for the party. |
| `finance_transacting_parties.journal_sections` | `*map[string]any` | Seeded (Provide), Read | Extension slot for `JournalSection` HTML blocks rendered on the Journal page, sorted by `(Order, Key)`. |
| `finance_transacting_parties.sidebar_items` | `*map[string]any` | Seeded (Provide), Read | Extension slot for `TransactingPartySidebarLink` entries added beneath `Detail` and `Journal`, sorted by `(Order, Key)`. |
| `finance_transacting_parties.services.party_chrome` | `PartyChromeFunc` | Written (Register) | Returns breadcrumbs and stacked sidebar sections so peer plugins render inside the party's navigation chrome. |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 14 routes and registers 3 HTML fragments. |

## Surface Area

### HTTP Routes (`routeOwner = "finance_transacting_parties"`)

`installRoutes` mounts **5 route specs** (**14 total handlers**: 4 `GET` × 3 including `_partial`/`_nav`, and 1 `QUERY` × 2 including `_partial`). Every route is wrapped by `users.guards.auth` and checks `actor.Superuser || usersLib.Allowed(a, AllowAccess, actor.Role)` (`401` if unauthenticated, `403` if forbidden).

| Route Name | Method | Path | Handler |
| --- | --- | --- | --- |
| `list` / `list_query` | `GET` / `QUERY` | `/dashboard/finance/transacting-parties` | `listPage` |
| `detail` | `GET` | `/dashboard/finance/transacting-parties/{id}` | `detailPage` |
| `journal` | `GET` | `/dashboard/finance/transacting-parties/{id}/journal` | `journalPage` |
| `statement_xlsx` | `GET` | `/dashboard/finance/transacting-parties/{id}/statement.xlsx` | `statementXLSX` |

### Models & Migrations

None. Header details for Excel statements query `transacting_party.transacting_parties` left-joined with `companies.companies` and `contacts.contacts`.

### Services & Exported API (`plugins/finance_transacting_parties/lib`)

- **Lifecycle**: `GetPlugin`, `SeedExtensions`, `Install`, `ProvidePhaseMeta`, `RegisterPhaseMeta`, `ProvidePhase`, `RegisterPhase`.
- **Allowlist**: `AllowAccess` (`"finance_transacting_parties.access"`).
- **Extension & Statement Types**: `JournalSection`, `TransactingPartySidebarLink`, `StatementKind` (`StatementInvoice`, `StatementPayment`), `StatementEntry`, `StatementEntriesFunc`.
- **Chrome Service Types**: `ChromeCrumb`, `ChromeItem`, `ChromeSection`, `PartyChrome`, `PartyChromeFunc`.

### HTML Fragments (`plugins/finance_transacting_parties/lib/fragments`)

Registers 3 HTML fragments: `FragDocument` (`"lariv.finance_transacting_parties.document"`), `FragNav` (`"lariv.finance_transacting_parties.nav"`), and `FragBody` (`"lariv.finance_transacting_parties.body"`). Exports `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ListPage`, `DetailPage`, `JournalPage`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `TransactingPartyRow`, `SortHeader`, `ListView`, `DetailView`, `JournalSectionHTML`, `JournalView`).

### Excel Statement Export (`statement.xlsx`)

Generates a single-sheet (`"Statement"`), protected workbook using `excelize`:

- Header block: merged `A1:F1` title (`"Statement"`), `Customer`, `Kind` (`Company` or `Contact`), optional non-empty `Address`/`Phone`/`Email`/`GSTIN`/`PAN`/`CIN`/`Website`, and `Generated at` formatted in `users.CtxTZ` (fallback `"Asia/Kolkata"`, then `UTC`).
- Columns: `Sr. No.`, `Item Number`, `Date` (`dd/mm/yyyy`), `Type` (`Invoice` / `Payment`), `Remarks`, `Amount` (`#,##0` or `#,##0.00...` clamped to `[0, 6]` decimal places from `default_currency_format`).
- Summary rows: `Total Invoices`, `Total Payments`, `Net Balance` (`Invoices - Payments`).
- Filename: `<sanitized_name>_<id>_<YYYYMMDD_HHMMSS>.xlsx` (UTC timestamp; defaults slug to `"transacting_party"` if sanitized name is empty).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := ftplib.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("provide:", p.Provide[0].Name)
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.finance_transacting_parties
version: v0.0.1
fingerprint: b7a3ca88-cca3-4d66-8d8d-40dc156e8d82
dependencies: 12
provide: lariv.finance_transacting_parties.provide
register: lariv.finance_transacting_parties.register
```

### 2. Seeding extensions and installing routes, fragments, chrome service, and sidebar entry

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)

ftplib.SeedExtensions(app)
err := ftplib.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "transacting_parties")
_, hasChrome := app.GetItem[ftplib.PartyChromeFunc]("finance_transacting_parties", "services", "party_chrome")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("party_chrome:", hasChrome)
fmt.Println("sidebar:", sidebar.Key, sidebar.Label, sidebar.Order, sidebar.External)
fmt.Println("allow admin/superuser:",
	userslib.Allowed(app, ftplib.AllowAccess, userslib.RoleAdmin),
	userslib.Allowed(app, ftplib.AllowAccess, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 14
fragments: 3
party_chrome: true
sidebar: transacting_parties Transacting parties 40 true
allow admin/superuser: false true
```

### 3. Building party-scoped navigation chrome for peer plugins

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
app.SetItem(party.GetTransactingPartyFunc(func(_ context.Context, id int64) (party.TransactingPartyRecord, error) {
	return party.TransactingPartyRecord{ID: id, Name: "Acme Corp", Kind: "Company"}, nil
}), "transacting_party", "services", "get_transacting_party")

ftplib.SeedExtensions(app)
_ = ftplib.Install(app)
app.SetItem(ftplib.TransactingPartySidebarLink{
	Key:   "invoices",
	Title: "Invoices",
	Order: 50,
	Href:  func(_ *core.App, id int64) string { return fmt.Sprintf("/dashboard/finance/transacting-parties/%d/journal/invoices", id) },
}, "finance_transacting_parties", "sidebar_items", "invoices")

chromeFn, _ := app.GetItem[ftplib.PartyChromeFunc]("finance_transacting_parties", "services", "party_chrome")
chrome, err := chromeFn(context.Background(), 7, "invoices", "Invoices")
fmt.Println("err:", err)
fmt.Println("name:", chrome.Name)
fmt.Println("last crumb:", chrome.Crumbs[len(chrome.Crumbs)-1].Label)
fmt.Println("section:", chrome.Sections[0].Title)
for _, it := range chrome.Sections[0].Items {
	fmt.Printf("- %s active=%v href=%s\n", it.Title, it.Active, it.Href)
}
```

Output:

```text
err: <nil>
name: Acme Corp
last crumb: Invoices
section: Transacting party: Acme Corp
- Detail active=false href=/dashboard/finance/transacting-parties/7
- Journal active=false href=/dashboard/finance/transacting-parties/7/journal
- Invoices active=true href=/dashboard/finance/transacting-parties/7/journal/invoices
```

## Key Design Decisions

- **Fail-closed allowlist**: `installRoutes` seeds `finance_transacting_parties.access` (`AllowAccess`) with `nil`, so only superusers can access these routes until a deployment explicitly grants roles.
- **No-import peer extensibility**: Peer plugins (`finance_invoices`, `finance_payments`, etc.) plug into the Journal page via `journal_sections`, add party sidebar links via `sidebar_items`, contribute statement rows via optional `statement_entries` services, and wrap their own party-scoped pages via `party_chrome`.
- **Two-stage lifecycle for extension seeding**: `ProvidePhase` runs `SeedExtensions` before sibling plugins' `Register` phases so extension maps exist before peers register entries.
- **Protected, sanitized Excel output**: `writeStatementWorkbook` strips XML-invalid control characters and truncates cells to Excel's 32,767-character limit (`sanitizeXLSXString`), clamps currency decimal places to `[0, 6]`, sorts rows stably by date → `Invoice` before `Payment` → item number, stores date cells at UTC midnight derived from the request timezone (`users.CtxTZ`, fallback `"Asia/Kolkata"`), and enables sheet protection so Excel opens statements read-only.
- **Graceful absence of `db.pg` and peer services**: If `db.pg` is absent during XLSX generation, `buildTransactingPartyStatementXLSX` uses `partyHeader{Name: partyName}`. Missing `statement_entries` or `default_currency_format` services default to empty rows / 2 decimal places.
- **Inline search validation errors**: `queryParties` prefers `list_transacting_parties_query` over `list_transacting_parties` and converts `party.ValidationError` into an inline error message rendered with HTTP `200` rather than a `500` error. Requests past the last page clamp back to the last page and re-query.
- **Strict `QUERY` body isolation**: Unlike `finance_taxes` and `finance_products`, `requestValues` in `finance_transacting_parties` returns only the parsed RFC 10008 `QUERY` body (bounded to `1 MiB` per body/multipart part) without merging URL query parameters unless body parsing fails.
- **No `dashboard` tile or own tables**: The plugin acts as a pure Accounting view and aggregation layer over `lariv.transacting_party`, registered under the Accounting sidebar (`Order: 40`) with breadcrumb root `/dashboard/finance`.
