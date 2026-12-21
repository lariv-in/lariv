# `lariv.finance_invoices`

`lariv.finance_invoices` (`v0.0.1`, fingerprint `0c5955d2-1cdc-471b-a94a-8f8c704d72c6`) implements the full invoice lifecycle across four document tables (`quotations`, `drafts`, `posted`, `cancelled`): CRUD forms, status workflows, payment terms and installment materialization, journal-entry posting and settlement via `lariv.finance_accounts` / `lariv.finance_payments` / `lariv.finance_creditnotes`, Typst PDF generation (single and bulk), Excel (`.xlsx`) export of posted invoices, Lucene search models, and extension hooks consumed by sibling plugins such as `lariv.finance_invoices_log`.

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
        CM["lariv.codemirror<br/>(provide, register)"]
        CO["lariv.companies / contacts /<br/>transacting_party / bank_accounts"]
        FS["lariv.filesystem / typst"]
        FIN["finance_accounts / taxes /<br/>products / transacting_parties /<br/>creditnotes / payments"]
    end

    subgraph P["Provide"]
        IP["lariv.finance_invoices.provide<br/>(SeedExtensions)"]
    end

    subgraph R["Register"]
        IR["lariv.finance_invoices.register<br/>(Install)"]
        MOD["4 pgdb.Models"]
        MIG["Migrations v1..v7"]
        SVC["12 bus services"]
        UI["3 html_frags +<br/>53 specs (117 routes)"]
        INT["Sidebar, preferences addon,<br/>source_doc, delete hooks,<br/>party journal section"]
    end

    IP --> IR
    PG --> IR
    MG --> IR
    HS --> IR
    WC --> IR
    US --> IR
    DB --> IR
    CM --> IR
    CO --> IR
    FS --> IR
    FIN --> IR
    IR --> MOD --> MIG --> SVC --> UI --> INT
