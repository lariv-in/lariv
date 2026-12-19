# `lariv.bank_accounts`

`lariv.bank_accounts` (`v0.0.1`, fingerprint `59165b39-004a-446d-a5f0-9da3f956fdcb`) manages bank account records linked by IFSC code to a daily-synced Razorpay branch directory (`bank_accounts.banks`), publishes CRUD and listing services on `core.App`, and serves role-gated HTML UI routes plus bank-account and IFSC pickers.

## Lifecycle & Dependencies

`lariv.bank_accounts` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.bank_accounts.register`, fingerprint `2317f683-3df8-4c03-805d-b0d089e6893d`) with no `Provide`, `Run`, or teardown work (`RegisterPhase.End` is a no-op). The background IFSC directory syncer is attached via `httplib.RegisterServeStartup` so it runs only when serving HTTP (not during migrations or seeds).

```mermaid
flowchart TD
    PG["lariv.pgdb<br/>(provide_pgdb, register_pgdb_config)"]
    MG["lariv.migration<br/>(provide_migration)"]
    HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
    WC["lariv.web_components<br/>(provide_web_components, register_routes)"]
    US["lariv.users<br/>(lariv.users.register)"]
    DB["lariv.dashboard<br/>(provide, register)"]
    CM["lariv.codemirror<br/>(provide, register)"]
    HT["lariv.html_template"]

    R["Register: lariv.bank_accounts.register<br/>(Install)"]
    S["Serve Startup Hook<br/>(daily Razorpay IFSC sync)"]

    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    DB --> R
    CM --> R
    HT -.->|"plugin dep"| R

    R --> I1["Register models.lariv.bank & bank_account +<br/>migrations v1–v3"]
    I1 --> I2["Publish 5 bank_accounts.services.* funcs"]
    I2 --> I3["Register 3 HTML fragments &<br/>30 routes (AllowAccess = [RoleAdmin])"]
    I3 --> I4["Register dashboard.apps.lariv.bank_accounts tile"]
    I3 --> S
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

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `models.lariv.bank` | `*pgdb.Model` | Written (Register), Read | Column catalog for `bank_accounts.banks` (`DefaultSearchField: "ifsc"`, `SubstringSearch: true`). |
| `models.lariv.bank_account` | `*pgdb.Model` | Written (Register), Read | Column catalog for `bank_accounts.bank_accounts` (`DefaultSearchField: "name"`, `ManyToOne` `"bank"` -> `banks.ifsc`). |
| `bank_accounts.services.create_bank_account` | `CreateBankAccountFunc` | Written (Register) | Validates `name`, `account_number`, and IFSC existence, then inserts a bank account. |
| `bank_accounts.services.update_bank_account` | `UpdateBankAccountFunc` | Written (Register) | Validates positive `accountID`, required fields, and IFSC existence, then updates the account. |
| `bank_accounts.services.delete_bank_account` | `DeleteBankAccountFunc` | Written (Register) | Validates positive `accountID`, then deletes the bank account (`NotFoundError` if missing). |
| `bank_accounts.services.get_bank_account` | `GetBankAccountFunc` | Written (Register) | Validates positive `accountID`, then loads the account joined with `bank_name`/`branch_name`. |
| `bank_accounts.services.list_bank_accounts` | `ListBankAccountsFunc` | Written (Register) | Searches, sorts, and paginates bank accounts with all columns enabled (`enabled = nil`). |
| `dashboard.apps.lariv.bank_accounts` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "lariv.bank_accounts"`, `VerboseName: "Bank Accounts"`, `Icon: "building-bank"`, `Roles: [RoleAdmin]`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `bank_accounts` migrations v1 (`create_bank_accounts`), v2 (`create_banks_directory`), v3 (`bank_accounts_ifsc_fk`). |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Mutated (Register) | Mounts 30 routes owned by `"bank_accounts"`. |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Mutated (Register) | Registers `lariv.bank_accounts.document`, `lariv.bank_accounts.nav`, `lariv.bank_accounts.body`. |
| `users.allowlists` | `*allowlists` | Mutated (Register), Read | Seeds `AllowAccess` (`"bank_accounts.access"`) with `[users.RoleAdmin]` via `users.SetAllowlist`. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route resolution) | Wraps every mounted route to enforce authentication. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves `(userID, role, superuser, ok)` for allowlist enforcement. |
| `db.pg` | `*pgxpool.Pool` | Read (request/service/sync time) | Shared PostgreSQL pool for all queries and directory syncs. |

## Surface Area

### HTTP Routes (`routeOwner = "bank_accounts"`)

All routes require `users.guards.auth` plus `roleAllowed` (superusers always pass; non-superusers must be on `AllowAccess = "bank_accounts.access"`, seeded with `users.RoleAdmin`). `routeTable` defines 13 base specs (30 total routes including `/partials/...` for `GET`/`QUERY` and `/nav/...` for `GET`).

| Route Name | Method | Path | Behavior |
| --- | --- | --- | --- |
| `list` / `list_query` | `GET` / `QUERY` | `/dashboard/bank-accounts` | Paginated, sortable (`Name`, `Account Number`, `IFSC`, `Bank`), column-filtered account list with Lucene search |
| `create` / `create_submit` | `GET` / `POST` | `/dashboard/bank-accounts/create` | Create account form (modal on partial `GET`) and submit handler using `FinishFkeyOrRedirect` |
| `select` / `select_query` | `GET` / `QUERY` | `/dashboard/bank-accounts/pick` | Bank-account foreign-key picker modal (`for`, `multi=1`, sortable, column picker, Lucene search) |
| `bank_select` / `bank_select_query` | `GET` / `QUERY` | `/dashboard/bank-accounts/banks/pick` | IFSC branch picker modal over `bank_accounts.banks` (sortable by `IFSC`, `Bank`, `Branch`, `City`) |
| `detail` | `GET` | `/dashboard/bank-accounts/{id}` | Account detail view showing account number, IFSC, bank name, and branch name |
| `edit` / `edit_submit` | `GET` / `POST` | `/dashboard/bank-accounts/{id}/edit` | Edit account form (modal on partial `GET`) and submit handler |
| `delete` / `delete_submit` | `GET` / `POST` | `/dashboard/bank-accounts/{id}/delete` | Delete confirmation form and submit handler |

### Models & Migrations

- **Models**:
  - `BankModel(app)` returns `models.lariv.bank` (`bank_accounts.banks`, `DefaultSearchField: "ifsc"`, `SubstringSearch: true` on `ifsc`). Exposes 18 searchable fields (`id`, `created_at`, `updated_at`, `bank_name`, `bank_code`, `ifsc`, `branch_name`, `center`, `district`, `state`, `city`, `micr`, `swift`, `bank_type`, `imps`, `rtgs`, `neft`, `upi`). The Go `Bank` struct additionally carries `Address`, `Contact`, `ISO3166`, `ACHCredit`, `ACHDebit`, `APBS`, and `NACHDebit`.
  - `BankAccountModel(app)` returns `models.lariv.bank_account` (`bank_accounts.bank_accounts`, `DefaultSearchField: "name"`, `SubstringSearch: true` on `ifsc_code`). Attaches a `pgdb.ManyToOne` constraint named `"bank"` referencing `bank.ifsc` so Lucene queries traverse bank metadata (e.g. `bank.bank_name:"HDFC Bank"`).
- **Migrations** (schema `bank_accounts`):
  - v1 `create_bank_accounts`: enables `pg_trgm` in `public`, creates `bank_accounts` with `COLLATE "C"` text columns (`name`, `account_number`, legacy free-text `bank`) and GIN trigram indexes on all three.
  - v2 `create_banks_directory`: creates `banks` (unique `ifsc`, `COLLATE "C"`, btree `idx_banks_bank_code`, GIN trigram indexes on `bank_name`, `branch_name`, and `city` — intentionally no trigram index on `ifsc`) and `bank_directory_syncs` (`id bigint PRIMARY KEY`, `last_success_at timestamptz NOT NULL`).
  - v3 `bank_accounts_ifsc_fk`: adds nullable `ifsc_code text COLLATE "C"` with FK `fk_bank_accounts_ifsc_code REFERENCES banks(ifsc) ON UPDATE CASCADE ON DELETE RESTRICT`, adds btree `idx_bank_accounts_ifsc_code`, drops `idx_bank_accounts_bank_trgm`, and drops the legacy `bank` column.

### Background IFSC Directory Sync (`lib/sync.go`)

Registered via `httplib.RegisterServeStartup` and guarded by a package-level `syncStarted atomic.Bool`:

- Reads `last_success_at` from `bank_accounts.bank_directory_syncs WHERE id = 1`.
- Syncs immediately when never synced or after `24h` (`syncInterval`); sleeps until `last_success_at + 24h` otherwise; retries after `1h` (`retryAfterFailure`) on error.
- Fetches the latest release tag from `https://api.github.com/repos/razorpay/ifsc/releases/latest` (`User-Agent: lariv-bank-accounts/0.1`, 5-minute client timeout), then downloads `banks.json`, `sublet.json`, and `IFSC.csv`.
- Resolves each row's `bank_code` via `sublet.json` before falling back to the first 4 runes of `IFSC`, skips rows without `IFSC`, deduplicates repeated IFSCs keeping the last row, and joins bank metadata (`ach_credit`, `ach_debit`, `apbs`, `nach_debit`, `bank_type`).
- Upserts in chunks of `1000` rows inside transactions with `set_config('app.audit_disabled', 'true', true)` (and does the same when updating `bank_directory_syncs`).

