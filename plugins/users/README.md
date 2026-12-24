# `lariv.users`

`lariv.users` (`v0.0.1`, fingerprint `7edd2810-b778-4441-84b1-d25c3b25ea47`) provides user account management, scrypt password hashing, HS512 JWT cookie sessions, superuser effective-user impersonation, the role catalog and per-route allowlists, the `"users"."users"` `pgdb` model and migration, HTML UI routes and `templ` fragments, and CLI management commands.

## Quickstart

### 1. Wire the plugin into `main.go`

`lariv.users` requires the infrastructure and UI plugins listed in [Lifecycle & Dependencies](#lifecycle--dependencies). Phases are topologically sorted automatically, so the order passed to `core.Run` does not matter:

```go
package main

import (
	"log"

	"github.com/lariv-in/lariv/core"
	commands "github.com/lariv-in/lariv/plugins/commands/lib"
	config "github.com/lariv-in/lariv/plugins/config/lib"
	html_template "github.com/lariv-in/lariv/plugins/html_template/lib"
	http_server "github.com/lariv-in/lariv/plugins/http_server/lib"
	lariv_codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	users "github.com/lariv-in/lariv/plugins/users/lib"
	web_components "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func main() {
	if err := core.Run(
		html_template.GetPlugin(),
		config.GetPlugin(),
		commands.GetPlugin(),
		pgdb.GetPlugin(),
		migration.GetPlugin(),
		http_server.GetPlugin(),
		web_components.GetPlugin(),
		lariv_codemirror.GetPlugin(),
		users.GetPlugin(),
	); err != nil {
		log.Fatal(err)
	}
}
```

### 2. Add `[users]` to `config.toml`

Generate two independent 64-byte base64-encoded keys for production so sessions survive restarts:

```bash
openssl rand -base64 64 | tr -d '\n'; echo
openssl rand -base64 64 | tr -d '\n'; echo
```

```toml
[users]
signingKey = ""                   # Base64-encoded 64-byte HS512 signing key (empty = ephemeral per process)
jwtIssuer = ""                    # Base64-encoded 64-byte secret folded into JWT aud claim (empty = ephemeral)
defaultTimezone = "Asia/Kolkata"  # Optional IANA timezone; falls back to "Asia/Kolkata"
```

### 3. Bootstrap a superuser and serve

```bash
go run . createsuperuser \
  --name "Admin" \
  --email "admin@example.com" \
  --phone "+919000000000" \
  --password "ChangeMe1234"
go run . serve
```

## Lifecycle & Dependencies

`lariv.users` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.users.register`, fingerprint `22f0d38c-d4e7-4bdc-a506-8bfd0fd8534b`) with no `Provide`, `Run`, or teardown work (`RegisterPhase.End` is a no-op). `RegisterPhase.Begin` delegates to `Install(app)`.

```mermaid
flowchart LR
    subgraph Deps["Plugin & Phase Dependencies"]
        HT["lariv.html_template<br/>(plugin dep)"]
        CFG["lariv.config<br/>(provide_config)"]
        PG["lariv.pgdb<br/>(provide)"]
        MIG["lariv.migration<br/>(provide)"]
        HTTP["lariv.http_server<br/>(provide_routes + provide_html_frags)"]
        CMD["lariv.commands<br/>(provide_commands)"]
        WC["lariv.web_components<br/>(provide)"]
        CM["lariv.codemirror<br/>(provide)"]
    end

    subgraph Reg["Register Stage"]
        U["lariv.users.register<br/>(Install)"]
    end

    subgraph Installed["Registered on core.App"]
        K["config.users & users.auth_keys"]
        B["users.guards.*, users.current_*,<br/>users.services.*, users.login_links"]
        M["models.lariv.user &<br/>users migration v1"]
        R["roles.lariv.catalog, users.allowlists,<br/>users.detail_links"]
        RT["52 routes (25 specs + /partials, /nav),<br/>users.home, dashboard.apps.lariv.users"]
        UI["33 HTML fragments, users.account topbar,<br/>3 cobra commands"]
    end

    HT --> U
    CFG --> U
    PG --> U
    MIG --> U
    HTTP --> U
    CMD --> U
    WC --> U
    CM --> U
    U --> K
    U --> B
    U --> M
    U --> R
    U --> RT
    U --> UI
```

Plugin dependencies:

| Dependency | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.config` | `v0.0.1` | `8f8349e5-1d0e-4265-86b9-1ae4db49919d` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.commands` | `v0.0.1` | `ca7b6fc1-8851-4afb-adb1-90b76a3ac672` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |

`lariv.users` also conditionally registers the `users.account` topbar button when `web_components.topbar_buttons` is present on the bus, and always writes `dashboard.apps.lariv.users` (which `lariv.dashboard` reads if installed).

## Configuration

| Struct Field | TOML Key | Default / Empty Behavior | Validation & Notes |
| --- | --- | --- | --- |
| `Config.SigningKey` | `signingKey` | Random 64-byte ephemeral key per process | Standard base64 string decoding to **exactly 64 bytes**. Invalid base64 or wrong length returns an error on first token sign/verify. |
| `Config.JwtIssuer` | `jwtIssuer` | Random 64-byte ephemeral key per process | Standard base64 string decoding to **exactly 64 bytes**, formatted into the JWT `aud` claim as `lariv-<base64>`. Invalid base64 or wrong length errors on first use. |
| `Config.DefaultTimezone` | `defaultTimezone` | `"Asia/Kolkata"` | Trimmed and validated via `time.LoadLocation`. Empty or invalid values silently fall back to `"Asia/Kolkata"`. |

Phone numbers are parsed to E.164 via `pgdb.ParsePhoneNumber` using `pgdb.DefaultPhoneCountry()`, falling back to `"IN"` if unset. Emails are trimmed and parsed via `net/mail.ParseAddress`; empty input becomes SQL `NULL`.

## Bus Keys

| Key Path | Go Type | Access | Purpose |
| --- | --- | --- | --- |
| `config.users` | `*Config` | Written (Register), Read | `[users]` TOML configuration (`signingKey`, `jwtIssuer`, `defaultTimezone`). |
| `users.auth_keys` | `*keyBox` | Written (Register), Read | Lazily decoded 64-byte HS512 signing and JWT issuer keys. |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Written (Register) | Publishes `RequireAuth` for consumers without importing `users/lib`. |
| `users.guards.optional_auth` | `func(*core.App, http.Handler) http.Handler` | Written (Register) | Publishes `OptionalAuth`. |
| `users.current_role` | `func(context.Context) (string, bool, bool)` | Written (Register) | Reports `(role, superuser, ok)` for the effective session on `ctx`. |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Written (Register) | Reports `(id, role, superuser, ok)` for the effective session on `ctx`. |
| `users.services.find_by_identifier` | `FindByIdentifierFunc` | Written (Register) | Looks up a user (with auth columns) by email (if containing `@`) or phone. |
| `users.services.set_password` | `SetPasswordFunc` | Written (Register) | Replaces a user's password hash/salt and returns the updated `User`. |
| `users.services.issue_session` | `IssueSessionFunc` | Written (Register) | Updates `last_login_time`, signs an HS512 JWT, and sets the `auth-token` cookie. |
| `users.login_links` | `*map[string]any` | Written (Register), Read | Fragment names (string values) rendered inside `<lariv-form>` on the login page, sorted by key. |
| `users.allowlists` | `*allowlists` | Written (Register), Read/Mutated | Per-route role allowlists; initialized empty for `list`, `new`, `user`, `user_edit`, `select`. |
| `users.detail_links` | `*detailLinks` | Written (Register), Read/Mutated | Extra sidebar entries on user detail pages (seeded with `detail` at order `0`). |
| `users.home` | `string` | Written (Register), Read | Route key opened after login (defaults to `GET /users`; overridable by other plugins, e.g. `lariv.dashboard`). |
| `models.lariv.user` | `*pgdb.Model` | Written (Register), Read | Column catalog for `"users"."users"` with `LuceneExclude: ["password", "password_salt"]`. |
| `roles.lariv.catalog` | `*catalog` | Written (Register), Read/Mutated | Registered `Role` entries (seeded with `superuser`, `unassigned`, `admin`). |
| `dashboard.apps.lariv.users` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "lariv.users"`, `VerboseName: "Users"`, `Route: "GET /users"`, `Icon: "users"`, `Type: PluginTypeApp`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `users` migration v1 (`create_users`). |
| `routes` / `html_frags` / `commands` | Registry maps | Mutated (Register) | Mounts routes (via `httplib.Mount`), registers HTML fragments (via `httplib.Register`), and adds cobra commands (via `cmdlib.Register`). |
| `web_components.topbar_buttons` | `*map[string]webcomponents.TopbarButton` | Read/Mutated (if present) | Registers `users.account` (`Order: 1000`, `Fragment: FragTopbar`). |
| `db.pg` | `*pgxpool.Pool` | Read (request/CLI time) | Shared PostgreSQL pool for all queries. |

## Integrating from Other Plugins

### 1. No-import bus contract

Sibling plugins (such as `lariv.dashboard`, `lariv.otp`, `lariv.documents`, `lariv.blog`) can consume authentication without importing `plugins/users/lib` by asserting the unnamed function signatures directly from `core.App`:

```go
type authGuard = func(*core.App, http.Handler) http.Handler
type roleFunc  = func(context.Context) (role string, superuser bool, ok bool)
type userFunc  = func(context.Context) (id int64, role string, superuser bool, ok bool)

guard, _ := app.GetItem[authGuard]("users", "guards", "auth")
getRole, _ := app.GetItem[roleFunc]("users", "current_role")
getUser, _ := app.GetItem[userFunc]("users", "current_user")
```

Auth service aliases in `plugins/users/lib/services.go` are also defined as unnamed type aliases (`=`):

- `FindByIdentifierFunc = func(ctx context.Context, identifier string) (user User, found bool, err error)`
- `SetPasswordFunc = func(ctx context.Context, id int64, plain string) (User, error)`
- `IssueSessionFunc = func(w http.ResponseWriter, r *http.Request, user User) error`

### 2. Extension points

| Extension Point | How to Use | Behavior |
| --- | --- | --- |
| **Custom roles** | `userslib.RegisterRole(app, Role{Name, Title, Description, IsSuperuser})` | Appends to `roles.lariv.catalog`; duplicate `Name` returns an error. `RemoveRole` deletes by name. |
| **Route allowlists** | `userslib.SetAllowlist(app, name, roles)` / `GrantAllowlist(app, name, role)` | Evaluated at request time by `RequireRole`. Lazily creates `users.allowlists` if called before `Install`. Empty or missing list allows only roles with `IsSuperuser == true`. |
| **Login form links** | Set `(*links)["<key>"] = "<fragment-name>"` on `users.login_links` | Sorted by map key and rendered inside `<lariv-form>` on `/users/login` (non-string or empty entries ignored). |
| **Post-login home route** | `app.SetItem(routeKey, "users", "home")` | Must be an `http_server` route key (from `httplib.Key`), not a raw URL path, so it survives `httplib.RelocateOwner`. |
| **User detail sidebar tabs** | `userslib.AppendDetailLink(app, DetailLink{Key, Title, URL, Order})` | Sorted by ascending `Order`, then `Title`. Duplicate `Key` is ignored. `URL` receives `(app, userID)`. |
| **Background / script actor** | `userslib.WithActor(ctx, Actor{UserID, Role})` | Attaches a synthetic `Session` (no-op if `UserID <= 0` or a session already exists) so audit hooks see `CurrentUser` / `CtxUser` / `CtxRole` / `CtxTZ`. |

### 3. Context keys & timezone helpers

Session middleware (`RequireAuth`, `OptionalAuth`, `requireActualSuperuser`) and `WithActor` populate:

| Key | Value Type | Meaning |
| --- | --- | --- |
| `CtxUser` (`"$user"`) | `*User` | Effective user (password and salt cleared). |
| `CtxActualUser` (`"$actualUser"`) | `*User` | Actual logged-in user before impersonation (password and salt cleared). |
| `CtxRole` (`"$role"`) | `string` | Effective role name. |
| `CtxTZ` (`"$tz"`) | `string` | Effective IANA timezone. |

- `CurrentUser(ctx)` / `ActualUser(ctx)` return `(User, bool)` value copies.
- `DefaultTimezone(app)` returns the validated `[users].defaultTimezone` or `"Asia/Kolkata"`.
- `DefaultLocation(app)` returns `*time.Location` for `DefaultTimezone(app)` (or `time.UTC` if loading fails).
- `Location(app, ctx)` returns the `CtxTZ` location, falling back to `DefaultLocation(app)`.
- `LocationFromContext(ctx)` returns the `CtxTZ` location, falling back to `time.UTC` when no `*core.App` is available.

## HTTP Routes & UI Behavior

`installRoutes` mounts **25 route specs** under `routeOwner = "users"` (**52 total routes** including `/partials/...` for every `GET`/`QUERY` route and `/nav/...` for every `GET` route). Raw paths appear only in `routeTable`; internal links resolve via `httplib.Path` / `httplib.PathForKey`, so `httplib.RelocateOwner` moves the entire UI cleanly.

| Route Name | Method | Path | Guard | Response Behavior |
| --- | --- | --- | --- | --- |
| `list_query` / `list` | `QUERY` / `GET` | `/users` | `RequireRole("list")` | `QUERY`: `FragListForm`; partial `GET`: `FragListTable`; full `GET`: `FragDocument`. Invalid Lucene returns `400`. |
| `new` | `GET` | `/users/new` | `RequireRole("new")` | Partial: `FragModal` (`FragUserForm`); full: `FragDocument`. Preserves `?for=` query param. |
| `create` | `POST` | `/users` | `RequireRole("new")` | Inserts user **without a password**. Validation/unique error: `422`. Picker create returns `webcomponents.RespondFkeyCreatedRequest`; otherwise `303` to user detail. |
| `user` | `GET` | `/users/{id}` | `RequireRole("user")` | Partial: `FragUserDetail`; full: `FragDocument`. Invalid/missing ID returns `404`. |
| `user_edit` | `GET` | `/users/{id}/edit` | `RequireRole("user_edit")` | Partial: `FragModal` (`FragUserForm`); full: `303` redirect to `/users/{id}`. |
| `user_update` | `PUT` | `/users/{id}` | `RequireRole("user")` | Updates user including role (`SetRole: true`). Validation/unique error: `422`; success: `303` to `/users/{id}`. |
| `user_delete` | `DELETE` | `/users/{id}` | `RequireRole("user")` | Deletes user row (`404` if missing); success: `303` to `/users`. |
| `user_password` / `user_password_put` | `GET` / `PUT` | `/users/{id}/password` | `RequireAuth` + `canChangePassword` | Allowed if effective role is superuser or `effective.ID == id` (else `401`). Partial `GET`: `FragModal`; full `GET`: `303` to detail. `PUT` rotates salt and redirects `303` to detail. |
| `self` / `self_update` | `GET` / `PUT` | `/users/self` | `RequireAuth` | Views or updates the **effective** user's profile (`role` is not editable). |
| `self_edit` | `GET` | `/users/self/edit` | `RequireAuth` | Partial: `FragModal` (`FragUserForm`, `Self: true`); full: `303` to `/users/self`. |
| `self_password` / `self_password_put` | `GET` / `PUT` | `/users/self/password` | `RequireAuth` | Changes the **effective** user's password; rotates salt and redirects `303` to `/users/self`. |
| `login` / `login_post` | `GET` / `POST` | `/users/login` | Public (`nil`) | `GET`: `FragCard` (`FragLoginForm`). `POST`: email + password auth; `422` on error; sets `auth-token` cookie and `303` redirects to `users.home`. |
| `logout` | `DELETE` | `/users/logout` | `RequireAuth` | Clears both `auth-token` and `effective-user` cookies; `303` to login. |
| `unauthenticated` | `GET` | `/users/unauthenticated` | Public (`nil`) | Partial: `FragUnauthenticated`; full: `FragDocument`. |
| `select_query` / `select` | `QUERY` / `GET` | `/users/select` | `RequireRole("select")` (`AllowSelect`) | User picker (`QUERY`: `FragListForm`; partial `GET`: `FragPicker`; full `GET`: `FragDocument`). |
| `effective_query` / `effective` | `QUERY` / `GET` | `/users/effective-user` | `requireActualSuperuser` | Impersonation picker excluding superuser roles; shows `"Myself"` row on page 1. |
| `effective_post` / `effective_delete` | `POST` / `DELETE` | `/users/effective-user` | `requireActualSuperuser` | `POST` sets `effective-user` cookie (empty or self ID clears it; missing/invalid/superuser target returns `400`). `DELETE` clears cookie. Both redirect `303` to `users.home`. |

### List & picker parameters

| Parameter | Source | Behavior |
| --- | --- | --- |
| `q` | `QUERY` body / `GET` query | Lucene expression evaluated against `models.lariv.user`. Unknown or excluded (`password`, `password_salt`) fields return `400`. |
| `name`, `email`, `phone` | `QUERY` body / `GET` query | Case-insensitive SQL `ILIKE %...%` contains filters (escaping `%`, `_`, `\`). Pickers clear `phone`. |
| `sort` | `QUERY` body / `GET` query | `Name`, `Email`, `Phone`, or `Last login` (superuser only) with optional `ASC` / `DESC` suffix. Default: `id DESC`. Sort UI cycles unsorted → `ASC` → `DESC` → unsorted. |
| `columns` | `QUERY` body / `GET` query | Column visibility list parsed by `webcomponents.ParseColumns`. |
| `page`, `page_size` | `QUERY` body / `GET` query | Pagination parsed by `webcomponents.ParsePage` / `ParsePageSize`. |
| `for`, `multi` | `QUERY` body / `GET` query | Picker target widget ID (sanitized via `webcomponents.SanitizeForID`) and multi-select toggle (`multi=1`). |

For RFC 10008 `QUERY` requests, `requestValues` reads **only** the bounded (`10 MiB`) `application/x-www-form-urlencoded` or `multipart/form-data` request body and ignores URL query parameters.

### Form validation & conflict handling

- **`name`**: trimmed, required.
- **`email`**: optional; parsed via `net/mail.ParseAddress` (empty stores SQL `NULL`).
- **`phone`**: required; normalized to E.164 via `normalizePhone` (`pgdb.DefaultPhoneCountry()`, fallback `"IN"`).
- **`timezone`**: trimmed; empty defaults to `DefaultTimezone(app)`.
- **`role`**: skipped when `self == true`; otherwise must exist in `roles.lariv.catalog` and pass `assignableRole`.
- **Passwords**: `new_password` required and must equal `confirm_password`.
- **Unique conflicts**: PostgreSQL `23505` errors map to HTTP `422` attached to `phone` (if constraint name contains `"phone"`) or `email`.

## Security Model

### Passwords

Hashed with `scrypt` (`N=32768`, `r=8`, `p=1`, 32-byte derived key, ~32 MiB memory) and a 256-byte random per-user salt (`crypto/rand`). Verification uses `subtle.ConstantTimeCompare`.

### Sessions & JWTs

- Signed with **HS512** using the 64-byte `signingKey`.
- Claims: `iss = "lariv"`, `aud = "lariv-<base64(jwtIssuer)>"`, `sub = "<userID>-<base64(password_salt)>"`, `jti = <uuidv4>`, `iat = nbf = now`, `exp = now + 24h`.
- Verification enforces algorithm `HS512`, exact `iss` and `aud`, required `exp`, required `nbf`, and **`tokenLeeway = 24h`**.
- Every authenticated request queries `"users"."users"` for the live row and compares `sub` against `<id>-<base64(password_salt)>` in constant time. Rotating a password generates a new 256-byte salt and immediately revokes all existing sessions for that user without a blacklist table.

### Cookies

Both `auth-token` and `effective-user` (TTL `24h` on `POST /users/effective-user`) are set with `Path: "/"`, `HttpOnly: true`, `SameSite: http.SameSiteLaxMode`, and `Secure: true` when `r.TLS != nil` or `X-Forwarded-Proto` equals `https` (case-insensitive).

### Built-in Roles & Impersonation

`InstallRoleCatalog` seeds three roles:

| Constant | Name | `IsSuperuser` | Description |
| --- | --- | --- | --- |
| `RoleSuperuser` | `"superuser"` | `true` | Full access to every allowlist and administration tool. |
| `RoleUnassigned` | `"unassigned"` | `false` | Default role for newly created users; can sign in and manage own account only. |
| `RoleAdmin` | `"admin"` | `false` | Built-in administrator role for shared operational tools. |

- **Effective-user impersonation**: `resolveEffective` honors the `effective-user` cookie only when `Actual.Role` has `IsSuperuser == true` and the target user exists and does **not** have `IsSuperuser == true`. Otherwise it silently falls back to `Actual`.
- **Switch-back protection**: `/users/effective-user` is guarded by `requireActualSuperuser` (checking `session.Actual.Role`), so an impersonating superuser can always switch back or target another user.
- **Privilege-escalation guard**: `assignableRole` prevents non-superusers from granting or revoking any superuser role, while still permitting edits that leave an existing superuser role unchanged.
- **Last-login visibility**: `last_login_time` is displayed and sortable only when the effective role has `IsSuperuser == true`.

## Database Schema & Migration

Migration `users` v1 (`create_users`) runs `CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`, creates `"users"."users"`, and adds GIN trigram index `users_email_trgm` on `email` using `public.gin_trgm_ops`. `Down` runs `DROP TABLE IF EXISTS users`.

Model: `Model(app)` returns the `*pgdb.Model` at `models.lariv.user` (`DefaultSearchField: "name"`, `LuceneExclude: []string{"password", "password_salt"}`).

| Column | SQL Type | Constraints / Default | Go Field |
| --- | --- | --- | --- |
| `id` | `bigserial` | `PRIMARY KEY` | `ID int64` |
| `created_at` | `timestamptz` | nullable | `CreatedAt *time.Time` |
| `updated_at` | `timestamptz` | nullable | `UpdatedAt *time.Time` |
| `name` | `text` | `NOT NULL` | `Name string` |
| `email` | `text` | `UNIQUE`, nullable, `users_email_trgm` GIN index | `Email *string` |
| `phone` | `text` | `NOT NULL DEFAULT '' UNIQUE` | `Phone pgdb.PhoneNumber` |
| `role` | `text` | `NOT NULL` | `Role string` |
| `password` | `bytea` | nullable (excluded from Lucene & public scans) | `Password []byte` |
| `password_salt` | `bytea` | nullable (excluded from Lucene & public scans) | `PasswordSalt []byte` |
| `timezone` | `text` | `NOT NULL DEFAULT 'Asia/Kolkata'` | `Timezone string` |
| `last_login_time` | `timestamptz` | nullable | `LastLoginTime *time.Time` |

## CLI Commands

| Command | Required Flags | Behavior |
| --- | --- | --- |
| `createsuperuser` | `--name`, `--email`, `--phone`, `--password` | Validates/normalizes email and phone, hashes password with scrypt, inserts row with `RoleSuperuser` and `DefaultTimezone(app)`. |
| `changepassword` | `--email`, `--password` | Finds user by normalized email, replaces password hash and 256-byte salt (immediately revoking all active sessions for that user). |
| `revalidate_users` | *(none)* | Iterates all rows ordered by `id ASC`, re-parses and saves `email` and non-empty `phone`. Logs a warning and skips rows that fail to parse or hit unique constraints instead of aborting. |

## HTML Fragments (`plugins/users/lib/fragments`)

All 33 fragments are registered on `http_server`'s `html_frags` registry. Custom fragments can invoke nested ones via `fragments.Child(app, ctx, name)` and pass per-call state with `WithSlot`, `WithField`, `WithOption`, `WithMenu`, `WithError`, `WithHidden`, `WithMini`, `WithDisplay`, `WithRow`, and `WithSort` (read back via the corresponding `*From(ctx)` helpers).

| Group | Constant | Registry Name | Purpose / Overlays |
| --- | --- | --- | --- |
| **Shells** | `FragDocument` | `lariv.users.document` | Full HTML page (`<lariv-layout-topbar>` + `NavPage`). |
| | `FragNav` | `lariv.users.nav` | Sidebar layout swap target for `/nav/...` requests. |
| | `FragCard` | `lariv.users.card` | Centered card document shell (login page). |
| | `FragModal` | `lariv.users.modal` | Wraps `pageState.Inner` inside `<lariv-modal>`. |
| | `FragPicker` | `lariv.users.picker` | Wraps `FragListForm` inside `<lariv-modal>`. |
| **Chrome** | `FragTopbar` | `lariv.users.topbar` | Account menu / login link (`TopbarView`). |
| | `FragSidebar` | `lariv.users.sidebar` | Stacked contextual + Users sidebar (`SidebarView`). |
| | `FragDetailNav` | `lariv.users.detail_nav` | User detail sidebar menu (`sortedDetailLinks`). |
| | `FragSelfNav` | `lariv.users.self_nav` | Profile sidebar menu. |
| | `FragEffectiveSwitcher` | `lariv.users.effective_switcher` | Superuser impersonation `<lariv-input-foreign-key>` form. |
| | `FragMenuItem` | `lariv.users.menu_item` | One sidebar item (`WithMenu` / `MenuItemData`). |
| | `FragMiniForm` | `lariv.users.mini_form` | Single-button form (`WithMini` / `Mini`). |
| **Forms** | `FragUserForm` | `lariv.users.user_form` | `<lariv-form>` wrapping `FragUserFields` + submit/delete actions. |
| | `FragUserFields` | `lariv.users.user_fields` | Name, email, phone, timezone, and (if `!Self`) role inputs (`UserFormView`). |
| | `FragLoginForm` | `lariv.users.login_form` | Email/password login form; renders `users.login_links` inside `<lariv-form>`. |
| | `FragPasswordForm` | `lariv.users.password_form` | `PUT` password-change form with hidden autocomplete username. |
| | `FragRoleSelect` | `lariv.users.role_select` | Searchable role dropdown from `Roles(app)`. |
| | `FragTimezoneSelect` | `lariv.users.timezone_select` | Searchable preset IANA timezone dropdown (appends current zone if missing). |
| | `FragField` | `lariv.users.field` | Custom-element input (`WithField` / `Field`). |
| | `FragHiddenField` | `lariv.users.hidden_field` | Hidden text input (`WithHidden` / `Hidden`). |
| | `FragOption` | `lariv.users.option` | Select option (`WithOption` / `Option`). |
| | `FragErrorText` | `lariv.users.error_text` | Validation error container (`WithError`). |
| **List & Picker** | `FragListForm` | `lariv.users.list_form` | `QUERY` `<lariv-form>` wrapping `FragListTable`. |
| | `FragListTable` | `lariv.users.list_table` | List or picker `<lariv-table>` (`ListTableView`). |
| | `FragColumnPicker` | `lariv.users.column_picker` | Column visibility checkboxes (`Column`). |
| | `FragFilterInput` | `lariv.users.filter_input` | Single-line Lucene CodeMirror search box (`FilterView`). |
| | `FragSortLink` | `lariv.users.sort_link` | Sortable column header (`WithSort`). |
| | `FragUserRow` | `lariv.users.user_row` | List, picker, or `"Myself"` row (`WithRow` / `Row`). |
| | `FragPagination` | `lariv.users.pagination` | Pagination bar via `webcomponents.PaginationFor`. |
| **Detail & Status** | `FragUserDetail` | `lariv.users.user_detail` | Detail header and read-only fields (`Detail`). |
| | `FragDisplayField` | `lariv.users.display_field` | Read-only field element (`WithDisplay` / `Display`). |
| | `FragUnauthorized` | `lariv.users.unauthorized` | 401 denied view (with `"Switch back"` when impersonating). |
| | `FragUnauthenticated` | `lariv.users.unauthenticated` | Sign-in prompt linking to login. |

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Initializing the role catalog and registering a custom role

```go
app := &core.App{}
_ = userslib.InstallRoleCatalog(app)
_ = userslib.RegisterRole(app, userslib.Role{
	Name:        "accountant",
	Title:       "Accountant",
	Description: "Manages ledgers and invoices.",
})

fmt.Println("roles:", len(userslib.Roles(app)))
fmt.Println("admin superuser:", userslib.IsSuperuser(app, userslib.RoleAdmin))
fmt.Println("superuser flag:", userslib.IsSuperuser(app, userslib.RoleSuperuser))
fmt.Println("title:", userslib.TitleOf(app, "accountant"))
fmt.Println("unknown title:", userslib.TitleOf(app, "guest"))
```

Output:

```text
roles: 4
admin superuser: false
superuser flag: true
title: Accountant
unknown title: guest
```

### 2. Configuring route allowlists

```go
app := &core.App{}
_ = userslib.InstallRoleCatalog(app)

fmt.Println("empty allows admin:", userslib.Allowed(app, userslib.AllowSelect, userslib.RoleAdmin))
fmt.Println("empty allows superuser:", userslib.Allowed(app, userslib.AllowSelect, userslib.RoleSuperuser))

_ = userslib.SetAllowlist(app, userslib.AllowSelect, []string{userslib.RoleAdmin})
_ = userslib.GrantAllowlist(app, userslib.AllowSelect, "accountant")

fmt.Println("after grant admin:", userslib.Allowed(app, userslib.AllowSelect, userslib.RoleAdmin))
fmt.Println("after grant accountant:", userslib.Allowed(app, userslib.AllowSelect, "accountant"))
fmt.Println("after grant unassigned:", userslib.Allowed(app, userslib.AllowSelect, userslib.RoleUnassigned))
```

Output:

```text
empty allows admin: false
empty allows superuser: true
after grant admin: true
after grant accountant: true
after grant unassigned: false
```

### 3. Attaching an `Actor` for background work

```go
ctx := userslib.WithActor(context.Background(), userslib.Actor{
	UserID: 42,
	Role:   userslib.RoleAdmin,
})

eff, ok := userslib.CurrentUser(ctx)
act, _ := userslib.ActualUser(ctx)
fmt.Println("ok:", ok, "effective:", eff.ID, eff.Role, "actual:", act.ID)
fmt.Println("ctx role:", ctx.Value(userslib.CtxRole), "ctx tz:", ctx.Value(userslib.CtxTZ))
```

Output:

```text
ok: true effective: 42 admin actual: 42
ctx role: admin ctx tz: Asia/Kolkata
```

### 4. Resolving configured default timezone and request locations

```go
app := &core.App{}
fmt.Println("fallback:", userslib.DefaultTimezone(app))

app.SetItem(&userslib.Config{DefaultTimezone: "Europe/Berlin"}, "config", "users")
fmt.Println("configured:", userslib.DefaultTimezone(app))
fmt.Println("location:", userslib.Location(app, context.Background()))

ctx := context.WithValue(context.Background(), userslib.CtxTZ, "Invalid/Zone")
fmt.Println("invalid CtxTZ:", userslib.Location(app, ctx))
fmt.Println("no app:", userslib.LocationFromContext(context.Background()))
```

Output:

```text
fallback: Asia/Kolkata
configured: Europe/Berlin
location: Europe/Berlin
invalid CtxTZ: Europe/Berlin
no app: UTC
```

### 5. Protecting a handler with `RequireRole`

```go
app := &core.App{}
_ = httplib.ProvideRoutesPhase{}.Begin(app)
_, _ = httplib.Mount(app, "users", "login", httplib.MethodGet, "/users/login", func(*core.App) (http.Handler, error) {
	return http.NotFoundHandler(), nil
})
_ = userslib.InstallRoleCatalog(app)
_ = userslib.SetAllowlist(app, "list", []string{userslib.RoleAdmin})

h := userslib.RequireRole(app, "list", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}))

