# `lariv.filesystem`

`lariv.filesystem` (`v0.0.1`, fingerprint `9d9d86f2-a618-42a3-a86a-f21c0d409fcb`) provides a virtual filesystem backed by PostgreSQL `ltree` paths, pluggable blob storage (local directory or Google Cloud Storage), Unix-style node/root permissions, Lucene search (including computed folder totals), zip archiving, embedded web components (`lariv-fs-picker`), templ HTML fragments, HTTP routes under `/dashboard/filesystem`, and `core.App` bus services.

## Lifecycle & Dependencies

Depends on 11 plugins:

| Plugin | Version | Fingerprint |
| --- | --- | --- |
| `lariv.html_template` | `v0.0.1` | `69594f49-91ea-45f2-8a28-a11051d81810` |
| `lariv.net_rpc` | `v0.0.1` | `faf3d80d-aacd-476f-a7fb-fba8b870069a` |
| `lariv.config` | `v0.0.1` | `8f8349e5-1d0e-4265-86b9-1ae4db49919d` |
| `lariv.pgdb` | `v0.0.1` | `cd31135f-df64-4153-bdba-e6b7046de967` |
| `lariv.migration` | `v0.0.1` | `4cbeb23e-f98f-4e8c-9452-d5fdb8062881` |
| `lariv.http_server` | `v0.0.1` | `13d02b15-5b90-45f4-9530-8531cd408486` |
| `lariv.web_components` | `v0.0.1` | `d9e07f18-cbd7-4018-88a7-45b66b7ff49c` |
| `lariv.users` | `v0.0.1` | `7edd2810-b778-4441-84b1-d25c3b25ea47` |
| `lariv.dashboard` | `v0.0.1` | `cd33d91e-9170-4796-9cd0-7f71a9b6dd3e` |
| `lariv.typst` | `v0.0.1` | `577a6b92-f242-4cc7-a70f-76b7a5a428bf` |
| `lariv.codemirror` | `v0.0.1` | `d6047760-0819-4294-b095-78bca2edfd61` |

```mermaid
flowchart LR
    subgraph Deps["Dependency Phases"]
        WC["web_components.provide"]
        CFG["config.provide"]
        PG["pgdb.provide"]
        MIG["migration.provide"]
        RT["http_server.provide_routes"]
        HF["http_server.provide_html_frags"]
        US["users.register"]
        DB["dashboard.provide_apps"]
        TY["typst.register_route<br/>typst.register_component"]
        CM["codemirror.provide"]
    end

    subgraph Provide
        P1["lariv.filesystem.provide<br/>(SeedExtensions,<br/>RegisterComponents)"]
    end

    subgraph Register
        R1["lariv.filesystem.register<br/>(Install: config defaults, storeHolder,<br/>model, 15 services, v1/v2 migrations,<br/>routes, tile, html_frags)"]
    end

    subgraph Runtime["First Use (no Run phase)"]
        S1["storeHolder.get()<br/>(NewFilestore from config.filesystem)"]
    end

    subgraph Teardown["End (LIFO)"]
        E1["provide.End<br/>(delete filesystem namespace)"]
    end

    P1 --> R1
    WC --> R1
    CFG --> R1
    PG --> R1
    MIG --> R1
    RT --> R1
    HF --> R1
    US --> R1
    DB --> R1
    TY --> R1
    CM --> R1
    R1 --> S1
    R1 --> E1
```

Phase metadata exported from `plugins/filesystem/lib`:

| Phase Meta | Phase Name | Stage | Fingerprint |
| --- | --- | --- | --- |
| `ProvideFilesystemPhaseMeta` | `lariv.filesystem.provide` | Provide | `75140ec7-2c90-41a7-8dc5-e54d1c3e5392` |
| `RegisterPhaseMeta` | `lariv.filesystem.register` | Register | `1d68a5c0-a1c0-4c81-8026-899dce58c1c3` |

