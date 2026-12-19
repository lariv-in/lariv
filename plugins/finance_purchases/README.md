# `lariv.finance_purchases`

`lariv.finance_purchases` (`v0.0.1`, fingerprint `695a64db-1c3e-4a7d-8e02-ead58e788af0`) provides draft, posted, and cancelled purchase workflows, optional product-less line items with HSN/SAC codes, JSONB key-value references, Lucene-backed search models, journal entry posting and reversal via `lariv.finance_accounts`, an accounting preferences addon, Typst PDF rendering (single and bulk), guarded HTTP routes, and HTML fragments.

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
        CO["lariv.companies<br/>(provide, register)"]
        CT["lariv.contacts<br/>(register)"]
        TP["lariv.transacting_party<br/>(register)"]
        BA["lariv.bank_accounts<br/>(register)"]
        FS["lariv.filesystem<br/>(provide, register)"]
        TY["lariv.typst<br/>(register_route, register_component)"]
        FA["lariv.finance_accounts<br/>(provide, register)"]
        FT["lariv.finance_taxes<br/>(register)"]
        FP["lariv.finance_products<br/>(register)"]
    end

    subgraph P["Provide"]
        PP["lariv.finance_purchases.provide<br/>(SeedExtensions)"]
    end

    subgraph R["Register"]
        PR["lariv.finance_purchases.register<br/>(Install)"]
        IM["installModels (3 pgdb.Models)<br/>+ pdf_extensions"]
        IMI["installMigration (v1–v8)"]
        IS["installServices (4 bus funcs)"]
        IF["installFragments (3 html_frags)"]
        IRT["installRoutes (25 specs / 61 routes)"]
        IFA["finance_accounts integrations<br/>(sidebar, prefs, 2 source_docs)"]
        DT["dashboard.apps.lariv.finance_purchases"]
    end

    PP --> PR
    PG --> PR
    MG --> PR
    HS --> PR
    WC --> PR
    US --> PR
    DB --> PR
    CM --> PR
    CO --> PR
    CT --> PR
    TP --> PR
    BA --> PR
    FS --> PR
    TY --> PR
    FA --> PR
    FT --> PR
    FP --> PR
    PR --> IM --> IMI --> IS --> IF --> IRT --> IFA --> DT
