# `lariv.finance_transaction_documents`

`lariv.finance_transaction_documents` (`v0.0.1`, fingerprint `9b2d4e61-7c38-4f1a-b5e2-8d4c6f0a3e19`) bridges `lariv.finance_accounts` (transactions and transaction templates) with `lariv.documents` (documents and document templates). It installs two join tables and `pgdb` models, embeds linked-record tables and picker inputs into both plugins' detail/form pages via addons, auto-creates and links a document after a transaction is created from a template, injects transaction template variables into document Lua scripts, and documents that behavior in the Documents Lua tooltip.

## Lifecycle & Dependencies

`lariv.finance_transaction_documents` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.finance_transaction_documents.register`, fingerprint `4f8a2c31-9e14-4d6b-8a0f-3c5d7e9b1a24`) with no `Provide` phase, no HTTP routes, and no teardown (`RegisterPhase.End` is a no-op).

```mermaid
flowchart LR
    subgraph External["External Plugin Phases"]
        PG["lariv.pgdb<br/>(provide, register_config)"]
        MG["lariv.migration<br/>(provide)"]
        HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
        WC["lariv.web_components<br/>(provide, register_route)"]
        US["lariv.users<br/>(register)"]
        DO["lariv.documents<br/>(provide, register)"]
        FA["lariv.finance_accounts<br/>(provide, register)"]
    end

    subgraph R["Register"]
        IN["lariv.finance_transaction_documents.register<br/>(Install)"]
        MI["migration v1<br/>(2 join tables)"]
        MO["2 pgdb.Models"]
        FA_A["finance_accounts addons & hook<br/>(2 detail, 2 form, 1 after-commit)"]
        DO_A["documents addons & patches<br/>(2 detail, lua defaults, lua tooltip)"]
    end

    PG --> IN
    MG --> IN
    HS --> IN
    WC --> IN
    US --> IN
    DO --> IN
    FA --> IN
    IN --> MI --> MO --> FA_A --> DO_A
```

Phase metadata exported from `plugins/finance_transaction_documents/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `RegisterPhaseMeta` | `lariv.finance_transaction_documents.register` | Register | `4f8a2c31-9e14-4d6b-8a0f-3c5d7e9b1a24` |

Plugin dependencies (`GetPlugin().Dependencies`):

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.documents` | `v0.0.1` | `ab608158-26ad-4680-9dbb-5bccc047e373` |
| `lariv.finance_accounts` | `v0.0.1` | `aead75db-d96a-4b23-aa6b-258a52e758b9` |

`RegisterPhaseMeta` declares 12 phase dependencies: `pgdblib.ProvidePgDBPhaseMeta`, `pgdblib.RegisterPgDBConfigPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `userslib.RegisterPhaseMeta`, `documentslib.ProvidePhaseMeta`, `documentslib.RegisterPhaseMeta`, `financeaccountslib.ProvidePhaseMeta`, and `financeaccountslib.RegisterPhaseMeta`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `models.finance_transaction_documents.transaction_document` | `*pgdb.Model` | Written (Register) | Model for `finance_transaction_documents.transaction_documents`. |
| `models.finance_transaction_documents.transaction_template_document_template` | `*pgdb.Model` | Written (Register) | Model for `finance_transaction_documents.transaction_template_document_templates`. |
| `finance_accounts.custom_doc_detail_addons.lariv.finance_transaction_documents` | `financeaccounts.DetailAddon` | Written (Register) | Renders linked Documents table (or `—` field) on transaction detail pages (`Order: 10`). |
| `finance_accounts.custom_doc_form_addons.lariv.finance_transaction_documents` | `financeaccounts.FormAddon` | Written (Register) | Renders multi-document picker (`document_ids`) and replaces join rows on save (`Order: 10`). |
| `finance_accounts.template_detail_addons.lariv.finance_transaction_documents` | `financeaccounts.DetailAddon` | Written (Register) | Renders linked Document Template field on transaction template detail pages (`Order: 10`). |
| `finance_accounts.template_form_addons.lariv.finance_transaction_documents` | `financeaccounts.FormAddon` | Written (Register) | Renders single Document Template picker (`document_template_id`) and upserts/deletes the link on save (`Order: 10`). |
| `finance_accounts.custom_doc_from_template_hooks.lariv.finance_transaction_documents` | `financeaccounts.CustomDocFromTemplateHook` | Written (Register) | After-commit hook that creates a Document from the linked Document Template (with concrete Lua variable values) and links it to the new transaction (`Order: 10`). |
| `documents.detail_addons` (via `documents.RegisterDetailAddon`) | addon callback | Mutated (Register) | Renders linked Transactions table on document detail pages (`Order: 10`). |
| `documents.template_detail_addons` (via `documents.RegisterTemplateDetailAddon`) | addon callback | Mutated (Register) | Renders linked Transaction Templates table (with `Remarks` sub-column) on document template detail pages (`Order: 10`). |
| `documents.template_defaults_patches` (via `documents.RegisterTemplateDefaultsPatch`) | patch callback | Mutated (Register) | Prepends default `local <var> = <val>` declarations from linked transaction templates' variable schemas. |
| `documents.lua_tooltip_patches` (via `documents.RegisterLuaTooltipPatch`) | patch callback | Mutated (Register) | Appends documentation about injected transaction template variables and `accepted_unit` conversion. |
| `documents.services.get_document_template` | `documents.GetDocumentTemplateFunc` | Read (after-commit hook) | Loads linked document template defaults (`DefaultContent`, `DefaultLuaScript`, `TagIDs`). |
| `documents.services.create_document` | `documents.CreateDocumentFunc` | Read (after-commit hook) | Creates the linked document after a transaction is created from a template. |
| `db.pg` | `*pgxpool.Pool` | Read (addon/hook time) | Shared PostgreSQL pool for all join table queries. |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers migration v1 (`initial_schema`). |