`lariv.filesystem` has no `Run` phase; `storeHolder` lazily constructs the `Filestore` on first use after `lariv.config` decodes `[filesystem]`.

## Bus Keys

### Consumed

| Key Path | Go Type | Purpose |
| --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | PostgreSQL connection pool from `lariv.pgdb` |
| `routes` | `*map[string]core.AppGetter[httplib.Route]` | Route registry from `lariv.http_server` |
| `html_frags` | `*map[string]httplib.HTMLFrag` | HTML fragment registry from `lariv.http_server` |
| `migrations` | `*migration.Registry` | Migration registry from `lariv.migration` (`Registry.Add("filesystem", ...)`) |
| `config.filesystem` | `*FilesystemConfig` | Decoded `[filesystem]` config read lazily on first `StoreFromBus` call |
| `dashboard.apps` | `*map[string]any` | Launchpad tile registry from `lariv.dashboard` |
| `users.guards.auth` | `func(*core.App, http.Handler) http.Handler` | Auth middleware wrapping every filesystem route |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Effective principal `(userID, role, superuser, ok)` |
| `roles.lariv.catalog` | Role catalog (via `users.Roles` / `users.TitleOf`) | Role dropdown options, validation, and display titles |

### Published

| Key Path | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `config.filesystem` | `*FilesystemConfig` | Register | Defaults (`local`, `filesystem`) before TOML decode |
| `filesystem.store` | `*storeHolder` (or `Filestore` in tests) | Register | Lazy blob store builder; deleted in Provide `End` |
| `filesystem.sidebar_items` | `*map[string]any` (entries: `SidebarItem`) | Provide | Addon entries in root/folder sidebars, sorted by `Order`, `Key` |
| `filesystem.detail_actions` | `*map[string]any` (entries: `DetailAction`) | Provide | Addon buttons in node detail headers, sorted by `Order`, `Key` |
| `filesystem.on_change` | `*map[string]any` (entries: `OnNodeChangeFunc`) | Provide | Mutation listeners invoked in sorted key order |
| `models.filesystem.node` | `*pgdb.Model` | Register | `filesystem.filesystem_nodes` column/Lucene catalog |
| `migrations["filesystem"]` | `migration.Migration` (v1, v2) | Register | Schema migrations via `migration.Registry` |
| `dashboard.apps["lariv.filesystem"]` | `dashboard.AppTile` | Register | Launchpad tile (`"Filesystem"`, icon `"folder"`, role `RoleAdmin`) |
| `routes` | `core.AppGetter[httplib.Route]` | Register | All routes below plus `_partial` (`GET`/`QUERY`) and `_nav` (`GET`) variants |
| `html_frags` | `httplib.HTMLFrag` | Register | `lariv.filesystem.document`, `lariv.filesystem.nav`, `lariv.filesystem.body` |
| `filesystem.services.get_node` | `GetNodeFunc` | Register | Load one `NodeInfo` by ID |
| `filesystem.services.get_by_path` | `GetNodeByPathFunc` | Register | Load one `NodeInfo` by slash path |
| `filesystem.services.open_node` | `OpenNodeFunc` | Register | Open blob reader, `NodeInfo`, and size by ID |
| `filesystem.services.replace_content` | `ReplaceContentFunc` | Register | Replace a file node's blob bytes and fire `on_change` |
| `filesystem.services.create_file_at` | `CreateFileAtFunc` | Register | Ensure directory path and create a file, firing `on_change` |
| `filesystem.services.ensure_directory` | `EnsureDirectoryFunc` | Register | Idempotently create missing directories with owner/role and fire `on_change` per created folder |
| `filesystem.services.get_store` | `GetStoreFunc` | Register | Resolve the configured `Filestore` |
| `filesystem.services.notify_change` | `NotifyChangeFunc` | Register | Invoke `filesystem.on_change` listeners |
| `filesystem.services.encode_label` | `EncodeLabelFunc` | Register | Encode a node name to an `ltree` label |
| `filesystem.services.decode_label` | `DecodeLabelFunc` | Register | Decode an `ltree` label to a node name |
| `filesystem.services.sanitize_name` | `SanitizeNameFunc` | Register | Sanitize a node name |
| `filesystem.services.authorize_create_in` | `AuthorizeCreateInFunc` | Register | Check create permission inside `parentID` (`0` = root) |
| `filesystem.services.authorize_change` | `AuthorizeChangeFunc` | Register | Check write permission on a `Node` |
| `filesystem.services.folder_sidebar` | `FolderSidebarFunc` | Register | Render the filesystem sidebar component for `folderID` (`0` = root) |
| `filesystem.services.folder_crumbs` | `FolderCrumbsFunc` | Register | Return breadcrumb trail (`[]CrumbInfo`) for `folderID` (`0` = root) |