```

Phase metadata exported from `plugins/finance_invoices/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.finance_invoices.provide` | Provide | `c0a7e8c2-b1ed-4989-a9e7-1fb9b504dd9f` |
| `RegisterPhaseMeta` | `lariv.finance_invoices.register` | Register | `edf2c713-201e-4f12-9fc9-3fda9d49f7c6` |

`ProvidePhase.Begin` calls `SeedExtensions`; `ProvidePhase.End` deletes the top-level `"finance_invoices"` key from `core.App`. `RegisterPhase.Begin` calls `Install`; `RegisterPhase.End` is a no-op.

Plugin dependencies (`GetPlugin().Dependencies`, 22 total):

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
| `lariv.companies` | `v0.0.1` | `332f61c9-30eb-4840-919e-6ed77db50542` |
| `lariv.contacts` | `v0.0.1` | `d5be0c53-600e-45c9-9299-646209a8d13e` |
| `lariv.transacting_party` | `v0.0.1` | `7c277483-50aa-40cd-86ec-12a56c829a91` |
| `lariv.bank_accounts` | `v0.0.1` | `59165b39-004a-446d-a5f0-9da3f956fdcb` |
| `lariv.filesystem` | `v0.0.1` | `9d9d86f2-a618-42a3-a86a-f21c0d409fcb` |
| `lariv.formula` | `v0.0.1` | `77541b17-aa69-46ac-9b37-58c00ad6857b` |
| `lariv.typst` | `v0.0.1` | `577a6b92-f242-4cc7-a70f-76b7a5a428bf` |
| `lariv.finance_common` | `v0.0.1` | `ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9` |
| `lariv.finance_accounts` | `v0.0.1` | `aead75db-d96a-4b23-aa6b-258a52e758b9` |
| `lariv.finance_taxes` | `v0.0.1` | `9559bb24-fe18-4ee4-a0a2-2c912eb1f31a` |
| `lariv.finance_products` | `v0.0.1` | `32987a82-435d-4899-8d88-5c2e41fe37a4` |
| `lariv.finance_transacting_parties` | `v0.0.1` | `b7a3ca88-cca3-4d66-8d8d-40dc156e8d82` |
| `lariv.finance_creditnotes` | `v0.0.1` | `9a962de3-b7bc-41b4-b0d2-c56714353ef3` |
| `lariv.finance_payments` | `v0.0.1` | `bc83ea11-b0e2-45fb-83bc-40abb6a4b81b` |

## Bus Keys

### Published Extension Points & Models

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `finance_invoices.detail_menu_items` | `*map[string]any` (`DetailMenuItem`) | Seeded (Provide), Read | Extra sidebar links on invoice detail pages, sorted by `(Order, Key)`. |
| `finance_invoices.transition_hooks` | `*map[string]any` (`TransitionHook`) | Seeded (Provide), Read | Hooks invoked inside the DB transaction on state transitions (`quotation→draft`, `draft→posted`, `posted→cancelled`, `posted→draft`, `cancelled→draft`). |
| `finance_invoices.pdf_extensions` | `*map[string]any` (`PDFExtension`) | Seeded (Provide), Read | Adds extra keys to the invoice Typst template context. |
| `finance_invoices.hub_addons` | `*map[string]any` (`HubAddon`) | Seeded (Provide), Read | Adds extra columns and optional Lucene search fields to every invoice hub table. |
| `finance_invoices.form_addons` | `*map[string]any` (`FormAddon`) | Seeded (Provide), Read | Adds sections rendered inside draft invoice create/edit forms and saved in the same transaction. |
| `models.finance_invoices.{quotation,draft,posted,cancelled}` | `*pgdb.Model` | Written (Register) | Search models for the four invoice tables (with `ManyToOne` relations to `bank_account` and `transacting_party` when present). |

### Published Services (`finance_invoices.services.*`)

| Key Path | Go Type | Purpose |
| --- | --- | --- |
| `finance_invoices.services.load_invoice_rows` | `LoadInvoiceRowsFunc` | Loads `InvoiceRow` list summaries (amounts, status, settlement, product IDs) for `KindDraft`/`KindPosted` refs. |
| `finance_invoices.services.create_draft` | `CreateDraftInvoiceFunc` | Creates a draft invoice and returns its ID. |
| `finance_invoices.services.update_draft` | `UpdateDraftInvoiceFunc` | Replaces a draft invoice's header, taxes, lines, and payment term. |
| `finance_invoices.services.delete_draft` | `DeleteDraftInvoiceFunc` | Deletes a draft invoice by ID (`pgx.ErrNoRows` if absent). |
| `finance_invoices.services.post_draft` | `PostDraftInvoiceFunc` | Posts a draft invoice with its generated journal entry and returns the posted ID. |
| `finance_invoices.services.reset_posted_to_draft` | `ResetPostedInvoiceFunc` | Moves a posted invoice back to draft, deletes the posted row, and best-effort deletes a mutable JE. |
| `finance_invoices.services.create_quotation` | `CreateQuotationFunc` | Creates a quotation (auto-numbering when `Number` is blank). |
| `finance_invoices.services.update_quotation` | `UpdateQuotationFunc` | Replaces a quotation's header, taxes, lines, and payment term. |
| `finance_invoices.services.delete_quotation` | `DeleteQuotationFunc` | Deletes a quotation by ID (`pgx.ErrNoRows` if absent). |
| `finance_invoices.services.search_invoices` | `SearchInvoicesFunc` | Plain-text search across one tab (`limit` default 20, max 100). |
| `finance_invoices.services.get_invoice` | `GetInvoiceFunc` | Loads full `InvoiceDetail` (totals, taxes, lines, workflow `Status`, and lifecycle/settlement `State`). |
| `finance_invoices.services.statement_entries` | `financeparties.StatementEntriesFunc` | Returns non-cancelled posted invoices for a party's account statement. |

### Sibling Integrations Written & Bus Keys Read

| Key Path | Access | Purpose |
| --- | --- | --- |
| `users.allowlists` (`finance_invoices.access`) | Mutated (Register), Read | Initialized empty (`nil`) — fail-closed until a deployment grants roles (superusers always pass). |
| `finance_accounts.sidebar_items.invoices` | Written (Register) | External sidebar group (`Order: 100`) with Quotations, Draft, Posted, Cancelled children. |
| `finance_accounts.preferences_addons.finance-invoices` | Written (Register) | Edits `invoice_preferences` (number formats, company, signature vnode, default references, Typst template). |
| `finance_accounts.source_docs["p_finance_invoices.PostedInvoice"]` | Written (Register) | Registers `DetailHref`, `LoadLabel`, `GenerateJournalEntryItems`, `DeleteSourceDoc`, and `DependentDocs`. |
| `finance_creditnotes.{before_delete_hooks,preview_delete_hooks}.finance_invoices` | Written (if map exists) | Deletes/previews linked `cancelled_invoices` when a credit note is deleted. |
| `finance_payments.{before_delete_hooks,preview_delete_hooks}.finance_invoices` | Written (if map exists) | Blocks deleting a payment referenced by `invoice_paid_amounts`, and unlinks/previews legacy `partially_paid_invoices` and deprecated `paid_invoices` when a payment is deleted. |
| `finance_transacting_parties.sidebar_items.invoices` | Written (Register) | Party sidebar link (`Order: 50`) to party-scoped posted invoices. |
| `finance_transacting_parties.journal_sections.invoices` | Written (Register) | Embeds the posted invoices table in the party journal view (`Order: 40`). |
| `db.pg`, `users.guards.auth`, `users.current_user` | Read | Database pool, session guard, and actor resolution. |
| `finance_products.services.{get_product,evaluate_template_lines}` | Read | Line metadata lookup and JE template evaluation on post/preview/regen. |
| `finance_taxes.services.evaluate_tax` | Read | Tax JE line evaluation on post/preview/regen. |
| `finance_accounts.services.{create_source_doc,insert_journal_entry,update_source_doc_id,delete_mutable_journal_entry}` | Read | Journal entry creation, linkage, and reset cleanup. |
| `finance_creditnotes.services.create_credit_note` | Read | Reverses posted invoice JE on cancel. |
| `finance_payments.services.{create_payment,suggest_payment_lines}` | Read | Records payments and suggests default journal lines. |
| `transacting_party.services.display_name`, `finance_transacting_parties.services.party_chrome` | Read | Party labels and chrome for party-scoped lists. |
| `models.lariv.{bank_account,transacting_party}` | Read | Optional `ManyToOne` relations on invoice Lucene search models. |

## Surface Area

### HTTP Routes (`routeOwner = "finance_invoices"`)

`installRoutes` mounts **60 route specs** (**132 total handlers**: 33 `GET` × 3 including `_partial`/`_nav`, 6 `QUERY` × 2 including `_partial`, and 21 `POST`). Every route is wrapped by `users.guards.auth` and checks `AllowAccess` (`"finance_invoices.access"`).

| Group | Routes |
| --- | --- |
| Hubs & Export | `GET`/`QUERY` `/dashboard/finance-invoices` (drafts), `/quotations`, `/drafts`, `/posted`, `/cancelled`, `/dashboard/finance/transacting-parties/{id}/journal/invoices`; `GET` `/posted/export.xlsx`; `GET` `/bulk-pdfs` |
| Drafts | `GET`/`POST` `/create`; `GET` `/i/{id}`; `GET`/`POST` `/i/{id}/edit`, `/i/{id}/delete`, `/i/{id}/post`; `POST` `/i/{id}/duplicate`, `/i/{id}/status/{slug}`; `GET` `/i/{id}/pdf` |
| Quotations | `GET`/`POST` `/quotations/create`; `GET` `/quotations/{id}`; `GET`/`POST` `/quotations/{id}/edit`, `/quotations/{id}/delete`, `/quotations/{id}/create-draft`; `POST` `/quotations/{id}/status/{slug}`; `GET` `/quotations/{id}/pdf` |
| Posted | `GET` `/posted/{id}`; `GET`/`POST` `/posted/{id}/reset-draft`, `/posted/{id}/new-draft`, `/posted/{id}/cancel`, `/posted/{id}/partially-paid`, `/posted/{id}/payments/create`, `/posted/{id}/payments/{paymentRowID}/edit`, `/posted/{id}/payments/{paymentRowID}/delete`; `GET` `/posted/{id}/payments`; `POST` `/posted/{id}/status/{slug}`; `GET` `/posted/{id}/pdf` |
| Cancelled | `GET` `/cancelled/{id}`; `GET`/`POST` `/cancelled/{id}/new-draft`; `POST` `/cancelled/{id}/status/{slug}`; `GET` `/cancelled/{id}/pdf` |

All paths above except `/dashboard/finance/transacting-parties/{id}/journal/invoices` are prefixed with `/dashboard/finance-invoices`.

### Models & Migrations

Schema migrations registered under `"finance_invoices"` (versions 1–8):

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_finance_invoices` | Enables `pg_trgm`; creates `invoice_number_seq` and `quotation_number_seq`; creates header, line, header-tax, line-tax, and payment-term tables for `quotation`, `draft`, `posted`, and `cancelled` invoices; creates `partially_paid_invoices`, `paid_invoices`, and singleton `invoice_preferences` (default formats `INV/{{FISCAL_CODE}}/{{POSTED_SEQ}}` and `QT/{{FISCAL_CODE}}/{{POSTED_SEQ}}`). |
| 2 | `invoice_preferences_company` | Replaces `default_bank_account_id` with `company_id` FK to `companies.companies`. |
| 3 | `invoice_references_jsonb` | Replaces `reference text` with `"references" jsonb` across all four invoice tables. |
| 4 | `invoice_eway_to_references` | Migrates `eway_bill_number` into `"references"` as `['E-Way Bill No.', value]` and drops the column. |
| 5 | `invoice_preferences_default_references` | Adds `default_references jsonb` to `invoice_preferences`. |
| 6 | `invoice_status_enum` | Creates `invoice_status` enum (`'Not Sent'`, `'Sent'`, `'Paid'`) and adds `status` column to all four invoice tables. |
| 7 | `invoice_preferences_signature` | Adds `signature_vnode_id` FK to `filesystem.filesystem_nodes` on `invoice_preferences`. |
| 8 | `invoice_partially_paid_status` | Adds `'Partially Paid'` to `invoice_status` enum and creates `invoice_paid_amounts` (`posted_invoice_id` FK `ON DELETE CASCADE`, `payment_id` `NOT NULL` FK `ON DELETE RESTRICT`, positive `amount`). `paid_invoices` is deprecated. |