req := httptest.NewRequest(http.MethodGet, "/users", nil)
rec := httptest.NewRecorder()
h.ServeHTTP(rec, req)

fmt.Println("status:", rec.Code, "location:", rec.Header().Get("Location"))
```

Output:

```text
status: 303 location: /users/login
```

## Key Design Decisions & Caveats

- **Passwordless web creation**: `POST /users` inserts users with `NULL` `password` and `password_salt`. Set a password afterward via `/users/{id}/password`, the `changepassword` CLI, or a plugin such as `lariv.otp`.
- **Email-only login form vs. flexible service**: `POST /users/login` accepts email only (`findByEmail`), whereas the bus service `users.services.find_by_identifier` accepts either email (if containing `@`) or phone.
- **Salt-bound JWT revocation**: Rotating a password replaces `password_salt` and immediately invalidates every active session cookie for that user (including the caller's own session on `/users/self/password`).
- **JWT leeway**: `tokenTTL` is `24h` and `tokenLeeway` is also `24h`, so otherwise-valid tokens continue verifying for up to 24 hours past `exp`.
- **Fail-closed allowlists**: An empty or missing allowlist admits only roles with `Role.IsSuperuser == true`. `RequireRole` evaluates `Allowed` at request time, so plugin registration order does not matter.
- **`canChangePassword` uses `Effective`**: `GET/PUT /users/{id}/password` checks `session.Effective.Role` and `session.Effective.ID`, whereas `/users/effective-user` checks `session.Actual.Role`.
- **`WithActor` caveats**: `WithActor` ignores `actor.Superuser` (bus services derive superuser from `roles.lariv.catalog`) and falls back to `"Asia/Kolkata"` for `CtxTZ` rather than `[users].defaultTimezone`.
- **Login form error isolation**: `LoginForm` renders `users.login_links` fragments *inside* `<lariv-form>` because `lariv-form` replaces itself on `422` re-renders; content outside would be duplicated on every failed attempt.
- **Secret exclusion**: `models.lariv.user` excludes `password` and `password_salt` via `LuceneExclude`, and `withSessionDefaultTZ` clears both slices from `Effective` and `Actual` on every request context.
- **Relocation-safe links**: `users.home` stores a route key rather than a path, and pages resolve hrefs via `httplib.Path` (note: `selfPage` checks `r.URL.Path == links.SelfEdit || r.URL.Path == "/partials"+links.SelfEdit`).
- **Resilient `revalidate_users`**: Email/phone re-normalization logs warnings and skips invalid or conflicting rows instead of stopping halfway through a batch.

## Verification

```bash
go test ./plugins/users/...
go vet ./plugins/users/...
go generate ./plugins/users/...
go doc -all ./plugins/users/lib
go doc -all ./plugins/users/lib/fragments
```