```

Phase metadata exported from `plugins/finance_purchases/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvidePhaseMeta` | `lariv.finance_purchases.provide` | Provide | `2f5e6995-804c-4949-8201-06104cf1f40a` |
| `RegisterPhaseMeta` | `lariv.finance_purchases.register` | Register | `b4de9896-7544-4608-a8b0-83896ef3d761` |

`ProvidePhase.Begin` calls `SeedExtensions` to initialize extension maps under `finance_purchases`; `ProvidePhase.End` deletes the top-level `"finance_purchases"` bus key. `RegisterPhase.Begin` calls `Install`; `RegisterPhase.End` is a no-op.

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

`RegisterPhaseMeta` declares 26 phase dependencies: `ProvidePhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `dashboardlib.RegisterPhaseMeta`, `larivcodemirrorlib.ProvideCodemirrorPhaseMeta`, `larivcodemirrorlib.RegisterCodemirrorPhaseMeta`, `companieslib.ProvideCompaniesPhaseMeta`, `companieslib.RegisterPhaseMeta`, `contactslib.RegisterPhaseMeta`, `transactingpartylib.RegisterPhaseMeta`, `bankaccountslib.RegisterPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, `filesystemlib.RegisterPhaseMeta`, `larivtypstlib.RegisterTypstRoutePhaseMeta`, `larivtypstlib.RegisterTypstComponentPhaseMeta`, `financeaccountslib.ProvidePhaseMeta`, `financeaccountslib.RegisterPhaseMeta`, `financetaxeslib.RegisterPhaseMeta`, and `financeproductslib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `finance_purchases.draft_form_addons` | `*map[string]any` | Written (Provide) | Seeded extension registry map (not read inside this plugin). |
| `finance_purchases.hub_filter_addons` | `*map[string]any` | Written (Provide) | Seeded extension registry map (not read inside this plugin). |
| `finance_purchases.hub_table_addons` | `*map[string]any` | Written (Provide) | Seeded extension registry map (not read inside this plugin). |
| `finance_purchases.pdf_context_addons` | `*map[string]any` | Written (Provide) | Seeded extension registry map (not read inside this plugin). |
| `finance_purchases.pdf_extensions` | `*map[string]any` | Written (Register), Read (PDF) | Map of `PDFExtension` callbacks merged into Typst PDF template contexts. |
| `finance_purchases.services.create_draft` | `CreateDraftPurchaseFunc` | Written (Register) | Creates a draft purchase with optional auto-generated `internal_number`. |
| `finance_purchases.services.update_draft` | `UpdateDraftPurchaseFunc` | Written (Register) | Replaces fields, taxes, and lines of an unposted draft purchase. |
| `finance_purchases.services.delete_draft` | `DeleteDraftPurchaseFunc` | Written (Register) | Deletes an unposted draft purchase. |
| `finance_purchases.services.search_purchases` | `SearchPurchasesFunc` | Written (Register) | Searches `drafts`, `posted`, or `cancelled` purchases (`id DESC`). |
| `models.finance_purchases.draft_purchase` | `*pgdb.Model` | Written (Register), Read | Lucene/plain-text search model for `finance_purchases.draft_purchases`. |
| `models.finance_purchases.posted_purchase` | `*pgdb.Model` | Written (Register), Read | Lucene/plain-text search model for `finance_purchases.posted_purchases`. |
| `models.finance_purchases.cancelled_purchase` | `*pgdb.Model` | Written (Register), Read | Lucene/plain-text search model for `finance_purchases.cancelled_purchases`. |
| `models.lariv.bank_account` / `models.lariv.transacting_party` | `*pgdb.Model` | Read (Register) | Optional `ManyToOne` constraint targets for purchase search models. |
| `finance_accounts.sidebar_items.purchases` | `financeaccounts.SidebarItem` | Written (Register), Read | External sidebar group (`Order: 110`, icon `shopping-cart`) with Drafts/Posted/Cancelled children. |
| `finance_accounts.preferences_addons.finance-purchases` | `financeaccounts.PreferencesAddon` | Written (Register) | Adds internal number format, default bank account, signature vnode, default references, and Typst template editor to accounting preferences. |
| `finance_accounts.source_docs.p_finance_purchases.PostedPurchase` | `financeaccounts.SourceDocHandler` | Written (Register) | Source doc handler for posted purchases (detail href, label, journal entry regeneration, cascading delete of linked cancelled purchase, dependent doc listing). |
| `finance_accounts.source_docs.p_finance_purchases.PurchaseReversal` | `financeaccounts.SourceDocHandler` | Written (Register) | Source doc handler for cancelled purchase reversals (detail href, label, negated journal entry regeneration, delete). |
| `dashboard.apps.lariv.finance_purchases` | `dashboard.AppTile` | Written (Register) | Addon tile (`Key: "lariv.finance_purchases"`, `VerboseName: "Finance purchases"`, `Route: routeKey(app, "hub")`, `Icon: "shopping-cart"`, `Type: PluginTypeAddon`). |
| `db.pg` | `*pgxpool.Pool` | Read (services/handlers/PDF) | Shared PostgreSQL pool. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route build) | Authenticates every mounted route before `AllowAccess` is checked. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves the effective `users.Actor` on each request. |
| `users.allowlists` | `*allowlists` (via `users.SetAllowlist` / `users.Allowed`) | Mutated (Register), Read | Initializes `finance_purchases.access` empty (fail-closed; superusers bypass). |
| `transacting_party.services.require_existing` / `display_name` | `party.*Func` | Read (services/handlers) | Validates party existence on write and renders party display labels. |
| `finance_products.services.price_line` / `evaluate_template_lines` | `financeproducts.*Func` | Read (services/posting/regen) | Prices product-linked lines on draft write and evaluates GL template lines on preview/post/regen. |
| `finance_taxes.services.evaluate_tax` | `financetaxes.EvaluateTaxFunc` | Read (posting/regen) | Evaluates tax GL lines on preview, post, and journal regeneration. |
| `finance_accounts.services.create_source_doc` / `insert_journal_entry` / `create_reversing_journal_entry` / `update_source_doc_id` | `financeaccounts.*Func` | Read (post/cancel) | Creates source docs, balanced journal entries, and reversing entries inside the write transaction. |
| `filesystem.services.get_node` | `filesystem.GetNodeFunc` | Read (request time) | Resolves attachment (`vnode_id`) filenames. |
| `migrations` / `routes` / `html_frags` | Registry maps | Mutated (Register) | Registers migrations v1–v8, 61 HTTP routes, and 3 HTML fragments. |

