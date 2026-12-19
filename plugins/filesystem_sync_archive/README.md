# `lariv.filesystem_sync_archive`

`lariv.filesystem_sync_archive` (`v0.0.1`, fingerprint `bfc2a815-a997-42b7-811d-9954c273940b`) lets authorized users upload an archive (`.zip`, `.tar`, `.tgz`, `.tar.gz`, `.tar.bz2`, `.tar.xz`, `.tar.zst`, `.7z`, `.rar`, or a single compressed stream), unpack it into a temporary directory via `github.com/hashicorp/go-extract`, sync the extracted tree into a `lariv.filesystem` folder through `lariv.filesystem_sync`, and stream live extraction/sync progress over Server-Sent Events (`<lariv-zip-progress>`).

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    PG["lariv.pgdb<br/>(provide_pgdb)"]
    HS["lariv.http_server<br/>(provide_routes, provide_html_frags)"]
    WC["lariv.web_components<br/>(provide_web_components)"]
    US["lariv.users<br/>(lariv.users.register)"]
    FS["lariv.filesystem<br/>(provide_filesystem)"]
    SY["lariv.filesystem_sync<br/>(lariv.filesystem_sync.register)"]

    P["Provide: lariv.filesystem_sync_archive.provide<br/>(RegisterComponents: lariv-zip-progress)"]
    R["Register: lariv.filesystem_sync_archive.register<br/>(Install)"]

    P --> R
    PG --> R
    HS --> R
    WC --> R
    US --> R
    FS --> R
    SY --> R
    HT -.->|"plugin dep"| R

    R --> I1["Seed filesystem_sync_archive.progress (*progressHub)"]
    I1 --> I2["Mount form/submit/progress routes + _partial/_nav"]
    I2 --> I3["Register filesystem.sidebar_items entry"]
    I3 --> I4["Register document, nav, and body HTML fragments"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.pgdb` (`cd31135f-df64-4153-bdba-e6b7046de967`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`), `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`), `lariv.users` (`7edd2810-b778-4441-84b1-d25c3b25ea47`), `lariv.filesystem` (`9d9d86f2-a618-42a3-a86a-f21c0d409fcb`), `lariv.filesystem_sync` (`e9a83450-d64f-4115-bd64-046fc216d1ea`).
- **Phase dependencies** (`lariv.filesystem_sync_archive.register`): `ProvidePhaseMeta`, `pgdblib.ProvidePgDBPhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, `httpserverlib.ProvideHTMLFragsPhaseMeta`, `webcomponentslib.ProvideWebComponentsPhaseMeta`, `userslib.RegisterPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, and `filesystemsynclib.RegisterPhaseMeta`.
- **Provide phase note**: `ProvidePhase.Begin` calls `RegisterComponents(app)` (writing to `web_components`), though `GetPlugin().Provide` declares no `Dependencies` on `webcomponentslib.ProvideWebComponentsPhaseMeta`.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `filesystem_sync_archive.progress` | `*progressHub` | Register (write) / End (delete namespace) | In-memory SSE progress hub keyed by UUID and scoped to owner `UserID` |
| `web_components["lariv-zip-progress"]` | `webcomponents.Component` | Provide (write) | Embedded progress bar web component (`lib/js/lariv-zip-progress.js`) |
| `filesystem.sidebar_items["lariv.filesystem_sync_archive"]` | `fsLib.SidebarItem` | Register (write) | Modal trigger (`Order: 10`) shown only when `authorize_create_in` allows the user |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Register (write) | Form, submit, and SSE progress routes (plus `_partial`/`_nav` for GET) |
| `html_frags` | `*map[string]httplib.HTMLFrag` | Register (write) | Registers `document`, `nav`, and `body` fragments |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Route build (read) | Auth guard wrapping all mounted routes |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Request-time read | Resolves `(UserID, Role, Superuser, ok)` into `usersLib.Actor` |
| `filesystem.services.authorize_create_in` | `fsLib.AuthorizeCreateInFunc` | Request-time read | Guards sidebar entry, form GET, and submit POST |
| `filesystem.services.folder_sidebar` | `fsLib.FolderSidebarFunc` | Request-time read (optional) | Renders surrounding filesystem sidebar |
| `filesystem.services.folder_crumbs` | `fsLib.FolderCrumbsFunc` | Request-time read (optional) | Renders parent folder breadcrumbs |
| `filesystem_sync.services.sync_directory` | `syncLib.SyncDirectoryFunc` | Request-time read | Syncs extracted `[]syncLib.Entry` into the target folder |

## Surface Area

### HTTP Routes (owner: `"filesystem_sync_archive"`)

All routes are wrapped in `users.guards.auth`. Every `GET` route also mounts `_partial` (`/partials/...`) and `_nav` (`/nav/...`) variants (11 routes total).

| Route Name | Method & Path | Behavior |
| --- | --- | --- |
| `form` | `GET /dashboard/filesystem/archive-sync` | Upload form targeting the filesystem root (`parent_id = 0`) |
| `submit` | `POST /dashboard/filesystem/archive-sync` | Extracts uploaded `archive_file`, syncs into root (or form `parent_id`), renders result or 422 form |
| `form_in` | `GET /dashboard/filesystem/archive-sync/in/{parent_id}` | Upload form targeting folder `parent_id` |
| `submit_in` | `POST /dashboard/filesystem/archive-sync/in/{parent_id}` | Extracts and syncs into folder `parent_id` |
| `progress` | `GET /dashboard/filesystem/archive-sync/progress/{progress_id}` | SSE stream emitting `event: progress` JSON frames (`archiveProgress`) for the caller's UUID job |