### Bus Services & Exported API (`plugins/bank_accounts/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`.
- **Route allowlist**: `AllowAccess` (`"bank_accounts.access"`).
- **Models & errors**: `BankAccount`, `BankAccountWrite`, `Bank` (with `DisplayLabel() string`), `BankAccountModel`, `BankModel`, `ValidationError` (422), `NotFoundError` (404), `ForbiddenError` (403).
- **Service signatures**: `CreateBankAccountFunc`, `UpdateBankAccountFunc`, `DeleteBankAccountFunc`, `GetBankAccountFunc`, `ListBankAccountsFunc`.

### Configuration

`lariv.bank_accounts` has no plugin-specific TOML config block.

### HTML Fragments & Components (`plugins/bank_accounts/lib/fragments`)

Registers 3 named fragments on `html_frags`:

- `FragDocument` (`lariv.bank_accounts.document`) — full HTML shell with `<lariv-layout-topbar>` and `webcomponents.TopbarButtons`.
- `FragNav` (`lariv.bank_accounts.nav`) — `<lariv-layout-sidebar>` partial carrying `data-lariv-title`.
- `FragBody` (`lariv.bank_accounts.body`) — main body partial, wrapping in `<lariv-modal>` only when `Page.Modal` is true.

Templ components: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ErrorPage`, `AccountForm`, `DeleteConfirm`, `ListPage`, `PickerPage`, `DetailPage`, `BankPickerPage`.
View models & helpers: `Page`, `WithPage`, `PageFrom`, `Crumb`, `SidebarView`, `SidebarSection`, `SidebarItem`, `BankAccountRow`, `ListView`, `PickerView`, `DetailView`, `FormView`, `DeleteView`, `BankRow`, `BankPickerView`, `Child`, `Fail`.

Table storage keys: `bank-accounts-list` (main list), `bank-accounts-picker` (account FK picker), and `bank-accounts-banks-picker` (IFSC branch picker).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres or network required).

### 1. Formatting IFSC picker labels

```go
bank := "HDFC Bank"
branch := "Andheri"
full := bankaccountslib.Bank{IFSC: "HDFC0001234", BankName: &bank, BranchName: &branch}
bankOnly := bankaccountslib.Bank{IFSC: "HDFC0001234", BankName: &bank}
branchOnly := bankaccountslib.Bank{IFSC: "HDFC0001234", BranchName: &branch}
ifscOnly := bankaccountslib.Bank{IFSC: "HDFC0001234"}