## Surface Area

### Configuration

None. Runtime settings are stored in `finance_purchases.purchase_preferences` (singleton row `id = 1`) and edited through the `finance-purchases` addon on the `finance_accounts` preferences page: `purchase_number_format` (default `PUR/{{FISCAL_CODE}}/{{POSTED_SEQ}}`), `default_bank_account_id`, `signature_vnode_id`, `default_references`, and `purchase_pdf_template`.

### Services & Exported API (`plugins/finance_purchases/lib`)

- **Lifecycle**: `GetPlugin`, `Install`, `SeedExtensions`, `ProvidePhaseMeta`, `RegisterPhaseMeta`, `ProvidePhase`, `RegisterPhase`.
- **Constants**: `AllowAccess` (`"finance_purchases.access"`), `PostedPurchaseSourceDocType` (`"p_finance_purchases.PostedPurchase"`), `PurchaseReversalSourceDocType` (`"p_finance_purchases.PurchaseReversal"`).
- **Bus Service Types**:
  - `CreateDraftPurchaseFunc` (`finance_purchases.services.create_draft`)
  - `UpdateDraftPurchaseFunc` (`finance_purchases.services.update_draft`)
  - `DeleteDraftPurchaseFunc` (`finance_purchases.services.delete_draft`)
  - `SearchPurchasesFunc` (`finance_purchases.services.search_purchases`)
- **Domain & Extension Types**: `DraftPurchaseInput`, `LineInput`, `LineTaxRate`, `PurchaseSummary`, `PDFExtension`.

### HTTP Routes (`routeOwner = "finance_purchases"`)

`installRoutes` mounts **25 route specs** (**61 total routes**: 16 `GET` × 3 including `_partial`/`_nav`, 4 `QUERY` × 2 including `_partial`, and 5 `POST`). Every route is wrapped by `users.guards.auth` and checks `AllowAccess` (`finance_purchases.access`), which starts empty (fail-closed) until a deployment grants a role; superusers always bypass the check.

| Route Name | Method | Path | Handler |
| --- | --- | --- | --- |
| `hub` / `hub_query` | `GET` / `QUERY` | `/dashboard/finance-purchases` | `draftsListPage` |
| `drafts_list` / `drafts_list_query` | `GET` / `QUERY` | `/dashboard/finance-purchases/drafts` | `draftsListPage` |
| `posted_list` / `posted_list_query` | `GET` / `QUERY` | `/dashboard/finance-purchases/posted` | `postedListPage` |
| `cancelled_list` / `cancelled_list_query` | `GET` / `QUERY` | `/dashboard/finance-purchases/cancelled` | `cancelledListPage` |
| `draft_create` / `draft_create_submit` | `GET` / `POST` | `/dashboard/finance-purchases/create` | `draftCreateForm` / `draftCreateSubmit` |
| `draft_detail` | `GET` | `/dashboard/finance-purchases/i/{id}` | `draftDetailPage` |
| `draft_edit` / `draft_edit_submit` | `GET` / `POST` | `/dashboard/finance-purchases/i/{id}/edit` | `draftEditForm` / `draftEditSubmit` |
| `draft_delete` / `draft_delete_submit` | `GET` / `POST` | `/dashboard/finance-purchases/i/{id}/delete` | `draftDeleteForm` / `draftDeleteSubmit` |
| `draft_post` / `draft_post_submit` | `GET` / `POST` | `/dashboard/finance-purchases/i/{id}/post` | `draftPostForm` / `draftPostSubmit` |
| `draft_pdf_modal` | `GET` | `/dashboard/finance-purchases/i/{id}/pdf` | `draftPDFModal` |
| `posted_detail` | `GET` | `/dashboard/finance-purchases/posted/{id}` | `postedDetailPage` |
| `posted_cancel` / `posted_cancel_submit` | `GET` / `POST` | `/dashboard/finance-purchases/posted/{id}/cancel` | `postedCancelForm` / `postedCancelSubmit` |
| `posted_pdf_modal` | `GET` | `/dashboard/finance-purchases/posted/{id}/pdf` | `postedPDFModal` |
| `cancelled_detail` | `GET` | `/dashboard/finance-purchases/cancelled/{id}` | `cancelledDetailPage` |
| `cancelled_pdf_modal` | `GET` | `/dashboard/finance-purchases/cancelled/{id}/pdf` | `cancelledPDFModal` |
| `bulk_pdfs` | `GET` | `/dashboard/finance-purchases/bulk-pdfs` | `bulkPDFs` (`?tab=...&ids=1,2`) |

