# `lariv.contacts`

`lariv.contacts` (`v0.0.1`, fingerprint `d5be0c53-600e-45c9-9299-646209a8d13e`) manages contact records optionally linked to companies (`companies.companies`), publishes CRUD and search services on `core.App`, and serves role-gated HTML UI routes, reach-action links (`tel:`, WhatsApp, `mailto:`), and modal pickers.

## Lifecycle & Dependencies

`lariv.contacts` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.contacts.register`, fingerprint `4689fb99-4a84-4245-bf42-dd8a174b758e`) with no `Provide`, `Run`, or teardown work (`RegisterPhase.End` is a no-op).

```mermaid
flowchart TD
    PG["lariv.pgdb<br/>(provide_pgdb, register_pgdb_config)"]
    MG["lariv.migration<br/>(provide_migration)"]
    HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
    WC["lariv.web_components<br/>(provide_web_components, register_routes)"]
    US["lariv.users<br/>(lariv.users.register)"]
    DB["lariv.dashboard<br/>(provide, register)"]
    CM["lariv.codemirror<br/>(provide, register)"]
    CO["lariv.companies<br/>(provide, register)"]
    HT["lariv.html_template"]

    R["Register: lariv.contacts.register<br/>(Install)"]

    PG --> R
    MG --> R
    HS --> R
    WC --> R
    US --> R
    DB --> R
    CM --> R
    CO --> R
    HT -.->|"plugin dep"| R

    R --> I1["Register models.lariv.contact &<br/>contacts migration v1 (create_contacts)"]
    I1 --> I2["Publish 5 contacts.services.* funcs"]
    I2 --> I3["Register 3 HTML fragments &<br/>25 routes (AllowAccess = [RoleAdmin])"]
    I3 --> I4["Register dashboard.apps.lariv.contacts tile"]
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
| `lariv.companies` | `v0.0.1` | `332f61c9-30eb-4840-919e-6ed77db50542` |

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `models.lariv.contact` | `*pgdb.Model` | Written (Register), Read | Column catalog for `contacts.contacts` (`DefaultSearchField: "name"`). |
| `contacts.services.create_contact` | `CreateContactFunc` | Written (Register) | Validates `name` and optional `company_id`, then inserts a contact. |
| `contacts.services.update_contact` | `UpdateContactFunc` | Written (Register) | Validates positive `contactID`, `name`, and optional `company_id`, then updates a contact. |
| `contacts.services.delete_contact` | `DeleteContactFunc` | Written (Register) | Validates positive `contactID`, then deletes the contact (`NotFoundError` if missing). |
| `contacts.services.get_contact` | `GetContactFunc` | Written (Register) | Validates positive `contactID`, then loads the contact (`NotFoundError` if missing). |
| `contacts.services.search_contacts` | `SearchContactsFunc` | Written (Register) | Case-insensitive `LIKE` search across `name`, `email`, and `phone` (default limit 20, max 50). |
| `dashboard.apps.lariv.contacts` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "lariv.contacts"`, `VerboseName: "Contacts"`, `Icon: "address-book"`, `Roles: [RoleAdmin]`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `contacts` migration v1 (`create_contacts`). |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Mutated (Register), Read | Mounts 25 routes owned by `"contacts"`; also resolves `companies.select` and `companies.detail` paths. |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Mutated (Register) | Registers `lariv.contacts.document`, `lariv.contacts.nav`, `lariv.contacts.body`. |
| `users.allowlists` | `*allowlists` | Mutated (Register), Read | Seeds `AllowAccess` (`"contacts.access"`) with `[users.RoleAdmin]` via `users.SetAllowlist`. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Read (route resolution) | Wraps every mounted route to enforce authentication. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Read (request time) | Resolves `(userID, role, superuser, ok)` for allowlist enforcement. |
| `companies.services.company_display_label` | `companies.CompanyDisplayLabelFunc` | Read (request time) | Formats linked company display names on detail/edit views and FK create responses. |
| `companies.services.get_company` | `companies.GetCompanyFunc` | Read (service/submit time) | Verifies a positive `company_id` exists before persisting. |
| `db.pg` | `*pgxpool.Pool` | Read (request/service time) | Shared PostgreSQL pool for all queries. |

## Surface Area

### HTTP Routes (`routeOwner = "contacts"`)

All routes require `users.guards.auth` plus `roleAllowed` (superusers always pass; non-superusers must be on `AllowAccess = "contacts.access"`, seeded with `users.RoleAdmin`). `routeTable` defines 11 base specs (25 total routes including `/partials/...` for `GET`/`QUERY` and `/nav/...` for `GET`).

| Route Name | Method | Path | Behavior |
| --- | --- | --- | --- |
| `list` / `list_query` | `GET` / `QUERY` | `/dashboard/contacts` | Paginated, sortable (`Name`, `Company`, `Email`), column-filtered contact table with Lucene search |
| `create` / `create_submit` | `GET` / `POST` | `/dashboard/contacts/create` | Create contact form (modal on partial `GET`) and submit handler using `FinishFkeyOrRedirect` |
| `select` / `select_query` | `GET` / `QUERY` | `/dashboard/contacts/pick` | Foreign-key picker modal (`for` / `target_input`, `multi=1`, column picker, Lucene search) |
| `detail` | `GET` | `/dashboard/contacts/{id}` | Contact detail page with company link and `tel:`, WhatsApp, and `mailto:` action links |
| `edit` / `edit_submit` | `GET` / `POST` | `/dashboard/contacts/{id}/edit` | Edit contact form (modal on partial `GET`) and submit handler |
| `delete` / `delete_submit` | `GET` / `POST` | `/dashboard/contacts/{id}/delete` | Delete confirmation form and submit handler |

### Model & Migration

- **Model**: `Model(app)` returns the `*pgdb.Model` for `contacts.contacts` (`DefaultSearchField: "name"`).
- **Columns**: `id` (`bigserial PK`), `created_at` (`timestamptz`), `updated_at` (`timestamptz`), `company_id` (`bigint REFERENCES companies.companies(id) ON DELETE SET NULL ON UPDATE CASCADE`), `name` (`text NOT NULL`), `email` (`text`), `phone` (`text`), `is_primary` (`boolean NOT NULL DEFAULT false`).
- **Migration** (`contacts`, v1 `create_contacts`): enables `pg_trgm` in `public`, creates `contacts`, adds btree index `idx_contacts_company_id`, and adds GIN trigram indexes `contacts_name_trgm`, `contacts_email_trgm`, and `contacts_phone_trgm` using `public.gin_trgm_ops`. `Down` executes `DROP TABLE IF EXISTS contacts`.

### Bus Services & Exported API (`plugins/contacts/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`.
- **Route allowlist**: `AllowAccess` (`"contacts.access"`).
- **Models & errors**: `Contact`, `ContactWithCompany`, `ContactWrite`, `Model`, `ValidationError` (422), `NotFoundError` (404), `ForbiddenError` (403).
- **Service signatures**: `CreateContactFunc`, `UpdateContactFunc`, `DeleteContactFunc`, `GetContactFunc`, `SearchContactsFunc`.
- **Reach-link helpers**: `PhoneLinks(raw)` (returns `tel:<E164>` and `https://wa.me/<cc><nn>`, falling back to country `"IN"` when `pgdb.DefaultPhoneCountry()` is empty), `MailtoHref(email)` (trims and requires `"@"`).