fmt.Println(full.DisplayLabel())
fmt.Println(bankOnly.DisplayLabel())
fmt.Println(branchOnly.DisplayLabel())
fmt.Println(ifscOnly.DisplayLabel())
```

Output:

```text
HDFC0001234 — HDFC Bank / Andheri
HDFC0001234 — HDFC Bank
HDFC0001234 — Andheri
HDFC0001234
```

### 2. Installing `lariv.bank_accounts` in memory

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
frags := map[string]httplib.HTMLFrag{}
app.SetItem(&routes, "routes")
app.SetItem(&frags, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")

if err := bankaccountslib.Install(app); err != nil {
	fmt.Println("error:", err)
	return
}
acctModel, err := bankaccountslib.BankAccountModel(app)
if err != nil {
	fmt.Println("account model error:", err)
	return
}
bankModel, err := bankaccountslib.BankModel(app)
if err != nil {
	fmt.Println("bank model error:", err)
	return
}
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.bank_accounts")
fmt.Printf("account model: %s.%s (search: %s)\n", acctModel.Schema, acctModel.Table, acctModel.DefaultSearchField)
fmt.Printf("bank model: %s.%s (search: %s)\n", bankModel.Schema, bankModel.Table, bankModel.DefaultSearchField)
fmt.Printf("tile: %s (%s) -> %s\n", tile.VerboseName, tile.Icon, tile.Route)
fmt.Printf("routes: %d, fragments: %d\n", len(routes), len(frags))
```