### Models & Migrations

Three `pgdb.Model` search catalogs are registered under `models.finance_purchases.*`: `draft_purchase` (`draft_purchases`), `posted_purchase` (`posted_purchases`), and `cancelled_purchase` (`cancelled_purchases`), all with `DefaultSearchField: "internal_number"`.

Migrations registered under `"finance_purchases"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `create_finance_purchases` | Enables `pg_trgm`; creates `purchase_number_seq`, draft/posted payment term tables, `draft_purchases`, `posted_purchases`, `cancelled_purchases`, their line and tax join tables, trigram indexes, and `purchase_preferences` (seeded with `id = 1`, `PUR/{{FISCAL_CODE}}/{{POSTED_SEQ}}`). |
| 2 | `optional_draft_purchase_line_product` | Drops `NOT NULL` on `draft_purchase_lines.product_id`, adds `product_name`, and backfills names from `finance_products.products`. `Down` deletes product-less draft lines first. |
| 3 | `purchase_line_hsn_code` | Adds `hsn_code bigint` to draft, posted, and cancelled line tables and backfills from `finance_products.products`. |
| 4 | `purchase_vnode` | Adds nullable `vnode_id` FK to `filesystem.filesystem_nodes(id)` (`ON DELETE SET NULL`) on all three purchase header tables. |
| 5 | `purchase_references_jsonb` | Replaces `reference text` with `"references" jsonb NOT NULL DEFAULT '[]'::jsonb` on all three header tables, migrating non-blank values to `[['Reference', value]]`. |
| 6 | `purchase_internal_number` | Adds `NOT NULL UNIQUE` `internal_number text COLLATE public.natural_sort` with trigram indexes on all three header tables, backfills drafts via `purchase_number_seq`, copies to posted/cancelled, and drops `UNIQUE` on `posted_purchases.number` / `cancelled_purchases.number`. |
| 7 | `purchase_preferences_default_references` | Adds `default_references jsonb NOT NULL DEFAULT '[]'::jsonb` to `purchase_preferences`. |
| 8 | `purchase_preferences_signature` | Adds indexed `signature_vnode_id` FK to `filesystem.filesystem_nodes(id)` (`ON DELETE SET NULL`) on `purchase_preferences`. |

> **Note**: `postDraftPurchaseWithJE` and `cancelPostedPurchase` also read/write a `job_id` column on `draft_purchases`, `posted_purchases`, and `cancelled_purchases` that is not created by this plugin's own migrations (v1–v8).

### PDF / Typst Templates

- Embedded default template: `lib/templates/purchase_pdf.typ.tmpl` (converted from the Rust example purchase template to Go `text/template` syntax).
- Rendered via `financecommon.RenderTypstTemplate` against `pdfRoot` (JSON names matching the Rust `PdfRoot`: `ID`, `InternalNumber`, `Number`, `References`, `PaymentReference`, `BankAccount`, `Remarks`, `Datetime*`, `DeliveryDate*`, `VendorID`, `Vendor`, `PaymentTerm`, `Taxes`, `Lines`, `Payments`, `CurrencySymbol`, `company_*`, `place_of_supply`, `PurchaseType`) plus any `PDFExtension` extras (`Sites` defaults to `[]`).
- `financecommon.PDFFuncs` is configured with `GrandTotalWords: financecommon.NumToWordsRupees(doc.GrandTotal)` and `AllowURLImages: true`.
- `pdfFilename` replaces characters outside `[A-Za-z0-9_-]` with `-` (fallback `"document"`).

### HTML Fragments (`plugins/finance_purchases/lib/fragments`)

Registers 3 named HTML fragments:

- `FragDocument` (`"lariv.finance_purchases.document"`) — `Shell`
- `FragNav` (`"lariv.finance_purchases.nav"`) — `Nav`
- `FragBody` (`"lariv.finance_purchases.body"`) — `Body` (wraps `Main` in `<lariv-modal>` only for `GET` partial requests)

Templ components and helpers: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `HubPage`, `DetailPage`, `DraftForm`, `ConfirmForm`, `PostForm`, `PDFPreview`, `PDFBulk`, `Child`, `Fail`, `WithPage`, `PageFrom`, and view structs (`Page`, `Crumb`, `SidebarItem`, `SidebarSection`, `SidebarView`, `HubRow`, `HubView`, `DetailLineRow`, `DetailView`, `DraftFormView`, `ConfirmFormView`, `PostFormView`, `PDFDoc`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := purchaselib.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("provide:", p.Provide[0].Name)
fmt.Println("register:", p.Register[0].Name)
```

