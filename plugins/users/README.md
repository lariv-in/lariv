# `lariv.users`

`lariv.users` (`v0.0.1`, fingerprint `7edd2810-b778-4441-84b1-d25c3b25ea47`) provides user account management, scrypt password hashing, HS512 JWT cookie sessions, superuser effective-user impersonation, the role catalog and per-route allowlists, the `"users"."users"` `pgdb` model and migration, HTML UI routes and `templ` fragments, and CLI management commands.

## Lifecycle & Dependencies

`lariv.users` declares a single `Register` phase (`RegisterPhaseMeta`, `lariv.users.register`, fingerprint `22f0d38c-d4e7-4bdc-a506-8bfd0fd8534b`) with no `Provide`, `Run`, or teardown work (`RegisterPhase.End` is a no-op).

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
| `users.login_links` | `*map[string]any` | Written (init), Read | Fragment names (string values) rendered inside the login form, sorted by key. |
| `users.allowlists` | `*allowlists` | Written (Register), Read/Mutated | Per-route role allowlists; initialized empty for `list`, `new`, `user`, `user_edit`, `select`. |
| `users.detail_links` | `*detailLinks` | Written (Register), Read/Mutated | Extra sidebar entries on user detail pages (seeded with `detail` at order `0`). |
| `users.home` | `string` | Written (Register), Read | Route key opened after login (defaults to `GET /users`; overridable by other plugins). |
| `models.lariv.user` | `*pgdb.Model` | Written (Register), Read | Column catalog for `"users"."users"` with `LuceneExclude: ["password", "password_salt"]`. |
| `roles.lariv.catalog` | `*catalog` | Written (Register), Read/Mutated | Registered `Role` entries (seeded with `superuser`, `unassigned`, `admin`). |
| `dashboard.apps.lariv.users` | `dashboard.AppTile` | Written (Register) | Launchpad tile (`Key: "lariv.users"`, `VerboseName: "Users"`, `Route: "GET /users"`, `Icon: "users"`, `Type: PluginTypeApp`). |
| `migrations` | `*migration.Registry` | Mutated (Register) | Registers `users` migration v1 (`create_users`). |
| `routes` / `html_frags` / `commands` | Registry maps | Mutated (Register) | Mounts routes (via `httplib.Mount`), registers HTML fragments (via `httplib.Register`), and adds cobra commands (via `cmdlib.Register`). |
| `web_components.topbar_buttons` | `*map[string]webcomponents.TopbarButton` | Read/Mutated (if present) | Registers `users.account` (`Order: 1000`, `Fragment: FragTopbar`). |
| `db.pg` | `*pgxpool.Pool` | Read (request/CLI time) | Shared PostgreSQL pool for all queries. |

## Surface Area

### Configuration (`[users]`)

| Field | TOML Key | Notes |
| --- | --- | --- |
| `Config.SigningKey` | `signingKey` | Base64-encoded **64-byte** HS512 signing key. Empty generates a random ephemeral key per process. |
| `Config.JwtIssuer` | `jwtIssuer` | Base64-encoded **64-byte** secret encoded into the JWT `aud` claim (`lariv-<base64>`). Empty generates a random ephemeral key per process. |
| `Config.DefaultTimezone` | `defaultTimezone` | Optional IANA timezone validated with `time.LoadLocation`. Falls back to `"Asia/Kolkata"`. |

### HTTP Routes (`routeOwner = "users"`)

`installRoutes` mounts 25 route specs (52 total routes including `/partials` for every `GET`/`QUERY` route and `/nav` for every `GET` route):