### Configuration

`lariv.contacts` has no plugin-specific TOML config block. Phone parsing and formatting consult `pgdb.DefaultPhoneCountry()` (falling back to `"IN"`).

### HTML Fragments & Components (`plugins/contacts/lib/fragments`)

Registers 3 named fragments on `html_frags`:

- `FragDocument` (`lariv.contacts.document`) — full HTML shell with `<lariv-layout-topbar>` and `webcomponents.TopbarButtons`.
- `FragNav` (`lariv.contacts.nav`) — `<lariv-layout-sidebar>` partial carrying `data-lariv-title`.
- `FragBody` (`lariv.contacts.body`) — main body partial, wrapping in `<lariv-modal>` only when `Page.Modal` is true.

Templ components: `Shell`, `Nav`, `Body`, `Breadcrumbs`, `Sidebar`, `ErrorPage`, `ContactForm`, `DeleteConfirm`, `ListPage`, `PickerPage`, `DetailPage`.
View models & helpers: `Page`, `WithPage`, `PageFrom`, `Crumb`, `SidebarView`, `SidebarSection`, `SidebarItem`, `ContactRow`, `ListView`, `PickerView`, `DetailView`, `FormView`, `DeleteView`, `Child`, `Fail`.

Table storage keys: `contacts-list` (main list) and `contacts-picker` (FK picker).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Formatting phone and WhatsApp reach links