Output:

```text
name: lariv.finance_purchases
version: v0.0.1
fingerprint: 695a64db-1c3e-4a7d-8e02-ead58e788af0
dependencies: 19
provide: lariv.finance_purchases.provide
register: lariv.finance_purchases.register
```

### 2. Seeding extension maps in the Provide phase

```go
app := &core.App{}
_ = (purchaselib.ProvidePhase{}).Begin(app)

for _, key := range []string{"draft_form_addons", "hub_filter_addons", "hub_table_addons", "pdf_context_addons"} {
	m, ok := app.GetItem[*map[string]any]("finance_purchases", key)
	fmt.Println(key+":", ok && m != nil)
}
```

Output:

```text
draft_form_addons: true
hub_filter_addons: true
hub_table_addons: true
pdf_context_addons: true
```

### 3. Installing models, migrations, services, routes, fragments, and addons

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")
app.SetItem(&map[string]any{}, "dashboard", "apps")
app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
_ = userslib.InstallRoleCatalog(app)
purchaselib.SeedExtensions(app)

err := purchaselib.Install(app)
routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
draftModel, hasDraft := app.GetItem[*pgdb.Model]("models", "finance_purchases", "draft_purchase")
postedSD, hasPostedSD := app.GetItem[financeaccounts.SourceDocHandler]("finance_accounts", "source_docs", purchaselib.PostedPurchaseSourceDocType)
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_purchases")

fmt.Println("err:", err)
fmt.Println("routes:", len(*routes))
fmt.Println("fragments:", len(*frags))
fmt.Println("draft model:", hasDraft, draftModel.Table)
fmt.Println("posted source doc:", hasPostedSD, postedSD.DisplayName)
fmt.Println("tile:", tile.Key, tile.Type == dashboard.PluginTypeAddon, tile.Icon)
fmt.Println("access admin/superuser:",
	userslib.Allowed(app, purchaselib.AllowAccess, userslib.RoleAdmin),
	userslib.Allowed(app, purchaselib.AllowAccess, userslib.RoleSuperuser))
