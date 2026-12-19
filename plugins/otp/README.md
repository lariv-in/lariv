# `lariv.otp`

`lariv.otp` (`v0.0.1`, fingerprint `0cf7c4a1-ecb8-4393-87b0-7d87c39ba655`) provides SMS (MSG91) and email (SMTP) one-time password login, optional password reset, a superuser preferences UI, a `"Forgot password?"` login link, and the `otp.services.send_email` bus service.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    US["lariv.users<br/>(lariv.users.register)"]
    DB["lariv.dashboard<br/>(provide)"]
    PG["lariv.pgdb<br/>(provide_pgdb)"]
    MG["lariv.migration<br/>(provide_migration)"]
    HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
    WC["lariv.web_components<br/>(provide_web_components)"]

    P["Provide: lariv.otp.provide<br/>(SeedBus -> otp.cache)"]
    R["Register: lariv.otp.register<br/>(Install)"]

    P --> R
    US --> R
    DB --> R
    PG --> R
    MG --> R
    HS --> R
    WC --> R
    HT -.->|"plugin dep"| R

    R --> I1["Publish otp.services.send_email"]
    I1 --> I2["Add migration otp.create_otp_preferences (v1)"]
    I2 --> I3["Mount /otp/* + /nav/otp/* routes"]
    I3 --> I4["Register dashboard tile, 11 HTML fragments, login link"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.users` (`7edd2810-b778-4441-84b1-d25c3b25ea47`), `lariv.dashboard` (`cd33d91e-9170-4796-9cd0-7f71a9b6dd3e`), `lariv.pgdb` (`cd31135f-df64-4153-bdba-e6b7046de967`), `lariv.migration` (`4cbeb23e-f98f-4e8c-9452-d5fdb8062881`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`), `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`).
- **Phase dependencies** (`lariv.otp.register`): `ProvideOTPPhaseMeta`, `userslib.RegisterPhaseMeta`, `dashboardlib.ProvideAppsPhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `migrationlib.ProvideMigrationPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `otp.cache` | `*MemoryCache` | Provide (write) / End (delete) | Process-local, concurrent-safe OTP code store (5-minute TTL) |
| `otp.services.send_email` | `SendEmailFunc` | Register (write) | Sends plain-text SMTP email (subject `"Your OTP Code"`) using `otp_preferences` |
| `users.login_links["lariv.otp.login_link"]` | `string` | Register (write) | Adds `"lariv.otp.login_link"` after the `lariv.users` login form |
| `dashboard.apps.lariv.otp` | `dashboard.AppTile` | Register (write) | OTP Preferences tile (`Roles` empty so only superusers see it, icon `"key"`) |
| `migrations` | `*migration.Registry` | Register (write via `Add("otp", ...)`) | Registers `create_otp_preferences` (v1) in schema `otp` |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Register (write via `Mount`) | Mounts 9 `/otp/*` routes plus 5 `/nav/otp/*` GET variants (owner `"otp"`) |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Register (write via `Register`) | Registers 11 `lariv.otp.*` fragments |
| `db.pg` | `*pgxpool.Pool` | Request/service read | Loads and saves the singleton `otp.otp_preferences` row |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Route-resolution read | Auth guard wrapping `/otp/preferences` |
| `users.guards.optional_auth` | `func(*core.App, http.Handler) http.Handler` | Route-resolution read | Optional-auth guard wrapping `/otp/login/sms` and `/otp/login/email` |
| `users.current_role` | `func(context.Context) (string, bool, bool)` | Request-time read | Checks signed-in state (login redirects) and superuser flag (preferences) |
| `users.services.find_by_identifier` | `usersLib.FindByIdentifierFunc` | Request-time read | Looks up users by phone or email |
| `users.services.set_password` | `usersLib.SetPasswordFunc` | Request-time read | Optional password reset during `/otp/verify` |
| `users.services.issue_session` | `usersLib.IssueSessionFunc` | Request-time read | Issues login session cookie after successful OTP verification |
| `users.home` | `string` | Request-time read | Route key resolved for post-login / already-signed-in redirects |

## Surface Area

### HTTP Routes (owner: `"otp"`)

Every `GET` route also auto-mounts a `/nav/...` variant (`<name>_nav`).

| Route Name | Method & Path | Guard | Behavior |
| --- | --- | --- | --- |
| `forgot` | `GET /otp/forgot-password` | none | Method chooser linking to email OTP, phone OTP, and login |
| `phone_get` / `phone_post` | `GET`/`POST /otp/login/sms` | `optional_auth` | Redirects signed-in users to `users.home`; looks up user by phone, generates & sends SMS OTP via MSG91, redirects to `/otp/verify?identifier=...` |
| `email_get` / `email_post` | `GET`/`POST /otp/login/email` | `optional_auth` | Redirects signed-in users to `users.home`; looks up user by email, generates & sends email OTP via SMTP, redirects to `/otp/verify?identifier=...` |
| `verify_get` / `verify_post` | `GET`/`POST /otp/verify` | none | Reads `?identifier=...` (redirects to login if empty), checks 6-digit single-use OTP, optionally resets password, issues session, redirects to `users.home` |
| `preferences_get` / `preferences_post` | `GET`/`POST /otp/preferences` | `auth` + superuser | Loads/saves singleton `otp.otp_preferences`; returns HTTP 403 (`FragForbidden`) to non-superusers |