Plugins writing to `filesystem.sidebar_items`, `filesystem.detail_actions`, or `filesystem.on_change` must declare `lariv.filesystem` in their dependencies so Provide runs first.

## Surface Area

### Configuration (`[filesystem]`)

| Field | TOML Key | Default | Notes |
| --- | --- | --- | --- |
| `StorageBackend` | `storageBackend` | `"local"` | `StorageLocal` (`"local"`) or `StorageGCS` (`"gcs"`) |
| `LocalDir` | `localDir` | `"filesystem"` | Relative to cwd unless absolute |
| `GCSBucket` | `gcsBucket` | `""` | Required when `storageBackend = "gcs"` |
| `GCSCredentialsFile` | `gcsCredentialsFile` | `""` | Optional; uses Application Default Credentials if empty |
| `GCSPrefix` | `gcsPrefix` | `"lariv/"` | Normalized to strip surrounding `/` and append trailing `/` |

### Storage Backends (`storage.go`)

- `Filestore` interface: `Save(ctx, r, ext)`, `Open(ctx, key)`, `Size(ctx, key)`, `Delete(ctx, key)`.
- `LocalFilestore` (`NewLocalFilestore(dir)`): stores opaque `"store-<uuid><ext>"` base-name keys in `dir`; rejects traversal keys and treats unresolvable keys (e.g. GCS object names) as `ErrMissingBlob`.
- `GCSFilestore` (`NewGCSFilestore(ctx, bucket, credentialsFile, prefix)`): stores full object names `<prefix><uuid><ext>` in `bucket`; includes `Close()`; maps `storage.ErrObjectNotExist` to `ErrMissingBlob`.
- `NewFilestore(ctx, cfg)` selects backend from `FilesystemConfig.StorageBackend`; `StoreFromBus(app)` returns a directly mounted `Filestore` or resolves the lazy `*storeHolder`.
- `ErrMissingBlob` sentinel error.

### Models & Migrations (`model.go`, `migrate.go`)

- **Migration v1 (`create_filesystem`)**: enables `ltree` and `pg_trgm` in `public`, installs `IMMUTABLE STRICT` SQL function `decode_label(public.ltree)` (matching Go `DecodeLabel`), creates `filesystem_nodes` (with unique btree on `path`, GiST on `path`, btree on `owner_id`, GIN trigram on `decode_label(path)`), creates `filesystem_preferences`, and seeds row `id = 1` with `Legacy()` permissions.
- **Migration v2 (`add_size_bytes`)**: adds nullable `size_bytes bigint` to `filesystem_nodes` and partial index `filesystem_nodes_size_uncached` (`WHERE NOT is_directory AND size_bytes IS NULL`).
- **`pgdb.Model` (`models.filesystem.node`)**: `Schema: "filesystem"`, `Table: "filesystem_nodes"`, `DefaultSearchField: "name"`, `LuceneExclude: ["file_path", "size_bytes"]`. Fields: `id`, `created_at`, `updated_at`, `path` (`Expression: "path::text"`), `name` (`Expression: "filesystem.decode_label(path)"`), `is_directory`, `file_path`, `size_bytes`, `owner_id`, `role`, `permissions`, and computed `size` (`pgdb.BinarySize`, `ComputeNeeds: [path, is_directory, size_bytes]`).
- Node/preference types & CRUD: `Node` (`Name()`, `Depth()`), `Preferences`, `NewNode`, `Model(app)`, `GetNode`, `NodeAtPath`, `ListChildren`, `Ancestors`, `Descendants`, `AllNodes`, `Create`, `Rename`, `Move`, `DeleteTree`, `DeleteChildren`, `SetAccess`, `SetAccessAll`, `EnsureDirectoryPath`, `LoadPreferences`, `SavePreferences`, `ParentPath`.

