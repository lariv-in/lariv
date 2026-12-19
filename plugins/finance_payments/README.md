# `lariv.finance_payments`

`lariv.finance_payments` (`v0.0.1`, fingerprint `bc83ea11-b0e2-45fb-83bc-40abb6a4b81b`) provides payment persistence, template-driven journal line suggestion with withholding tax evaluation, deletion hook registries, customer statement entries, Accounting and transacting-party sidebar/journal add-ons, a `pgdb` model and migration, guarded HTTP routes (list, modal create, detail, and party-scoped payments), and HTML fragments.

## Lifecycle & Dependencies

`lariv.finance_payments` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.finance_payments.register`, fingerprint `aaa3be47-52de-41bb-9b50-2a61cb7bb4b3`) with no `Provide` phase. `RegisterPhase.Begin` calls `Install`; `RegisterPhase.End` is a no-op.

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
        TP["lariv.transacting_party<br/>(register)"]
        FA["lariv.finance_accounts<br/>(provide, register)"]
        FT["lariv.finance_taxes<br/>(register)"]
        FP["lariv.finance_transacting_parties<br/>(provide, register)"]
    end

    subgraph R["Register"]
        IR["lariv.finance_payments.register<br/>(Install)"]
        IMI["installMigration (v1)"]
        IM["installModels (1 pgdb.Model)"]
        IS["installServices (5 services)"]
        IF["installFragments (3 html_frags)"]
        IRT["installRoutes (7 specs / 17 handlers)"]
        IA["Accounting sidebar & preferences addon,<br/>delete hooks, source_docs handler,<br/>party sidebar & journal section,<br/>dashboard addon tile"]
    end

    PG --> IR
    MG --> IR
    HS --> IR
    WC --> IR
    US --> IR
    DB --> IR
    CM --> IR
    TP --> IR
    FA --> IR
    FT --> IR
    FP --> IR
    IR --> IMI --> IM --> IS --> IF --> IRT --> IA
```

Plugin dependencies (`GetPlugin().Dependencies`, 14):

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
| `lariv.transacting_party` | `v0.0.1` | `7c277483-50aa-40cd-86ec-12a56c829a91` |
| `lariv.formula` | `v0.0.1` | `77541b17-aa69-46ac-9b37-58c00ad6857b` |
| `lariv.finance_common` | `v0.0.1` | `ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9` |
| `lariv.finance_accounts` | `v0.0.1` | `aead75db-d96a-4b23-aa6b-258a52e758b9` |
| `lariv.finance_taxes` | `v0.0.1` | `9559bb24-fe18-4ee4-a0a2-2c912eb1f31a` |
| `lariv.finance_transacting_parties` | `v0.0.1` | `b7a3ca88-cca3-4d66-8d8d-40dc156e8d82` |