### Exported API (`plugins/finance_invoices/lib`)

- **Lifecycle & Chrome**: `GetPlugin`, `Install`, `SeedExtensions`, `ProvidePhaseMeta`, `RegisterPhaseMeta`, `ProvidePhase`, `RegisterPhase`, `LogChrome`, `InvoiceLogChrome`.
- **Constants**: `AllowAccess` (`"finance_invoices.access"`), `PostedInvoiceSourceDocType` (`"p_finance_invoices.PostedInvoice"`), `DetailKind` (`KindQuotation`, `KindDraft`, `KindPosted`, `KindCancelled`), workflow status (`StatusNotSent`, `StatusSent`, `StatusPartiallyPaid`, `StatusPaid`), row status (`InvoiceStatusDraft`, `InvoiceStatusPosted`, `InvoiceStatusPartial`, `InvoiceStatusPaid`, `InvoiceStatusCancelled`).
- **Extension Types**: `DetailMenuItem`, `TransitionHook`, `HubAddon`, `FormAddon`, `PDFExtension`.
- **Service Types & Payloads**: `CreateDraftInvoiceFunc`, `UpdateDraftInvoiceFunc`, `DeleteDraftInvoiceFunc`, `PostDraftInvoiceFunc`, `ResetPostedInvoiceFunc`, `CreateQuotationFunc`, `UpdateQuotationFunc`, `DeleteQuotationFunc`, `SearchInvoicesFunc`, `GetInvoiceFunc`, `LoadInvoiceRowsFunc`, `InvoiceRef`, `InvoiceRow`, `InvoiceInput`, `LineInput`, `LineTaxRate`, `PaymentTermLineInput`, `InvoiceSummary`, `InvoiceTaxDetail`, `InvoiceLineDetail`, `InvoicePaymentDetail`, `InvoiceDetail`.