### HTML Fragments & Web Component

- `lariv.filesystem_sync_archive.document` — full document shell with `<lariv-layout-topbar>`, `webcomponents.TopbarButtons(app)`, and `Nav`.
- `lariv.filesystem_sync_archive.nav` — `<lariv-layout-sidebar>` with `data-lariv-title`, optional sidebar, breadcrumbs, and main content.
- `lariv.filesystem_sync_archive.body` — main content, wrapped in `<lariv-modal>` only for partial `GET` requests.
- Web component: `lariv-zip-progress` (embedded from `lib/js/lariv-zip-progress.js`), connects to `EventSource(progress-url)` on `lariv-form-submitting`.
- `plugins/filesystem_sync_archive/lib/fragments`: `FragDocument`, `FragNav`, `FragBody`, `Crumb`, `Page`, `WithPage`, `PageFrom`, `FormView`, `ResultRow`, `ArchiveResultView`, `Child`, `Fail`, plus generated templ components `ArchiveUploadForm`, `ArchiveResult`, `SidebarModalEntry`, `Shell`, `Nav`, `Body`, `Breadcrumbs`, `ErrorPage`.

### Exported Go API (`plugins/filesystem_sync_archive/lib`)

- **Lifecycle**: `GetPlugin`, `ProvidePhaseMeta`, `RegisterPhaseMeta`, `ProvidePhase`, `RegisterPhase`, `Install`, `RegisterComponents`.
- **Extraction type**: `ExtractResult{Entries, Format, Telemetry, Cleanup}`.

## Examples

Focused snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Registering the `lariv-zip-progress` web component

```go
app := &core.App{}
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

_ = archivelib.ProvidePhase{}.Begin(app)
reg, _ := webcomponents.FromApp(app)
_, hasProgress := reg["lariv-zip-progress"]
fmt.Println("lariv-zip-progress registered:", hasProgress)

_ = archivelib.ProvidePhase{}.End(app)
```

Output:

```text
lariv-zip-progress registered: true
```

### 2. Installing routes, fragments, and sidebar entry

```go
app := &core.App{}
_ = httplib.ProvideRoutesPhase{}.Begin(app)
_ = httplib.ProvideHTMLFragsPhase{}.Begin(app)
app.SetItem(&map[string]any{}, "filesystem", "sidebar_items")

_ = archivelib.Install(app)

routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
frags, _ := httplib.FromApp(app)
sidebar, _ := app.GetItem[*map[string]any]("filesystem", "sidebar_items")

fragNames := []string{fragments.FragDocument, fragments.FragNav, fragments.FragBody}
sort.Strings(fragNames)
fmt.Printf("routes=%d frags=%d sidebar=%d\n", len(*routes), len(frags), len(*sidebar))
for _, name := range fragNames {
	fmt.Println("frag:", name)
}
```

Output:

```text
routes=11 frags=3 sidebar=1
frag: lariv.filesystem_sync_archive.body
frag: lariv.filesystem_sync_archive.document
frag: lariv.filesystem_sync_archive.nav
```

## Key Design Decisions

- **Symlinks skipped, duplicates rejected**: `extractArchive` configures `go-extract` with `WithDenySymlinkExtraction(true)` and `WithContinueOnUnsupportedFiles(true)` so symlinks are skipped and counted in `Telemetry.UnsupportedFiles` (while `archiveTreeTarget.CreateSymlink` also rejects symlinks directly). Duplicate normalized entry paths and file-as-parent conflicts fail with a validation error (422).
- **Bare compressed streams take the upload filename**: When `go-extract` produces a single file named `"goextract-decompressed-content"`, `buildEntries` renames it by stripping one known compression extension (`.gz`, `.bz2`, `.xz`, `.zst`, `.lz4`, `.sz`, `.br`, `.zz`) from the uploaded basename, falling back to `"decompressed"`.
- **In-memory upload buffering & temp-dir staging**: `archiveSubmit` calls `r.ParseMultipartForm(32 << 20)` and reads the uploaded archive via `io.ReadAll`, then extracts files into flat `entry-N` files inside a temporary directory (`os.MkdirTemp("", "lariv-archive-sync-*")`) cleaned up via `ExtractResult.Cleanup`.
- **Owner-isolated SSE progress hub**: `progressHub` requires a valid UUID `progress_id`, binds each job to the initiating `actor.UserID` (denying other users with 404), and keeps finished/drained jobs for `progressGrace` (`30s`). `archiveMeter` throttles extraction events (`100ms` or `1%`) and reads zip central-directory compressed sizes because zip extraction seeks randomly.
- **No double `<lariv-modal>` & non-200 buffering**: `renderPage` sets `page.Modal = page.Modal && r.Method == http.MethodGet && isPartial` so a 422 `POST` re-render replaces `<lariv-form>` in place without nesting another modal. Non-200 responses buffer component output directly because `httplib.HTMLFragHandler` always writes HTTP 200.
- **Direct route prefix**: Routes are mounted directly under `/dashboard/filesystem/archive-sync` (not relocated). Because `installRoutes` appends `_partial` and `_nav` for every `GET` route, the SSE `progress` endpoint also has `/partials/...` and `/nav/...` registrations.
- **Error transparency on submit**: `reportError` logs 500-class errors server-side and returns the raw error message to the 422 form rather than hiding it behind a generic string.
- **No Go-level `Provide` dependency on `web_components`**: `ProvidePhase.Begin` calls `RegisterComponents`, so the host must run `webcomponentslib.ProvideWebComponentsPhaseMeta` before `lariv.filesystem_sync_archive.provide`.