`RegisterPhaseMeta` declares 18 phase dependencies: `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `transactingpartylib.RegisterPhaseMeta`, `financeaccountslib.ProvidePhaseMeta`, `financeaccountslib.RegisterPhaseMeta`, `financetaxeslib.RegisterPhaseMeta`, `financetransactingpartieslib.ProvidePhaseMeta`, and `financetransactingpartieslib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Read (request / services / regen / `LoadLabel`) | Shared PostgreSQL pool for payment queries, template reads, and preference rendering. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (Register / route build) | Wraps every mounted route to enforce authenticated sessions. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves the effective `users.Actor` on each request. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Initializes `finance_payments.access` empty (`nil`, superuser-only until granted). |
| `finance_payments.services.suggest_payment_lines` | `SuggestPaymentLinesFunc` | Written (Register) | Evaluates withholding taxes and the singleton payment journal template. |
| `finance_payments.services.create_payment` | `CreatePaymentFunc` | Written (Register) | Creates a source doc link, journal entry, payment row, and `payment_taxes` rows inside the caller's `pgx.Tx`. |
| `finance_payments.services.get_payment` | `GetPaymentFunc` | Written (Register) | Fetches a single `PaymentRecord` by ID. |
| `finance_payments.services.list_customer_payments` | `ListCustomerPaymentsFunc` | Written (Register) | Lists a party's payments newest-first (limit clamped to `50` if `<= 0` or `> 200`). |
| `finance_payments.services.statement_entries` | `financeparties.StatementEntriesFunc` | Written (Register) | Returns chronological `StatementPayment` entries for a transacting party. |
| `finance_payments.before_delete_hooks` | `*map[string]any` (values: `BeforeDeletePaymentHook`) | Written (Register), Read (delete) | Hook map invoked in-transaction before deleting a `payments` row. |
| `finance_payments.preview_delete_hooks` | `*map[string]any` (values: `PreviewDeletePaymentHook`) | Written (Register), Read (delete preview) | Hook map returning `[]financeaccounts.DependentDoc` for deletion previews. |
| `models.finance_payments.payment` | `*pgdb.Model` | Written (Register), Read | Column catalog for `finance_payments.payments` (default search: `number`, optional `ManyToOne` to `models.lariv.transacting_party`). |
| `models.lariv.transacting_party` | `*pgdb.Model` | Read (Register) | Optional FK target linked onto `transacting_party_id` for Lucene searches. |
| `transacting_party.services.get_transacting_party` | `customer.GetTransactingPartyFunc` | Read (request) | Resolves party names for list/detail views and form label fallback. |
| `transacting_party.services.display_name` | `customer.TransactingPartyDisplayNameFunc` | Read (request) | Primary lookup for transacting party picker display labels. |
| `finance_accounts.services.default_journal_id` | `financeaccounts.DefaultJournalIDFunc` | Read (`createPaymentTx`) | Fallback journal when `CreatePaymentInput.JournalID <= 0`. |
| `finance_accounts.services.create_source_doc` | `financeaccounts.CreateSourceDocFunc` | Read (`createPaymentTx`) | Inserts placeholder source doc (`id = 0`) before the payment row exists. |
| `finance_accounts.services.insert_journal_entry` | `financeaccounts.InsertJournalEntryFunc` | Read (`createPaymentTx`) | Posts the payment's journal entry. |
| `finance_accounts.services.update_source_doc_id` | `financeaccounts.UpdateSourceDocIDFunc` | Read (`createPaymentTx`) | Backfills the source doc's target ID with the newly inserted payment ID. |
| `finance_accounts.services.journal_labels` | `financeaccounts.JournalLabelsFunc` | Read (preferences / form) | Resolves journal display names in preferences and create-form labels. |
| `finance_accounts.services.account_labels` | `financeaccounts.AccountLabelsFunc` | Read (preferences) | Resolves account display names in the default journal template editor. |
| `finance_accounts.sidebar_items` | `*map[string]any` (values: `financeaccounts.SidebarItem`) | Mutated (Register), Read | Registers `"payments"` (`Order: 120`, `Icon: "cash"`, `External: true`) and collects Accounting sidebar items. |
| `finance_accounts.preferences_addons.finance-payments` | `financeaccounts.PreferencesAddon` | Written (Register) | Adds payment number format, default journal picker, and journal template editor (`Order: 120`). |
| `finance_accounts.source_docs.p_finance_payments.Payment` | `financeaccounts.SourceDocHandler` | Written (Register) | Supplies `DisplayName`, `DetailHref`, `LoadLabel`, `GenerateJournalEntryItems`, `DeleteSourceDoc`, and `DependentDocs`. |
| `finance_taxes.services.evaluate_withholding` | `financetaxes.EvaluateWithholdingFunc` | Read (`suggestPaymentLines`) | Evaluates withholding tax lines for the given `taxIDs` and `amount`. |
| `finance_taxes.services.load_taxes_by_ids` | `financetaxes.LoadTaxesByIDsFunc` | Read (`detailPage`) | Loads withholding tax metadata to render comma-separated labels on the detail view. |
| `finance_transacting_parties.sidebar_items.payments` | `financeparties.TransactingPartySidebarLink` | Written (Register) | Adds `"Payments"` link (`Order: 80`) to each transacting party's sidebar. |
| `finance_transacting_parties.journal_sections.payments` | `financeparties.JournalSection` | Written (Register) | Embeds the party-scoped payments table (`Order: 80`, `storageKey: "finance-payments-journal"`). |
| `finance_transacting_parties.services.party_chrome` | `financeparties.PartyChromeFunc` | Read (`partyChrome`) | Loads party breadcrumbs and sidebar for `/dashboard/finance/transacting-parties/{id}/journal/payments`. |
| `dashboard.apps.lariv.finance_payments` | `dashboard.AppTile` | Written (Register) | Add-on tile (`Key: "lariv.finance_payments"`, `VerboseName: "Finance payments"`, `Icon: "cash"`, `Type: dashboard.PluginTypeAddon`). |
| `route_keys.finance_payments.*` | `string` | Written (Register), Read | Reverse-lookup keys recorded by `httplib.Mount` and resolved via `httplib.PathForKey` / `financecommon.RoutePath`. |
| `migrations` | `*migration.Registry` | Mutated (Register) | Adds `finance_payments` migration v1 (`create_finance_payments`). |
| `routes` / `html_frags` | Registry maps | Mutated (Register) | Mounts 17 route handlers and registers 3 HTML fragments. |