### HTTP Routes (`routes.go`)

All routes live under `/dashboard/filesystem` and are wrapped in `users.guards.auth` -> `denyUnassigned` (blocks `users.RoleUnassigned` unless `Superuser`). Permission routes additionally apply `requireAdmin` (admin or superuser) and handler-level `AuthorizeSetAccess`/`AuthorizeSetRootAccess` (owner or superuser). Every `GET` route also mounts `_partial` and `_nav` variants; every `QUERY` route also mounts a `_partial` variant.

| Route Name | Method(s) | Path | Notes |
| --- | --- | --- | --- |
| `root` / `root_query` | `GET`, `QUERY` | `/dashboard/filesystem` | Root detail page and top-level listing |
| `create` / `create_submit` | `GET`, `POST` | `/dashboard/filesystem/create` | Create folder or single file at root |
| `create_in` / `create_in_submit` | `GET`, `POST` | `/dashboard/filesystem/create/in/{parent_id}` | Create folder or single file in folder |
| `upload` / `upload_submit` | `GET`, `POST` | `/dashboard/filesystem/upload` | Multi-file upload at root |
| `upload_in` / `upload_in_submit` | `GET`, `POST` | `/dashboard/filesystem/upload/in/{parent_id}` | Multi-file upload in folder |
| `select` / `select_in` (+ `_query`) | `GET`, `QUERY` | `/dashboard/filesystem/select[/in/{parent_id}]` | Folder picker |
| `file_select` / `file_select_in` (+ `_query`) | `GET`, `QUERY` | `/dashboard/filesystem/file-select[/in/{parent_id}]` | File picker |
| `file_selected` (+ `_query`) | `GET`, `QUERY` | `/dashboard/filesystem/file-selected` | Selected-files table for multi-file inputs |
| `node_select` / `node_select_in` (+ `_query`) | `GET`, `QUERY` | `/dashboard/filesystem/node-select[/in/{parent_id}]` | Any-node picker |
| `move_select` / `move_select_in` (+ `_query`) | `GET`, `QUERY` | `/dashboard/filesystem/move-select[/in/{parent_id}]` | Move destination folder picker |
| `download_root` | `GET` | `/dashboard/filesystem/download` | Zip archive of entire filesystem |
| `bulk_delete` / `bulk_delete_submit` | `GET`, `POST` | `/dashboard/filesystem/bulk-delete` | Bulk delete confirmation and submit |
| `bulk_move` / `bulk_move_submit` | `GET`, `POST` | `/dashboard/filesystem/bulk-move` | Bulk move form and submit |
| `bulk_download` | `GET` | `/dashboard/filesystem/bulk-download` | Zip archive of selected nodes |
| `permissions` / `permissions_submit` | `GET`, `POST` | `/dashboard/filesystem/permissions` | Root access form (admin middleware + owner/superuser) |
| `node` / `node_query` | `GET`, `QUERY` | `/dashboard/filesystem/{id}` | Node detail page (`QUERY` allowed for directories only) |
| `edit` / `edit_submit` | `GET`, `POST` | `/dashboard/filesystem/{id}/edit` | Rename node (and optional file replacement) |
| `content` | `POST` | `/dashboard/filesystem/{id}/content` | Save inline code/text editor (max `MaxTextBytes` = 1 MiB) |
| `delete` / `delete_submit` | `GET`, `POST` | `/dashboard/filesystem/{id}/delete` | Delete confirmation and submit |
| `move` / `move_submit` | `GET`, `POST` | `/dashboard/filesystem/{id}/move` | Move node confirmation and submit |
| `node_permissions` / `node_permissions_submit` | `GET`, `POST` | `/dashboard/filesystem/{id}/permissions` | Node access form (admin middleware + owner/superuser) |
| `download` | `GET` | `/dashboard/filesystem/{id}/download` | Stream file or zip directory |
| `pdf` | `GET` | `/dashboard/filesystem/{id}/pdf` | In-browser Typst PDF preview for `.typ` files |