`lariv.finance_transaction_documents` publishes **no** bus services of its own.

## Surface Area

### Configuration & Routes

- **Configuration**: None.
- **HTTP Routes**: None. All UI surfaces are injected into `lariv.finance_accounts` and `lariv.documents` pages via registered addons.
- **Registered HTML Fragments**: None. Addons render `templ` components from `lib/fragments` directly.

### Exported API (`plugins/finance_transaction_documents/lib`)

- **Lifecycle**: `GetPlugin`, `Install`, `RegisterPhaseMeta`, `RegisterPhase`.
- **Types**: `TransactionDocument`, `TransactionTemplateDocumentTemplate`, `LinkedRecord`.

### Models & Migrations

Migration registered under `"finance_transaction_documents"`:

| Version | Name | Summary |
| --- | --- | --- |
| 1 | `initial_schema` | Creates `transaction_documents` (many-to-many between `finance_accounts.custom_source_docs` and `documents.documents`, `UNIQUE (custom_source_doc_id, document_id)`, `ON DELETE CASCADE`) and `transaction_template_document_templates` (at most one `documents.document_templates` per `finance_accounts.custom_source_doc_templates`, `UNIQUE (custom_source_doc_template_id)`, `ON DELETE CASCADE`), plus indexes on all four FK columns. `Down` drops both tables. |

### UI Components (`plugins/finance_transaction_documents/lib/fragments`)

- `LinkedTable(LinkedTableView)` — renders a `<lariv-table>` list view (with optional `SubLabel` column) when rows exist, or `<lariv-field-text label={ v.Title }>—</lariv-field-text>` when empty.
- `DocumentPickerInput(itemsJSON)` — `<lariv-input-many-to-many name="document_ids" href="/dashboard/documents/select">`.
- `DocumentTemplatePickerInput(value, display)` — `<lariv-input-foreign-key name="document_template_id" href="/dashboard/document-templates/select">`.
- View structs: `LinkedRow`, `LinkedTableView`.

### Lua Variable Injection & Post-Commit Hook

1. **Template defaults patch** (`prependLuaVarsForDocumentTemplate`): when opening a document from a Document Template, queries all linked Transaction Templates in link order, parses each template's `variables` JSON (supporting both shorthand `"decimal"` and object `{"type":"weight","accepted_unit":"kg"}` forms), and prepends sorted `local <name> = <default>` declarations (`0` for numeric `lariv.formula` types, `nil` otherwise, annotated with `-- <type> (<unit>)` when `accepted_unit` is not empty or `"None"`).
2. **After-commit hook** (`CustomDocFromTemplateHook`): when a transaction is created from a Transaction Template that has a linked Document Template, converts each concrete measurement in `ev.VariableValues` to the variable's `accepted_unit` in `ev.VariableSchema` (matching `financecommon.EvaluateTemplateLines`), prepends the `local` lines to `docTpl.DefaultLuaScript`, calls `documents.services.create_document`, and links the new document to `ev.CustomSourceDocID`.
3. **Lua tooltip patch**: appends a short reference explaining the injected `local` variables and `accepted_unit` conversion to the Documents Lua editor tooltip.

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Inspecting plugin metadata