### HTML Fragments (`plugins/otp/lib/fragments`)

- Shells: `FragCard` (`lariv.otp.card`), `FragDocument` (`lariv.otp.document`), `FragNav` (`lariv.otp.nav`), `FragSidebar` (`lariv.otp.sidebar`).
- Views & embeds: `FragForgot` (`lariv.otp.forgot`), `FragPhoneRequest` (`lariv.otp.phone_request`), `FragEmailRequest` (`lariv.otp.email_request`), `FragVerify` (`lariv.otp.verify`), `FragPreferences` (`lariv.otp.preferences`), `FragLoginLink` (`lariv.otp.login_link`), `FragForbidden` (`lariv.otp.forbidden`).
- View helper: `Form{Values, Errors}` with `Value(name)` and `Error(name)`, plus `Child` and `Fail`.

### Database Schema (`lib/migrate.go`)

- Migration v1 `create_otp_preferences` (schema `otp`): creates `otp_preferences` singleton table holding `sms_otp_template_id`, `otp_template_id`, `msg91_auth_key`, `sms_otp_field_name`, `sms_otp_extra_fields`, `email_otp_template_string`, `smtp_host`, `smtp_port`, `smtp_username`, `smtp_password`, and `smtp_from`. `loadPreferences` auto-inserts an empty row on `pgx.ErrNoRows`.

### Delivery Channels

- **MSG91 SMS** (`lib/msg91.go`, `lib/otp.go`): POSTs to `https://control.msg91.com/api/v5/flow` (15s timeout, `authkey` header, `short_url: "1"`, `realTimeResponse: "1"`). Uses `sms_otp_template_id` (falling back to `otp_template_id`), writes the code under `sms_otp_field_name` (default `"otp"`), strips leading `+` from `mobiles`, and merges parsed JSON from `sms_otp_extra_fields`.
- **SMTP Email** (`lib/smtp.go`, `lib/otp.go`, `lib/services.go`): replaces `"$otp"` in `email_otp_template_string`; connects with 15s dial/connection deadline on `smtp_port` (default `25`); upgrades via opportunistic `STARTTLS` (`tls.VersionTLS12`); authenticates with `PLAIN` when `smtp_username` is set; normalizes LF to CRLF with fixed subject `"Your OTP Code"`.

### Exported Go API (`plugins/otp/lib`)

- **Cache & config**: `MemoryCache`, `Preferences`.
- **Service type**: `SendEmailFunc`.
- **Lifecycle**: `GetPlugin`, `ProvideOTPPhaseMeta`, `RegisterPhaseMeta`, `ProvideOTPPhase`, `RegisterPhase`, `SeedBus`, `Install`.

## Examples

Focused snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Seeding and tearing down `otp.cache`

```go
app := &core.App{}
phase := otplib.ProvideOTPPhase{}

_ = phase.Begin(app)
cache, ok := app.GetItem[*otplib.MemoryCache]("otp", "cache")
fmt.Println("seeded:", ok && cache != nil)

_ = phase.End(app)
_, ok = app.GetItem[*otplib.MemoryCache]("otp", "cache")
fmt.Println("after end:", ok)
```

Output:

```text
seeded: true
after end: false
```

### 2. Inspecting plugin metadata

```go
p := otplib.GetPlugin()
fmt.Printf("%s %s (%d deps, %d provide, %d register)\n",
	p.Name, p.Version, len(p.Dependencies), len(p.Provide), len(p.Register))
```

Output:

```text
lariv.otp v0.0.1 (7 deps, 1 provide, 1 register)
```

## Key Design Decisions

- **No Go import of `lariv.users` behavior**: `otp` imports `users/lib` only for shared types (`User`, `FindByIdentifierFunc`, `SetPasswordFunc`, `IssueSessionFunc`) and resolves guards, `current_role`, `home`, and services dynamically from the bus.
- **Single-use, constant-time, 5-minute codes**: Codes are 6-digit zero-padded strings from `crypto/rand.Int`. `verifyOTP` compares with `subtle.ConstantTimeCompare` and deletes on match; expired entries are lazily evicted on lookup. Because `MemoryCache` is in-process, codes do not persist across restarts or multiple instances.
- **Identifier normalization**: Phone cache keys strip whitespace and leading `+` signs to match MSG91 digit format. Email cache keys lowercase, trim whitespace, and drop characters outside `[a-z0-9@._+-]`. Identifiers containing `"@"` route to the email namespace; all others route to phone.
- **Store-only fallback vs strict service**: When SMS or SMTP settings are incomplete, `sendSMSOTP` and `sendEmailOTP` still generate and store the code for verify-only and return `nil` (for local/dev flows). By contrast, `otp.services.send_email` returns an error when the recipient is empty or SMTP host/from is missing.
- **Plaintext credential storage**: `otp.otp_preferences` stores `msg91_auth_key` and `smtp_password` as plain `text` columns, gated behind superuser-only `/otp/preferences`.
- **In-place form errors**: `formError` re-renders only `state.Main` with HTTP 422 directly via `fragmentComponent` so `<lariv-form>` swaps validation errors without dropping the HTTP status code.