### Permissions, Components, Fragments & Helpers

- **Permissions (`permissions.go`)**: `Permissions` (`int32` bitmask: `UserRead`/`UserWrite`/`UserExecute`, `RoleRead`/`RoleWrite`/`RoleExecute`, `OtherRead`/`OtherWrite`/`OtherExec`, `AllRead`/`AllWrite`/`AllExecute`), `Right` (`RightRead`, `RightWrite`, `RightExecute`), presets `ForFile()`, `ForDirectory()`, `ForOwner()`, `Legacy()`, `ForKind(bool)`, methods `Allows`, `Has`, `Describe` (`AccessSummary`), `Summary`. Guards: `AuthorizeView`, `AuthorizeOpen`, `AuthorizeChange`, `AuthorizeSetAccess`, `AuthorizeViewTree`, `RootAllows`, `AuthorizeViewRoot`, `AuthorizeCreateIn`, `AuthorizeSetRootAccess`. Errors: `ErrForbidden`, `ErrConflict`, `ValidationError`.
- **Labels & paths (`label.go`)**: `MaxLabelLength` (`256`), `SanitizeName`, `EncodeLabel`, `DecodeLabel`, `LastLabel`, `JoinPath`.
- **Zip archiving (`zip.go`)**: `BuildZip`, `BuildZipFromNodes` (empty folders preserved with trailing `/`; duplicate top-level selection names receive `-2`, `-3`, ... suffixes; reads refresh `size_bytes`).
- **Web components (`components.go`)**: embeds `lib/js/*` and registers `lariv-fs-picker` in `web_components` during Provide.
- **Extensions (`extensions.go`)**: `SidebarItem`, `DetailAction`, `NodeChangeEvent`, `OnNodeChangeFunc`, `SeedExtensions`, `SidebarItems`, `DetailActions`, `RootURLs`.
- **HTML fragments (`lib/fragments`)**: `FragDocument` (`lariv.filesystem.document`), `FragNav` (`lariv.filesystem.nav`), `FragBody` (`lariv.filesystem.body`); context helpers `WithPage`/`PageFrom`; templ components `Shell`, `Nav`, `Body`, `Sidebar`, `Breadcrumbs`, `ListContents`, `DetailPage`, `NodeForm`, `DeleteConfirm`, `PermissionsForm`, `PickerForm`, `PickerRefresh`, `PDFPage`, `ErrorPage`; fragment helpers `Child`, `Fail`; view types `Page`, `Crumb`, `MenuEntry`, `SidebarSection`, `SidebarView`, `Row`, `SortHeader`, `ListView`, `ActionLink`, `DetailView`, `FieldValue`, `FormView`, `RoleOption`, `PermissionsView`, `PickRow`, `PickerView`, `PDFView`.
- **Lifecycle & setup**: `GetPlugin`, `ProvideFilesystemPhase`, `RegisterPhase`, `Install`, `RegisterComponents`, `MaxTextBytes` (`1048576`).
- **Inline code editor languages (`render.go`)**: `.css` (`css`), `.htm`/`.html` (`html`), `.js`/`.cjs`/`.mjs` (`js`), `.markdown`/`.md` (`markdown`), `.svg` (`svg`), `.typ` (`typst`).

## Examples

All snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go) (no Postgres required).