## Surface Area

### Configuration

None. The payment number format (`defaultPaymentNumFmt = "PAY/{{FISCAL_CODE}}/{{POSTED_SEQ}}"`) and default journal entry template lines live in PostgreSQL tables `finance_payments.payment_preferences` (singleton row `id = 1`) and `finance_payments.payment_journal_entry_item_templates`, edited via the Accounting Preferences add-on.

### Services & Hooks

- `finance_payments.services.suggest_payment_lines` (`SuggestPaymentLinesFunc`): computes withholding lines via `finance_taxes.services.evaluate_withholding`, sums positive withholding amounts into `withholding`, evaluates template formulas against `{amount, withholding}` (unit `"None"`), and appends the raw withholding lines.
- `finance_payments.services.create_payment` (`CreatePaymentFunc`): validates positive `TransactingPartyID` and `Amount`, resolves journal and lines, runs two-step source-doc linking, renders number template with type code `"PAY"` using `finance_payments.payment_number_seq`, inserts `payments` and `payment_taxes`, and updates the source doc target ID inside caller's `pgx.Tx`.
- `finance_payments.services.get_payment` (`GetPaymentFunc`): loads a `PaymentRecord` by ID.
- `finance_payments.services.list_customer_payments` (`ListCustomerPaymentsFunc`): newest-first party query; limit clamped to `50` when `<= 0` or `> 200`.
- `finance_payments.services.statement_entries` (`financeparties.StatementEntriesFunc`): chronological `StatementPayment` rows for a party.
- `finance_payments.before_delete_hooks` / `finance_payments.preview_delete_hooks`: invoked by `SourceDocHandler.DeleteSourceDoc` and `SourceDocHandler.DependentDocs`.

### Exported API (`plugins/finance_payments/lib`)

- **Lifecycle**: `GetPlugin`, `Install`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Constants**: `AllowAccess` (`"finance_payments.access"`), `PaymentSourceDocType` (`"p_finance_payments.Payment"`).
- **Types**: `CreatePaymentInput`, `CreatePaymentFunc`, `SuggestPaymentLinesFunc`, `PaymentRecord`, `GetPaymentFunc`, `ListCustomerPaymentsFunc`, `BeforeDeletePaymentHook`, `PreviewDeletePaymentHook`.

### HTTP Routes (`routeOwner = "finance_payments"`)

`installRoutes` mounts **7 route specs** (**17 total handlers**: 4 `GET` × 3 including `_partial`/`_nav`, 2 `QUERY` × 2 including `_partial`, and 1 `POST`). Every handler runs behind `users.guards.auth` and enforces `AllowAccess` (returning `401` if unauthenticated and `403` for non-superusers without the role).