```go
tel, wa := contactslib.PhoneLinks("9876543210")
fmt.Println("tel:", tel)
fmt.Println("whatsapp:", wa)

emptyTel, emptyWA := contactslib.PhoneLinks("   ")
fmt.Printf("blank: (%q, %q)\n", emptyTel, emptyWA)

badTel, badWA := contactslib.PhoneLinks("not-a-phone")
fmt.Printf("invalid: (%q, %q)\n", badTel, badWA)
```

Output:

```text
tel: tel:+919876543210
whatsapp: https://wa.me/919876543210
blank: ("", "")
invalid: ("", "")
```

### 2. Building validated `mailto:` links

```go
fmt.Println(contactslib.MailtoHref("  ada@example.com  "))
fmt.Printf("blank: %q\n", contactslib.MailtoHref(""))
fmt.Printf("invalid: %q\n", contactslib.MailtoHref("not-an-email"))
```

Output:

```text
mailto:ada@example.com
blank: ""
invalid: ""
```

### 3. Installing `lariv.contacts` in memory

```go
app := &core.App{}
routes := map[string]core.AppGetter[httplib.Route]{}
frags := map[string]httplib.HTMLFrag{}
app.SetItem(&routes, "routes")
app.SetItem(&frags, "html_frags")
app.SetItem(&migration.Registry{}, "migrations")

if err := contactslib.Install(app); err != nil {
	fmt.Println("error:", err)
	return
}
model, err := contactslib.Model(app)
if err != nil {
	fmt.Println("model error:", err)
	return
}
tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.contacts")
fmt.Printf("model: %s.%s (search: %s)\n", model.Schema, model.Table, model.DefaultSearchField)
fmt.Printf("tile: %s (%s) -> %s\n", tile.VerboseName, tile.Icon, tile.Route)
fmt.Printf("routes: %d, fragments: %d\n", len(routes), len(frags))
```

Output:

```text
model: contacts.contacts (search: name)
tile: Contacts (address-book) -> GET /dashboard/contacts
routes: 25, fragments: 3
```

## Key Design Decisions

- **No-double-modal rendering**: `createForm` and `editForm` set `Page.Modal = true`, and `renderPage` only wraps output in `<lariv-modal>` when `page.Modal && r.Method == http.MethodGet && isPartial`. A 422 `POST` re-render swaps the `<lariv-form>` in place without nesting a second modal. Non-200 responses bypass `httplib.HTMLFragHandler` so the exact HTTP status code reaches the client.
- **No-import company integration**: Company existence checks (`companies.services.get_company`), display labels (`companies.services.company_display_label`), and picker/detail links (`httplib.Path(app, "companies", ...)`) are all resolved via `core.App` bus lookups. `verifyCompanyExists` runs in the service wrappers and HTTP submit handlers, while the low-level `createContact`/`updateContact` store helpers assume callers have validated the FK.
- **Graceful FK deletion**: `contacts.contacts.company_id` uses `ON DELETE SET NULL ON UPDATE CASCADE`, preserving contact history if a linked company is removed.
- **Column-driven SQL projection**: `listContacts` always selects `c.id` and projects only columns enabled by `webcomponents.ParseColumns`, avoiding unnecessary column reads while still joining `companies.companies` for display names and `Company` sorting.
- **HTTP `QUERY` body precedence**: For `QUERY` requests, `requestValues` reads up to `10 MiB` from the request body (supporting both `multipart/form-data` and `application/x-www-form-urlencoded`) and lets URL query parameters fill only keys missing from the body. For `POST`/`PUT`, it prefers `r.PostForm` when non-empty.
- **Missing-record redirect on UI routes**: `detailPage`, `editForm`, `editSubmit`, `deleteForm`, and `deleteSubmit` redirect (`303 See Other`) to the list page when `id` is invalid or the contact does not exist, whereas `get_contact`, `update_contact`, and `delete_contact` bus services return `ValidationError` or `NotFoundError`.
- **Safe `LIKE` escaping**: `searchContacts` clamps `limit` to `20` (default) / `50` (max) and escapes `\`, `%`, and `_` with `ESCAPE '\'` for case-insensitive substring matching across `name`, `email`, and `phone`.
- **Foreign-key creation flow**: `createSubmit` calls `webcomponents.FinishFkeyOrRedirect` with `extra` (`company_id`, `company_name`) when a company is linked so parent forms can populate both the contact and its company metadata.
