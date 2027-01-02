# `plugins/`

Index of all 74 Lariv plugins, grouped by dependency tier. Most plugins follow the documentation standard established in [`core/README.md`](../core/README.md): a local `README.md` (with Mermaid lifecycle/dependency diagram, bus keys, surface area, examples, and key design decisions), idiomatic GoDoc comments across `lib`, `main.go`, and `lib/fragments` (where present), and runnable `lib/example_test.go` examples.

## Suite Dependency Graph

```mermaid
flowchart TD
    I["Infrastructure (11)"] --> W["Web & Utility Libraries (10)"]
    I --> P["Platform Services (13)"]
    W --> P
    P --> B["Business Entities & Apps (11)"]
    B --> F["Finance Suite (11)"]
    P --> H["HR Suite (6)"]
    B --> S["Script-Env Adapters (12)"]
    F --> S
    H --> S
```

## Infrastructure (11)

| Plugin | Directory |
| :--- | :--- |
| `lariv.html_template` | [html_template](./html_template/README.md) |
| `lariv.net_rpc` | [net_rpc](./net_rpc/README.md) |
| `lariv.config` | [config](./config/README.md) |
| `lariv.commands` | [commands](./commands/README.md) |
| `lariv.phase_stream` | [phase_stream](./phase_stream/README.md) |
| `lariv.migration` | [migration](./migration/README.md) |
| `lariv.script_env` | [script_env](./script_env/README.md) |
| `lariv.http_server` | [http_server](./http_server/README.md) |
| `lariv.dashboard` | [dashboard](./dashboard/README.md) |
| `lariv.pgdb` | [pgdb](./pgdb/README.md) |
| `lariv.web_components` | [web_components](./web_components/README.md) |

## Web & Utility Libraries (10)

| Plugin | Directory |
| :--- | :--- |
| `lariv.aztec` | [lariv_aztec](./lariv_aztec/README.md) |
| `lariv.qrcodejs` | [lariv_qrcodejs](./lariv_qrcodejs/README.md) |
| `lariv.markdown` | [lariv_markdown](./lariv_markdown/README.md) |
| `lariv.formula` | [lariv_formula](./lariv_formula/README.md) |
| `lariv.jsondiff` | [lariv_jsondiff](./lariv_jsondiff/README.md) |
| `lariv.milkdown` | [lariv_milkdown](./lariv_milkdown/README.md) |
| `lariv.typst` | [lariv_typst](./lariv_typst/README.md) |
| `lariv.codemirror` | [lariv_codemirror](./lariv_codemirror/README.md) |
| `lariv.grapejs` | [lariv_grapejs](./lariv_grapejs/README.md) |
| `lariv.mdbook_builder` | [lariv_mdbook](./lariv_mdbook) |

## Platform Services (13)

| Plugin | Directory |
| :--- | :--- |
| `lariv.location` | [location](./location/README.md) |
| `lariv.notifications` | [notifications](./notifications/README.md) |
| `lariv.documents_filesystem` | [documents_filesystem](./documents_filesystem/README.md) |
| `lariv.filesystem_sync` | [filesystem_sync](./filesystem_sync/README.md) |
| `lariv.filesystem_sync_archive` | [filesystem_sync_archive](./filesystem_sync_archive/README.md) |
| `lariv.filesystem_sync_git` | [filesystem_sync_git](./filesystem_sync_git) |
| `lariv.pwa` | [pwa](./pwa/README.md) |
| `lariv.logging` | [logging](./logging/README.md) |
| `lariv.otp` | [otp](./otp/README.md) |
| `lariv.users` | [users](./users/README.md) |
| `lariv.documents` | [documents](./documents/README.md) |
| `lariv.llm_assistant` | [llm_assistant](./llm_assistant/README.md) |
| `lariv.filesystem` | [filesystem](./filesystem/README.md) |

## Business Entities & Productivity Apps (11)

| Plugin | Directory |
| :--- | :--- |
| `lariv.crm` | [crm](./crm/README.md) |
| `lariv.transacting_party` | [transacting_party](./transacting_party/README.md) |
| `lariv.contacts` | [contacts](./contacts/README.md) |
| `lariv.bank_accounts` | [bank_accounts](./bank_accounts/README.md) |
| `lariv.companies` | [companies](./companies/README.md) |
| `lariv.todo` | [todo](./todo/README.md) |
| `lariv.inventory` | [inventory](./inventory/README.md) |
| `lariv.tasks` | [tasks](./tasks/README.md) |
| `lariv.website` | [website](./website/README.md) |
| `lariv.blog` | [blog](./blog) |
| `lariv.mdbook` | [mdbook](./mdbook) |