| Route Name | Method | Path | Guard |
| --- | --- | --- | --- |
| `list_query` / `list` | `QUERY` / `GET` | `/users` | `RequireRole("list")` |
| `new` | `GET` | `/users/new` | `RequireRole("new")` |
| `create` | `POST` | `/users` | `RequireRole("new")` |
| `user` | `GET` | `/users/{id}` | `RequireRole("user")` |
| `user_edit` | `GET` | `/users/{id}/edit` | `RequireRole("user_edit")` |
| `user_update` | `PUT` | `/users/{id}` | `RequireRole("user")` |
| `user_delete` | `DELETE` | `/users/{id}` | `RequireRole("user")` |
| `user_password` / `user_password_put` | `GET` / `PUT` | `/users/{id}/password` | `RequireAuth` (+ `canChangePassword`: superuser or self) |
| `self` / `self_update` | `GET` / `PUT` | `/users/self` | `RequireAuth` |
| `self_edit` | `GET` | `/users/self/edit` | `RequireAuth` |
| `self_password` / `self_password_put` | `GET` / `PUT` | `/users/self/password` | `RequireAuth` |
| `login` / `login_post` | `GET` / `POST` | `/users/login` | Public (`nil`) |
| `logout` | `DELETE` | `/users/logout` | `RequireAuth` |
| `unauthenticated` | `GET` | `/users/unauthenticated` | Public (`nil`) |
| `select_query` / `select` | `QUERY` / `GET` | `/users/select` | `RequireRole("select")` (`AllowSelect`) |
| `effective_query` / `effective` | `QUERY` / `GET` | `/users/effective-user` | `requireActualSuperuser` |
| `effective_post` / `effective_delete` | `POST` / `DELETE` | `/users/effective-user` | `requireActualSuperuser` |

### CLI Commands

| Command | Flags | Behavior |
| --- | --- | --- |
| `createsuperuser` | `--name`, `--email`, `--phone`, `--password` (all required) | Normalizes email/phone, hashes password with scrypt, inserts row with `RoleSuperuser` and `DefaultTimezone(app)`. |
| `changepassword` | `--email`, `--password` (both required) | Finds user by normalized email, replaces password hash and 256-byte salt (invalidating existing sessions). |
| `revalidate_users` | *(none)* | Re-parses and normalizes `email` and `phone` for every row; logs a warning and skips rows that fail instead of aborting. |

### Model & Migration

- **Model**: `Model(app)` returns the `*pgdb.Model` for `"users"."users"` (`DefaultSearchField: "name"`, `LuceneExclude: []string{"password", "password_salt"}`).
- **Columns**: `id` (`bigserial PK`), `created_at` (`timestamptz`), `updated_at` (`timestamptz`), `name` (`text NOT NULL`), `email` (`text UNIQUE`), `phone` (`text NOT NULL DEFAULT '' UNIQUE`), `role` (`text NOT NULL`), `password` (`bytea`), `password_salt` (`bytea`), `timezone` (`text NOT NULL DEFAULT 'Asia/Kolkata'`), `last_login_time` (`timestamptz`).
- **Migration** (`users`, v1 `create_users`): enables `pg_trgm` in `public`, creates `users`, and adds GIN trigram index `users_email_trgm` using `public.gin_trgm_ops`. `Down` executes `DROP TABLE IF EXISTS users`.

### Auth, Sessions, Roles & Allowlists

- **Passwords**: `scrypt` (`N=32768`, `r=8`, `p=1`, 32-byte key) with a 256-byte random salt per user; verified with `subtle.ConstantTimeCompare`.
- **Sessions & Cookies**:
  - `auth-token`: HS512 JWT (`HttpOnly`, `SameSite=Lax`, `Secure` when TLS or `X-Forwarded-Proto: https`). `iss = "lariv"`, `aud = "lariv-<base64(jwtIssuer)>"`, `sub = "<id>-<base64(password_salt)>"`, TTL `24h`, leeway `24h`, requires explicit `nbf`.
  - `effective-user`: optional user ID cookie honored **only** when the actual logged-in user has a superuser role and the target is not a superuser.
- **Guards**:
  - `RequireAuth(app, next)` — redirects unauthenticated requests (`303`) to login; attaches `Session` and context keys.
  - `OptionalAuth(app, next)` — attaches `Session` if the cookie is valid; otherwise passes through.
  - `RequireRole(app, name, next)` — wraps `RequireAuth` and checks `Allowed(app, name, session.Effective.Role)`; denies with HTTP `401` (`FragUnauthorized` / `FragDocument`).
  - `requireActualSuperuser` (unexported) — checks `session.Actual.Role` so an impersonating superuser can still access `/users/effective-user`.