### 1. Sanitizing, encoding, joining, and decoding `ltree` labels

```go
clean := fslib.SanitizeName("  docs/report final.pdf  ")
label, err := fslib.EncodeLabel(clean)
path := fslib.JoinPath("docs", label)
decoded, _ := fslib.DecodeLabel(fslib.LastLabel(path))
fmt.Println("err:", err)
fmt.Println("path:", path)
fmt.Println("parent:", fslib.ParentPath(path))
fmt.Println("decoded:", decoded)
```

Output:

```text
err: <nil>
path: docs.report_20final_2epdf
parent: docs
decoded: report final.pdf
```

### 2. Exclusive Unix-style permission classes

```go
perms := fslib.UserRead | fslib.UserWrite | fslib.RoleRead | fslib.OtherRead
owner := userslib.Actor{UserID: 1, Role: "staff"}
teammate := userslib.Actor{UserID: 2, Role: "staff"}
stranger := userslib.Actor{UserID: 3}

fmt.Println("summary:", perms.Summary())
fmt.Println("owner write:", perms.Allows(fslib.RightWrite, true, true, owner))
fmt.Println("teammate read:", perms.Allows(fslib.RightRead, false, true, teammate))
fmt.Println("teammate write:", perms.Allows(fslib.RightWrite, false, true, teammate))
fmt.Println("stranger read:", perms.Allows(fslib.RightRead, false, false, stranger))
fmt.Println("owner desc:", perms.Describe().Owner)
```

Output:

```text
summary: user rw- | role r-- | other r-- | all ---
owner write: true
teammate read: true
teammate write: false
stranger read: true
owner desc: Read and Write
```

### 3. Authorizing folder creation and viewing

```go
ownerID := int64(7)
role := "editors"
root := fslib.Preferences{Permissions: fslib.ForDirectory()}
folder := fslib.Node{
	ID:          10,
	Path:        "docs",
	IsDirectory: true,
	OwnerID:     &ownerID,
	Role:        &role,
	Permissions: fslib.ForDirectory(),
}

owner := userslib.Actor{UserID: 7, Role: "editors"}
editor := userslib.Actor{UserID: 8, Role: "editors"}
super := userslib.Actor{UserID: 9, Superuser: true}

fmt.Println("owner create in folder:", fslib.AuthorizeCreateIn(&folder, root, owner) == nil)
fmt.Println("editor create in folder:", fslib.AuthorizeCreateIn(&folder, root, editor) == nil)
fmt.Println("editor view folder:", fslib.AuthorizeView(folder, editor) == nil)
fmt.Println("super create at root:", fslib.AuthorizeCreateIn(nil, root, super) == nil)
```

Output:

```text
owner create in folder: true
editor create in folder: false
editor view folder: true
super create at root: true
```

### 4. Local blob store round-trip

```go
store, err := fslib.NewLocalFilestore(dir)
key, err := store.Save(ctx, strings.NewReader("hello world"), ".txt")
size, _ := store.Size(ctx, key)
rc, _, _ := store.Open(ctx, key)
body, _ := io.ReadAll(rc)
_ = rc.Close()
_ = store.Delete(ctx, key)
_, _, afterDelete := store.Open(ctx, key)

fmt.Println("size:", size)
fmt.Println("body:", string(body))
fmt.Println("missing after delete:", errors.Is(afterDelete, fslib.ErrMissingBlob))
```

Output:

```text
size: 11
body: hello world
missing after delete: true
```

### 5. Extension sorting and owned root URLs