### PDF / Typst Template & XLSX Export

- **PDF**: Embedded `lib/templates/invoice_pdf.typ.tmpl` (overridable via `invoice_preferences.invoice_pdf_template`), rendered against `pdfRoot` using `financecommon.PDFFuncs` (`AllowURLImages: true`, rupee amount-in-words, collected asset JSON). `Sites` defaults to `[]any{}` when no `PDFExtension` supplies it.
- **XLSX**: `GET /dashboard/finance-invoices/posted/export.xlsx` builds a two-sheet workbook (`Invoices` and `Lines`) covering all non-cancelled posted invoices using `excelize`.

### HTML Fragments (`plugins/finance_invoices/lib/fragments`)

Registers 3 named fragments:

- `FragDocument` (`"lariv.finance_invoices.document"`) — `Shell`
- `FragNav` (`"lariv.finance_invoices.nav"`) — `Nav`
- `FragBody` (`"lariv.finance_invoices.body"`) — `Body` (wraps `Main` in `<lariv-modal>` only for `GET` partial requests)

Exported templ components and helpers: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `HubPage`, `DetailPage`, `InvoiceForm`, `ConfirmForm`, `PostForm`, `PostedPaymentsPage`, `PartiallyPaidForm`, `PDFPreview`, `PDFBulk`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `StatusAction`, `HubRow`, `HubExtraColumn`, `HubView`, `DetailPaymentTermLine`, `DetailPaidAmountRow`, `DetailLineRow`, `PDFDoc`, `DetailView`, `StatusOption`, `InvoiceFormView`, `ConfirmFormView`, `PostFormView`, `PostedPaymentRow`, `PostedPaymentsView`, `PartiallyPaidFormView`).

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
name: lariv.finance_invoices
version: v0.0.1
fingerprint: 0c5955d2-1cdc-471b-a94a-8f8c704d72c6
dependencies: 22
provide: lariv.finance_invoices.provide
register: lariv.finance_invoices.register
```

### 2. Seeding extension maps in the Provide phase

```go
app := &core.App{}
_ = (invlib.ProvidePhase{}).Begin(app)