- **Context keys & helpers**: `CtxUser` (`"$user"`), `CtxRole` (`"$role"`), `CtxTZ` (`"$tz"`), `CtxActualUser` (`"$actualUser"`), `CurrentUser(ctx)`, `ActualUser(ctx)`, `WithActor(ctx, actor)`, `DefaultTimezone(app)`, `DefaultLocation(app)`, `Location(app, ctx)`, `LocationFromContext(ctx)`.
- **Role catalog**: `RoleSuperuser` (`"superuser"`), `RoleUnassigned` (`"unassigned"`), `RoleAdmin` (`"admin"`); `InstallRoleCatalog`, `RegisterRole`, `RemoveRole`, `Roles`, `TitleOf`, `IsSuperuser`.
- **Allowlists & Detail Links**: `AllowSelect` (`"select"`), `SetAllowlist`, `GrantAllowlist`, `Allowed`, `DetailLink`, `AppendDetailLink`.
- **Lifecycle & Service Types**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`, `Install`, `Actor`, `Session`, `User`, `Config`, `FindByIdentifierFunc`, `SetPasswordFunc`, `IssueSessionFunc`.

### HTML Fragments (`plugins/users/lib/fragments`)

Registers 33 named `Frag*` HTML fragments (`lariv.users.*`) covering page shells (`FragDocument`, `FragNav`, `FragCard`, `FragModal`), chrome (`FragTopbar`, `FragSidebar`, `FragDetailNav`, `FragSelfNav`, `FragEffectiveSwitcher`), forms (`FragUserForm`, `FragUserFields`, `FragLoginForm`, `FragPasswordForm`, `FragRoleSelect`, `FragTimezoneSelect`, `FragMiniForm`), tables/pickers (`FragListForm`, `FragListTable`, `FragColumnPicker`, `FragFilterInput`, `FragSortLink`, `FragUserRow`, `FragPagination`, `FragPicker`), and detail/status views (`FragUserDetail`, `FragDisplayField`, `FragUnauthorized`, `FragUnauthenticated`, `FragMenuItem`, `FragErrorText`, `FragField`, `FragHiddenField`, `FragOption`). The `fragments` package also exports view structs, `Child`, `Fail`, and `With*`/`*From` context overlay helpers.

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

## Key Design Decisions

- **Salt-bound JWT revocation**: JWT `sub` embeds `<userID>-<base64(password_salt)>` and is compared in constant time against the live database row on every request. Rotating a password (new 256-byte salt) immediately invalidates all existing session cookies without a token blacklist table.
- **No-import bus contract**: Guards (`users.guards.*`), current principal readers (`users.current_role`, `users.current_user`), and services (`users.services.*`) are published under unnamed Go function signatures so sibling plugins assert them directly via `core.App` without importing `plugins/users/lib`.
- **Fail-closed allowlists**: An empty or missing allowlist admits **only** roles with `Role.IsSuperuser == true`. `RequireRole` evaluates `Allowed` at request time, so plugins can register custom roles or extend allowlists in any order before traffic arrives.
- **Impersonation checks actual vs. effective identity**: `resolveEffective` silently ignores the `effective-user` cookie unless `session.Actual.Role` is a superuser and the target is not a superuser. `/users/effective-user` is guarded by `requireActualSuperuser` (checking `Actual.Role`) so an impersonating superuser can always switch back. `assignableRole` prevents non-superusers from granting or revoking any superuser role while allowing edits that leave an existing superuser role intact.
- **Secret exclusion in Lucene and session contexts**: `models.lariv.user` excludes `password` and `password_salt` via `LuceneExclude` so they cannot be queried or exposed in editor schemas, and `withSessionDefaultTZ` clears both slices from `Effective` and `Actual` on every request context.
- **Ephemeral key fallback**: Empty `Config.SigningKey` or `Config.JwtIssuer` generate random 64-byte keys lazily on first use (`signingMaterial`). Sessions stay valid for the process lifetime in dev/tests, while production deployments should configure stable base64 64-byte keys so sessions survive restarts.
- **HTTP `QUERY` body isolation**: List, picker, and effective-user search accept RFC 10008 `QUERY` requests. `requestValues` reads only the bounded (`10 MiB`) request body for `QUERY` and ignores URL query parameters, avoiding accidental parameter mixing.
- **Relocation-safe links & `users.home`**: Raw route paths live only in `routeTable`. Pages resolve hrefs via `httplib.Path` and `users.home` stores a route key rather than a path, so `httplib.RelocateOwner` moves the entire UI cleanly without breaking redirects or the dashboard tile.
- **Resilient `revalidate_users` CLI**: Email/phone re-normalization logs warnings and skips invalid or conflicting rows instead of stopping halfway through a batch.
- **Login form error isolation**: `LoginForm` renders `users.login_links` fragments *inside* `<lariv-form>` because `lariv-form` replaces itself on 422 re-renders; content placed outside would be duplicated on every failed attempt.