```

Output:

```text
err: <nil>
routes: 61
fragments: 3
draft model: true draft_purchases
posted source doc: true Posted Purchase
tile: lariv.finance_purchases true shopping-cart
access admin/superuser: false true
```

### 4. Constructing a draft purchase payload

```go
rate, _ := formula.ParseDecimal("1500.00")
qty, _ := formula.ParseDecimal("2")
in := purchaselib.DraftPurchaseInput{
	TransactingPartyID: 12,
	Number:             "BILL-42",
	References:         [][2]string{{"PO", "PO-100"}},
	Lines: []purchaselib.LineInput{
		{
			ProductName: "Cloud Hosting",
			Rate:        rate,
			Quantity:    qty,
			TaxIDs:      []int64{3},
			TaxRates:    map[int64]purchaselib.LineTaxRate{3: {Percentage: "18", TaxType: "levied"}},
		},
	},
}
fmt.Println("party:", in.TransactingPartyID, "number:", in.Number)
fmt.Println("line:", in.Lines[0].ProductName, in.Lines[0].Quantity, "x", in.Lines[0].Rate)
fmt.Println("tax:", in.Lines[0].TaxRates[3].Percentage+"%", in.Lines[0].TaxRates[3].TaxType)
```

Output:

```text
party: 12 number: BILL-42
line: Cloud Hosting 2 x 1500
tax: 18% levied
```

## Key Design Decisions

- **Fail-closed `finance_purchases.access` allowlist**: `installRoutes` initializes `AllowAccess` to `nil` (empty), so only superusers can access purchase routes until a deployment explicitly grants roles.
- **Two distinct numbers (`internal_number` vs `number`)**: Migration v6 introduces a `UNIQUE NOT NULL` `internal_number` generated from `purchase_number_seq` and `purchase_number_format` (copied from draft → posted → cancelled), while vendor-supplied `number` is optional on drafts, required when posting, and no longer unique on posted/cancelled tables.
- **Optional product-less line items**: Draft lines may omit `product_id` as long as `product_name` is non-blank. On posting, product-less lines contribute only their tax lines to the journal preview, letting accountants add the expense/asset accounts manually in `PostForm`. `settleLineProduct` keeps `ProductDisplay` and `ProductName` consistent when reloading stored lines for editing.
- **Source-doc integration & regeneration**: Posted purchases and reversals register as `finance_accounts` source documents (`PostedPurchaseSourceDocType`, `PurchaseReversalSourceDocType`). `generatePostedPurchaseJournalEntryItems` recomputes product template + tax lines for regeneration, while `generatePurchaseReversalJournalEntryItems` negates the original entry's live items while keeping the reversal's timestamp. Deleting a posted purchase via `SourceDocHandler` deletes its linked cancelled purchase first.
- **Immutable posted/cancelled workflows**: Posted and cancelled lists omit create buttons and row Edit/Delete context menus. Edits and deletes on drafts check `NOT EXISTS (SELECT 1 FROM posted_purchases ...)` inside the write transaction.
- **422 inline form re-rendering**: `renderPage` enables `<lariv-modal>` only for `GET` partial requests. `renderFormError` forces `Modal: false` and writes HTTP `422` directly so `<lariv-form>` replaces itself inline without nesting a second modal.
- **Extension map split**: `SeedExtensions` (Provide phase) seeds `draft_form_addons`, `hub_filter_addons`, `hub_table_addons`, and `pdf_context_addons`, while `Install` (Register phase) initializes `pdf_extensions`, which is the map `pdfExtras` reads during PDF rendering.
- **Default columns & Lucene subquery filtering**: Hub tables default to `internal_number,number,transacting_party,date,total`, and all list queries compile Lucene expressions through `pgdb.LuceneIDSubquery` into `id IN (...)` clauses placed before `GROUP BY` (page query) or at the end (count query). Plain-text search also checks `"references"::text`.
- **Detail page total label note**: `DetailPage` renders `DetailView.Total` under the label `"Pre-Tax Total"`, though `handlers.go` populates it from `financecommon.ComputeDocumentGrandTotal`.
- **Tax-total parity in PDFs**: `documentTaxTotal` mirrors the embedded Typst template: it sums line taxes when every header tax name also appears on at least one line, and falls back to header taxes on the subtotal otherwise.