Output:

```text
account model: bank_accounts.bank_accounts (search: name)
bank model: bank_accounts.banks (search: ifsc)
tile: Bank Accounts (building-bank) -> GET /dashboard/bank-accounts
routes: 30, fragments: 3
```

## Key Design Decisions

- **No-trigram IFSC substring search**: `ifsc` and `ifsc_code` are fixed-format codes, so both models set `SubstringSearch: true` (case-insensitive `ILIKE`) with no GIN trigram index on `ifsc`. Bank name, branch name, and city carry trigram indexes for fuzzy search.
- **Nullable DB column, required in application**: Migration v3 keeps `bank_accounts.ifsc_code` nullable in PostgreSQL so pre-existing rows survive the migration from free-text `bank`, while `createBankAccount` and `updateBankAccount` enforce a non-empty, normalized IFSC present in `bank_accounts.banks` (`ON DELETE RESTRICT` prevents removing referenced branches).
- **Serve-only, audit-quiet IFSC sync**: `installSync` registers via `httplib.RegisterServeStartup` so CLI migrations/seeds do not hit GitHub. Bulk upserts and sync-marker updates set transaction-local `app.audit_disabled = 'true'` to prevent flooding `logging.logs`. Note that the background goroutine uses `context.Background()` and runs for the process lifetime.
- **No-double-modal rendering**: `createForm` and `editForm` set `Page.Modal = true`, and `renderPage` wraps output in `<lariv-modal>` only for partial `GET` requests. Non-200 responses render directly so 422/404 status codes reach the client.
- **HTTP `QUERY` body handling**: `requestValues` reads up to `1 MiB` of a `QUERY` body (supporting `multipart/form-data` and `application/x-www-form-urlencoded`), seeding with URL query parameters and letting body keys override matching URL keys. For `POST`/`PUT`, it parses multipart or form bodies and returns `r.Form`.
- **Error responses over redirects on missing IDs**: Unlike `lariv.contacts`, `detailPage`, `editForm`, `editSubmit`, and `deleteForm` return structured error pages (`422` for invalid ID, `404` for not found) via `d.fail`. `createSubmit` and `editSubmit` pass `statusFor(err)` directly for non-500 errors.
- **Column-driven SQL projection**: `listBankAccounts` always selects `ba.id` and projects only enabled columns from `webcomponents.ParseColumns`. `BranchName` is fetched only on single-row detail/edit lookups via `bankAccountSelect`.
- **Relation traversal in Lucene**: Linking `bank_accounts.ifsc_code` to `models.lariv.bank.ifsc` via `pgdb.ManyToOne` (`ConstraintName: "bank"`) allows Lucene filters such as `bank.bank_name:"HDFC Bank"` without custom SQL.