| Route Name | Method | Path | Allowlist |
| --- | --- | --- | --- |
| `list` | `GET` | `/dashboard/finance-payments/payments` | `AllowAccess` |
| `list_query` | `QUERY` | `/dashboard/finance-payments/payments` | `AllowAccess` |
| `create` | `GET` | `/dashboard/finance-payments/payments/create` | `AllowAccess` |
| `create_submit` | `POST` | `/dashboard/finance-payments/payments/create` | `AllowAccess` |
| `detail` | `GET` | `/dashboard/finance-payments/payments/{id}` | `AllowAccess` |
| `transacting_party_payments` | `GET` | `/dashboard/finance/transacting-parties/{id}/journal/payments` | `AllowAccess` |
| `transacting_party_payments_query` | `QUERY` | `/dashboard/finance/transacting-parties/{id}/journal/payments` | `AllowAccess` |

### Models & Migrations

Schema migration registered under `"finance_payments"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_finance_payments` | Creates sequence `payment_number_seq`, `payments` (`numeric(19,6)` amount, `public.natural_sort` unique `number`, `RESTRICT` FKs to `transacting_party.transacting_parties(id)` and `finance_accounts.journal_entries(id)`), `idx_payments_transacting_party_id`, join table `payment_taxes` (`CASCADE` on payment delete, `RESTRICT` on `finance_taxes.taxes(id)`), `payment_preferences` (seeded `id = 1`, `'PAY/{{FISCAL_CODE}}/{{POSTED_SEQ}}'`), and `payment_journal_entry_item_templates` (`CASCADE` on preferences, `RESTRICT` on `journals`/`accounts`). |

`Down` drops `payment_journal_entry_item_templates`, `payment_preferences`, `payment_taxes`, `payments` (`CASCADE`), and `payment_number_seq`.

`models.finance_payments.payment` maps all 8 columns of `finance_payments.payments` (`DefaultSearchField: "number"`) and attaches a `ManyToOne` constraint named `"transacting_party"` when `models.lariv.transacting_party` is already on the bus.

### HTML Fragments (`plugins/finance_payments/lib/fragments`)

- **Registered HTML fragments**:
  - `FragDocument` (`"lariv.finance_payments.document"`) — `Shell`
  - `FragNav` (`"lariv.finance_payments.nav"`) — `Nav`
  - `FragBody` (`"lariv.finance_payments.body"`) — `Body` (wraps `Main` in `<lariv-modal>` when `page.Modal` is true)
- **Templ components & helpers**: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ListPage`, `DetailPage`, `PaymentForm`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `PaymentRow`, `ListView`, `DetailView`, `FormView`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := paylib.GetPlugin()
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
name: lariv.finance_payments
version: v0.0.1
fingerprint: bc83ea11-b0e2-45fb-83bc-40abb6a4b81b
dependencies: 14
provide: 0
register: lariv.finance_payments.register
register phase deps: 18
```

### 2. Installing migration, model, services, fragments, routes, and add-ons

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
app.SetItem(&map[string]any{}, "finance_transacting_parties", "sidebar_items")
app.SetItem(&map[string]any{}, "finance_transacting_parties", "journal_sections")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)