## Finance Suite (11)

| Plugin | Directory |
| :--- | :--- |
| `lariv.finance_common` | [finance_common](./finance_common/README.md) |
| `lariv.finance_accounts` | [finance_accounts](./finance_accounts/README.md) |
| `lariv.finance_taxes` | [finance_taxes](./finance_taxes/README.md) |
| `lariv.finance_products` | [finance_products](./finance_products/README.md) |
| `lariv.finance_transacting_parties` | [finance_transacting_parties](./finance_transacting_parties/README.md) |
| `lariv.finance_creditnotes` | [finance_creditnotes](./finance_creditnotes/README.md) |
| `lariv.finance_payments` | [finance_payments](./finance_payments/README.md) |
| `lariv.finance_invoices` | [finance_invoices](./finance_invoices/README.md) |
| `lariv.finance_invoices_log` | [finance_invoices_log](./finance_invoices_log/README.md) |
| `lariv.finance_purchases` | [finance_purchases](./finance_purchases/README.md) |
| `lariv.finance_transaction_documents` | [finance_transaction_documents](./finance_transaction_documents/README.md) |

## HR Suite (6)

| Plugin | Directory |
| :--- | :--- |
| `lariv.hr` | [hr](./hr/README.md) |
| `lariv.hr_id_cards` | [hr_id_cards](./hr_id_cards/README.md) |
| `lariv.hr_attendance` | [hr_attendance](./hr_attendance/README.md) |
| `lariv.hr_holidays` | [hr_holidays](./hr_holidays/README.md) |
| `lariv.hr_leaves` | [hr_leaves](./hr_leaves/README.md) |
| `lariv.hr_overtime` | [hr_overtime](./hr_overtime/README.md) |
| `lariv.hr_salary` | [hr_salary](./hr_salary/README.md) |

## `*_script_env` Adapters (18)

| Plugin | Directory |
| :--- | :--- |
| `lariv.addresses_script_env` | [addresses_script_env](./addresses_script_env/README.md) |
| `lariv.companies_script_env` | [companies_script_env](./companies_script_env/README.md) |
| `lariv.contacts_script_env` | [contacts_script_env](./contacts_script_env/README.md) |
| `lariv.crm_script_env` | [crm_script_env](./crm_script_env/README.md) |
| `lariv.documents_script_env` | [documents_script_env](./documents_script_env/README.md) |
| `lariv.finance_accounts_script_env` | [finance_accounts_script_env](./finance_accounts_script_env/README.md) |
| `lariv.finance_invoices_script_env` | [finance_invoices_script_env](./finance_invoices_script_env/README.md) |
| `lariv.finance_products_script_env` | [finance_products_script_env](./finance_products_script_env/README.md) |
| `lariv.finance_purchases_script_env` | [finance_purchases_script_env](./finance_purchases_script_env/README.md) |
| `lariv.finance_taxes_script_env` | [finance_taxes_script_env](./finance_taxes_script_env/README.md) |
| `lariv.hr_attendance_script_env` | [hr_attendance_script_env](./hr_attendance_script_env/README.md) |
| `lariv.hr_holidays_script_env` | [hr_holidays_script_env](./hr_holidays_script_env/README.md) |
| `lariv.hr_id_cards_script_env` | [hr_id_cards_script_env](./hr_id_cards_script_env/README.md) |
| `lariv.hr_leaves_script_env` | [hr_leaves_script_env](./hr_leaves_script_env/README.md) |
| `lariv.hr_overtime_script_env` | [hr_overtime_script_env](./hr_overtime_script_env/README.md) |
| `lariv.hr_salary_script_env` | [hr_salary_script_env](./hr_salary_script_env/README.md) |
| `lariv.hr_script_env` | [hr_script_env](./hr_script_env/README.md) |
| `lariv.transacting_party_script_env` | [transacting_party_script_env](./transacting_party_script_env/README.md) |
| `lariv.website_script_env` | [website_script_env](./website_script_env/README.md) |

## Verifying Documentation & Examples

```bash
go test -run '^Example' ./plugins/...
go vet ./plugins/...
go doc ./plugins/<name>/lib
```