```go
p := txdocslib.GetPlugin()
fmt.Println("name:", p.Name)
fmt.Println("version:", p.Version)
fmt.Println("fingerprint:", p.Fingerprint)
fmt.Println("dependencies:", len(p.Dependencies))
fmt.Println("register:", p.Register[0].Name)
fmt.Println("register deps:", len(p.Register[0].Dependencies))
```

Output:

```text
name: lariv.finance_transaction_documents
version: v0.0.1
fingerprint: 9b2d4e61-7c38-4f1a-b5e2-8d4c6f0a3e19
dependencies: 8
register: lariv.finance_transaction_documents.register
register deps: 12
```

### 2. Installing models, migrations, addons, and Lua patches

```go
app := &core.App{}
app.SetItem(&migration.Registry{}, "migrations")
financeaccounts.SeedExtensions(app)
_ = (documents.ProvidePhase{}).Begin(app)

err := (txdocslib.RegisterPhase{}).Begin(app)
txDocModel, hasTxDoc := app.GetItem[*pgdb.Model]("models", "finance_transaction_documents", "transaction_document")
tplModel, hasTpl := app.GetItem[*pgdb.Model]("models", "finance_transaction_documents", "transaction_template_document_template")
tip := documents.BuildLuaTooltip(context.Background(), app)

fmt.Println("err:", err)
fmt.Println("tx doc model:", hasTxDoc, txDocModel.Table)
fmt.Println("tpl model:", hasTpl, tplModel.Table)
fmt.Println("tooltip mentions accepted_unit:", strings.Contains(tip, "accepted_unit"))
```

Output:

```text
err: <nil>
tx doc model: true transaction_documents
tpl model: true transaction_template_document_templates
tooltip mentions accepted_unit: true
```

### 3. Rendering a `LinkedRecord` inside `fragments.LinkedTable`

```go
rec := txdocslib.LinkedRecord{
	ID:    7,
	Label: "DOC-001 — Agreement",
	Sub:   "Agreement",
	Href:  "/dashboard/documents/7",
}
var buf bytes.Buffer
_ = fragments.LinkedTable(fragments.LinkedTableView{
	Title:      "Documents",
	StorageKey: "finance-tx-documents",
	ColLabel:   "Document",
	Rows:       []fragments.LinkedRow{{Label: rec.Label, Sub: rec.Sub, Href: rec.Href}},
}).Render(context.Background(), &buf)

fmt.Println("has table:", strings.Contains(buf.String(), `title="Documents"`))
fmt.Println("has link:", strings.Contains(buf.String(), `href="/dashboard/documents/7"`))
```

Output:

```text
has table: true
has link: true
```

## Key Design Decisions

- **Pure bridge plugin (no own routes or services)**: All UI appears inline inside `lariv.finance_accounts` and `lariv.documents` via their extension registries, keeping ownership of transaction and document lifecycles in their respective plugins.
- **Asymmetric cardinality**: Transactions and Documents are **many-to-many** (`transaction_documents`), while each Transaction Template links to **at most one** Document Template (`UNIQUE (custom_source_doc_template_id)`), enabling unambiguous auto-creation when a transaction is spawned from a template.
- **Cascade deletes on join rows**: Both join tables use `ON UPDATE CASCADE ON DELETE CASCADE` on all foreign keys so deleting a transaction, document, or template cleans up link rows automatically without blocking parent deletes.
- **Unit-consistent Lua variable injection**: `buildLuaVarPrefixFromValues` converts each `formula.VariableValues` measurement to its schema `accepted_unit` before emitting `local <name> = <val>`, keeping Lua scripts aligned with `financecommon.EvaluateTemplateLines`. Both `buildLuaVarPrefix` and `buildLuaVarPrefixFromValues` sort variable names for deterministic output.
- **Graceful hook degradation**: The after-commit hook silently returns `nil` if `documents.services.get_document_template` or `documents.services.create_document` is not registered, and `prependLuaVarsForDocumentTemplate` returns the original script unchanged if `db.pg` is unavailable or no template is linked.
- **POST validation round-trip**: When re-rendering form addons after a `POST`, the transaction and template form addons rebuild picker selections from the submitted `document_ids` / `document_template_id` values (`#<id>` fallback label) instead of querying the old DB state.
- **Hardcoded target URLs**: `store.go` and `fragments/pages.templ` currently emit literal paths (`/dashboard/documents/`, `/dashboard/documents/select`, `/dashboard/document-templates/`, `/dashboard/document-templates/select`, `/dashboard/finance/custom-source-docs/`, `/dashboard/finance/transaction-templates/`) rather than resolving routes via `httplib.Path`.