err := paylib.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
model, hasModel := app.GetItem[*pgdb.Model]("models", "finance_payments", "payment")
_, hasSuggest := app.GetItem[paylib.SuggestPaymentLinesFunc]("finance_payments", "services", "suggest_payment_lines")
_, hasCreate := app.GetItem[paylib.CreatePaymentFunc]("finance_payments", "services", "create_payment")
_, hasGet := app.GetItem[paylib.GetPaymentFunc]("finance_payments", "services", "get_payment")
_, hasList := app.GetItem[paylib.ListCustomerPaymentsFunc]("finance_payments", "services", "list_customer_payments")
_, hasStmt := app.GetItem[financeparties.StatementEntriesFunc]("finance_payments", "services", "statement_entries")
sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "payments")
partyLink, _ := app.GetItem[financeparties.TransactingPartySidebarLink]("finance_transacting_parties", "sidebar_items", "payments")
journalSec, _ := app.GetItem[financeparties.JournalSection]("finance_transacting_parties", "journal_sections", "payments")
sd, _ := app.GetItem[financeaccounts.SourceDocHandler]("finance_accounts", "source_docs", paylib.PaymentSourceDocType)
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_payments")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("model:", hasModel, model.Schema+"."+model.Table)
fmt.Println("services:", hasSuggest, hasCreate, hasGet, hasList, hasStmt)
fmt.Println("sidebar:", sidebar.Key, sidebar.Order, sidebar.External)
fmt.Println("party:", partyLink.Key, partyLink.Order, journalSec.Key, journalSec.Order)
fmt.Println("source_doc:", sd.Type, sd.DisplayName)
fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Type == dashboard.PluginTypeAddon)
fmt.Println("access admin/superuser:",
	userslib.Allowed(app, paylib.AllowAccess, userslib.RoleAdmin),
	userslib.Allowed(app, paylib.AllowAccess, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 17
fragments: 3
model: true finance_payments.payments
services: true true true true true
sidebar: payments 120 true
party: payments 80 payments 80
source_doc: p_finance_payments.Payment Payment
tile: lariv.finance_payments Finance payments cash true
access admin/superuser: false true
```

## Key Design Decisions

- **Two-step source-doc linking**: `createPaymentTx` calls `create_source_doc(..., 0)` before inserting into `payments`, posts the journal entry against that placeholder source doc, inserts `payments` and `payment_taxes`, and calls `update_source_doc_id` with the new payment ID inside the caller's `pgx.Tx`.
- **Default journal resolution runs before line suggestion**: In `createPaymentTx`, when `in.JournalID <= 0`, it resolves `finance_accounts.services.default_journal_id` and returns `"journal is required"` if still `<= 0` *before* calling `suggestPaymentLines`. Consequently, the template's returned `jid` is currently never substituted when `in.JournalID` starts unset.
- **Withholding tax formula integration**: `suggestPaymentLines` evaluates `taxIDs` through `finance_taxes.services.evaluate_withholding`, sums positive line amounts into `withholding`, evaluates template formulas against `{amount, withholding}`, and appends the raw withholding lines after the template lines.
- **Regeneration reads template via pool**: `generatePaymentJournalEntryItems` reads `amount`, `datetime`, and `payment_taxes` (ordered by `tax_id`) from `tx`, then calls `suggestPaymentLines` with `poolFromBus(app)` rather than `tx`.
- **Hybrid plain-text and Lucene search**: `paymentsListView` runs `paymentModel().PlainTextMatch` for plain text and `financecommon.LuceneIDSubquery` (with `ShiftPlaceholders` when scoped to a party) for Lucene queries. Invalid Lucene queries return `financecommon.SearchError`, add `FALSE` to `WHERE`, and skip the `COUNT(*)` query.
- **Conditional joins for party sorting**: `LEFT JOIN` clauses to `transacting_party.transacting_parties`, `companies.companies`, and `contacts.contacts` are added only when `sortKey == "transacting_party"`.
- **Party-scoped reuse**: The standalone route `/dashboard/finance/transacting-parties/{id}/journal/payments` and the embedded `finance_transacting_parties.journal_sections["payments"]` component share `paymentsListView` (the embedded section uses `storageKey: "finance-payments-journal"`). `partyChrome` loads the party's breadcrumbs/sidebar via bus and falls back to Accounting chrome if unavailable.
- **Modal GET, inline 422 POST**: `createForm` sets `page.Modal = true`, honored only on `GET` partial requests. `renderFormError` forces `page.Modal = false` and writes HTTP `422` directly (bypassing `httplib.HTMLFragHandler`) so failed submissions re-render inline inside `<lariv-form>` without nesting a second modal.
- **Fail-closed allowlist**: `installRoutes` seeds `finance_payments.access` with `nil` (empty), so non-superusers receive `403 forbidden` until a deployment grants a role. Missing actors receive `401 unauthenticated`.
- **Hardcoded cross-plugin picker/link URLs**: Breadcrumbs, detail links, and form picker attributes reference `/dashboard/finance`, `/dashboard/finance/journal-entries/{id}`, `/dashboard/finance/transacting-parties/{id}`, `/dashboard/transacting-parties/pick?for=transacting_party`, `/dashboard/finance/journals/select`, `/dashboard/finance/accounts/select?leaf=1`, and `/dashboard/finance-taxes/{multi-select,create,selected}` directly.