```go
app := &core.App{}
fslib.SeedExtensions(app)

app.SetItem(fslib.SidebarItem{Key: "z_trash", Order: 10, RootURL: "/trash"}, "filesystem", "sidebar_items", "z_trash")
app.SetItem(fslib.SidebarItem{Key: "a_shared", Order: 10, RootURL: "/shared"}, "filesystem", "sidebar_items", "a_shared")
app.SetItem(fslib.SidebarItem{Key: "recent", Order: 1, RootURL: "/recent"}, "filesystem", "sidebar_items", "recent")

noop := func(*core.App, context.Context, fslib.Node, bool) templ.Component { return nil }
app.SetItem(fslib.DetailAction{Key: "preview", Order: 2, Render: noop}, "filesystem", "detail_actions", "preview")
app.SetItem(fslib.DetailAction{Key: "share", Order: 1, Render: noop}, "filesystem", "detail_actions", "share")
```

Output:

```text
sidebar: [recent a_shared z_trash]
urls: [/recent /shared /trash]
actions: [share preview]
```

## Key Design Decisions

- **Lazy `storeHolder` instead of a `Run` phase**: `lariv.commands` executes `serve` inside its `Run` phase and blocks, so plugins ordered after `commands` (via `lariv.users`) never enter `Run` while serving. `Install` stores `*storeHolder` on `filesystem.store`, and `StoreFromBus` builds the backend via `sync.Once` on first use after `lariv.config` has decoded `config.toml`.
- **PostgreSQL `ltree` hierarchy with byte-level hex escaping**: Nodes have no parent foreign key. `EncodeLabel` passes ASCII alphanumerics through and encodes every other byte (including `_`) as `_xx` lowercase hex within `MaxLabelLength` (256 bytes). The `IMMUTABLE STRICT` SQL twin `decode_label(public.ltree)` backs the `pg_trgm` GIN index and must stay byte-for-byte consistent with Go's `DecodeLabel`.
- **Computed `size` backed by `size_bytes` cache**: `file_path` and `size_bytes` are excluded from Lucene; instead `size` is a computed `pgdb.Model` field summing descendants' cached sizes. `cacheSizes` fills uncached rows before Lucene evaluates queries so `Compute` never touches the `Filestore`. `storeSize` guards updates with `WHERE id = $1 AND file_path = $3 AND size_bytes IS DISTINCT FROM $2` so stale reads never overwrite newer blobs.
- **Exclusive permission classes & double-gated permission routes**: `Permissions.Allows` grants unconditionally for superusers and `All*` bits, then checks only the single matching class (owner -> `User*`, role match -> `Role*`, otherwise -> `Other*`). Permission HTTP routes enforce both `requireAdmin` (admin or superuser) and `AuthorizeSetAccess`/`AuthorizeSetRootAccess` (owner or superuser), so a non-owner admin receives HTTP 403.
- **No unreadable ancestor leaks**: `collapsedCrumbs` replaces runs of unreadable ancestors with a single unlinked `"..."` crumb, and `sidebarSections` / `pickerUpHref` omit unreadable ancestors entirely.
- **Unresolvable blob keys treated as missing**: `LocalFilestore.path` rejects non-base-name keys (such as GCS object keys with `/`) with `ErrMissingBlob` rather than fatal errors, keeping listings, searches, and detail pages functional across backend changes.
- **Blob cleanup ordering**: `Create` saves the blob before inserting the row and deletes it if the insert fails; `Rename` removes the old blob only after the database transaction commits; `DeleteTree`/`DeleteChildren` delete rows first and log (rather than fail on) blob delete errors.
- **Modal wrapping cleared on non-GET / full-document loads**: `renderPage` enables `page.Modal` only for partial `GET` requests, preventing a 422 form re-render on `POST` from nesting a second `<lariv-modal>`.
- **Deterministic `on_change` dispatch**: `notifyNodeChange` sorts registered listener keys before invoking each `OnNodeChangeFunc`.
- **Cross-plugin boundary via bus services**: All 15 `filesystem.services.*` closures operate on `NodeInfo` / `CrumbInfo` / bus types so feature plugins never import internal filesystem handlers or SQL helpers.
- **Opaque foreign-key safety**: `pickerForID` restricts the `for` query parameter to `^[A-Za-z0-9_-]{1,64}$` (defaulting to `"destination"`), and `safeExt` drops extensions containing `/` or `\`.