for _, name := range []string{"detail_menu_items", "transition_hooks", "pdf_extensions", "hub_addons", "form_addons"} {
	_, ok := app.GetItem[*map[string]any]("finance_invoices", name)
	fmt.Printf("%s: %v\n", name, ok)
}
```

Output:

```text
detail_menu_items: true
transition_hooks: true
pdf_extensions: true
hub_addons: true
form_addons: true
```

### 3. Installing models, migrations, services, fragments, and routes

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)
invlib.SeedExtensions(app)

err := invlib.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
postedModel, hasPosted := app.GetItem[*pgdb.Model]("models", "finance_invoices", "posted")
_, hasLoadRows := app.GetItem[invlib.LoadInvoiceRowsFunc]("finance_invoices", "services", "load_invoice_rows")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("posted model:", hasPosted, postedModel.Table)
fmt.Println("load_invoice_rows:", hasLoadRows)
fmt.Println("access admin/superuser:",
	userslib.Allowed(app, invlib.AllowAccess, userslib.RoleAdmin),
	userslib.Allowed(app, invlib.AllowAccess, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 132
fragments: 3
posted model: true posted_invoices
load_invoice_rows: true
access admin/superuser: false true
```

### 4. Building sidebar and breadcrumb chrome for audit logs

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)
invlib.SeedExtensions(app)
_ = invlib.Install(app)

chrome := invlib.InvoiceLogChrome(app, invlib.KindPosted, 12, "INV/25-26/0012")
fmt.Println("label:", chrome.CrumbLabel)
fmt.Println("list:", chrome.ListHref)
fmt.Println("detail:", chrome.DetailHref)
```

Output:

```text
label: INV/25-26/0012
list: /dashboard/finance-invoices/posted
detail: /dashboard/finance-invoices/posted/12
```

## Key Design Decisions

- **Fail-closed access allowlist**: `installRoutes` initializes `finance_invoices.access` to `nil`, so only superusers can access invoice routes until a deployment explicitly grants roles.
- **Commit before deleting mutable journal entries on reset**: `resetPostedToDraft` deletes the `posted_invoices` row and commits its transaction *before* calling `finance_accounts.services.delete_mutable_journal_entry`, because that service runs in its own transaction and would otherwise block on uncommitted FK locks. Note that `resetPostedToDraft` does not copy `posted_payment_term_id` back to the draft (unlike `createDraftFromIssued`).
- **Cancellation preserves the posted row**: `cancelPostedInvoice` inserts a `cancelled_invoices` record linked to a new credit note while leaving the `posted_invoices` row intact. Posted hub lists, counts, XLSX exports, and party statements exclude posted rows that have a matching `cancelled_invoices` row.
- **Draft-only form addons vs. hub-wide column addons**: `FormAddon` sections render and save only on draft invoice create/edit forms (rolling back the draft transaction on `Save` error), whereas `HubAddon` columns and `SearchField` expressions apply across all four invoice tabs and party-scoped invoice tables.
- **Dynamic Lucene search model augmentation**: `hubSearchModel` attaches `HubAddon.SearchField` expressions per request without mutating the base models registered under `models.finance_invoices.*`, so addons registered after `Install` are still honoured.
- **Productless invoice lines**: Lines without a `product_id` are valid as long as `product_name` is non-empty; they contribute only their tax lines during journal entry generation, while the user enters balancing accounts in the Post modal.
- **Posted line JE item link**: When posting a draft in `postDraftInvoiceWithJE`, every `posted_invoice_lines` row stores `itemIDs[0]` (the first created journal entry item) as `journal_entry_item_id`.
- **Detail total label quirk**: In `lib/fragments/pages.templ`, `DetailPage` renders `v.Total` (the post-tax grand total computed in `buildDetailView`) under the label `"Pre-Tax Total"`. Documented as-is without modifying the template.
- **Status-preserving 422 rendering**: `renderFormError` renders forms directly with HTTP `422` and `page.Modal = false` so failed modal submissions re-render inline inside `<lariv-form>` rather than nesting a second modal.
- **Optional sibling delete hooks**: `Install` checks whether `finance_creditnotes` and `finance_payments` hook maps exist on the bus before registering preview/before-delete hooks, avoiding panics when running isolated tests or subsets.
