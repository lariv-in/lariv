# `lariv.filesystem_sync`

`lariv.filesystem_sync` (`v0.0.1`, fingerprint `e9a83450-d64f-4115-bd64-046fc216d1ea`) publishes a transactional directory-merge service (`filesystem_sync.services.sync_directory`) that reconciles an in-memory tree of `Entry` items against a `lariv.filesystem` VNode subtree while preserving matching node IDs and metadata.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    PG["lariv.pgdb (provide_pgdb)"]
    FS["lariv.filesystem (provide_filesystem)"]
    US["lariv.users (lariv.users.register)"]

    R["Register: lariv.filesystem_sync.register (Install)"]
    SVC["Bus: filesystem_sync.services.sync_directory"]

    PG --> R
    FS --> R
    US --> R
    HT -.->|"plugin dep"| R
    R --> SVC
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.pgdb` (`cd31135f-df64-4153-bdba-e6b7046de967`), `lariv.filesystem` (`9d9d86f2-a618-42a3-a86a-f21c0d409fcb`), `lariv.users` (`7edd2810-b778-4441-84b1-d25c3b25ea47`).
- **Phase dependencies** (`lariv.filesystem_sync.register`): `pgdblib.ProvidePgDBPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, and `userslib.RegisterPhaseMeta`.
- There is no `Provide` phase.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `filesystem_sync.services.sync_directory` | `SyncDirectoryFunc` | Register (write) | Directory merge entry point published by `Install` |
| `db.pg` | `*pgxpool.Pool` | Call-time read | Postgres pool for subtree reads and transactional writes |
| `models.filesystem.node` | `*pgdb.Model` | Call-time read | VNode table identifier and SELECT column definitions |
| `filesystem.services.get_store` | `fsLib.GetStoreFunc` | Call-time read | Obtains the `fsLib.Filestore` for blob compare, stage, and cleanup |
| `filesystem.services.notify_change` | `fsLib.NotifyChangeFunc` | Call-time read | Invoked once after commit if any node was created, updated, or deleted |
| `filesystem.services.encode_label` | `fsLib.EncodeLabelFunc` | Call-time read | Encodes sanitized entry names to `ltree` labels |
| `filesystem.services.decode_label` | `fsLib.DecodeLabelFunc` | Call-time read | Formats `ltree` paths for error messages |
| `filesystem.services.sanitize_name` | `fsLib.SanitizeNameFunc` | Call-time read | Sanitizes entry names before duplicate checking and encoding |
| `filesystem.services.authorize_create_in` | `fsLib.AuthorizeCreateInFunc` | Call-time read | Checked for `opts.ParentID` when `opts.EnforceAuth` is `true` |
| `filesystem.services.authorize_change` | `fsLib.AuthorizeChangeFunc` | Call-time read | Checked for updated files and every node inside deleted subtrees when `opts.EnforceAuth` is `true` |

## Surface Area

### Service & Function

- `SyncDirectory(ctx, app, entries, opts) (Summary, error)` — merges `entries` into directory `opts.ParentID` (`0` = root).
- `SyncDirectoryFunc` — type alias `func(ctx context.Context, entries []Entry, opts Options) (Summary, error)` published at `filesystem_sync.services.sync_directory`.
- `Install(app *core.App) error` — publishes the closure binding `app` onto the bus.

### Types & Constants (`types.go`)

- `EntryKind`: `KindFile`, `KindDirectory`.
- `Entry`: `Name`, `Kind`, `Children`, `Content`, `Open`, `Size`, `Permissions`, `HasPermissions`.
- `Options`: `ParentID`, `Actor`, `EnforceAuth`, `OwnerID`, `Role`, `OnProgress`.
- `ProgressEvent`: `Phase` (emitted as `"syncing"`), `Processed`, `Total`, `Path`.
- `Summary`: `DirsCreated`, `DirsKept`, `FilesCreated`, `FilesUpdated`, `FilesUnchanged`, `NodesDeleted`.
- `ErrorCode`: `ErrCodeValidation`, `ErrCodeForbidden`, `ErrCodeConflict`, `ErrCodeNotFound`.
- `SyncError`: `Code`, `Message`, `Err`, `Error()`, `Unwrap()`.

### Lifecycle (`plugin.go`, `register.go`)

- `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).

## Examples

The snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Publishing and looking up the sync service

```go
app := &core.App{}
_ = fssync.Install(app)

syncFn, ok := app.GetItem[fssync.SyncDirectoryFunc]("filesystem_sync", "services", "sync_directory")
fmt.Println("published:", ok && syncFn != nil)

_, err := syncFn(context.Background(), []fssync.Entry{
	{
		Name: "docs",
		Kind: fssync.KindDirectory,
		Children: []fssync.Entry{
			{Name: "readme.md", Kind: fssync.KindFile, Content: []byte("hello")},
		},
	},
}, fssync.Options{ParentID: 0})
fmt.Println("missing-deps:", err)
```

Output:

```text
published: true
missing-deps: database pool not found; is lariv.pgdb installed?
```

### 2. Inspecting a classified `*SyncError`

```go
cause := errors.New("duplicate key value violates unique constraint")
err := error(&fssync.SyncError{
	Code:    fssync.ErrCodeConflict,
	Message: `an item named "readme.md" already exists`,
	Err:     cause,
})

var se *fssync.SyncError
if errors.As(err, &se) {
	fmt.Printf("conflict=%v msg=%s unwrapped=%v\n", se.Code == fssync.ErrCodeConflict, se.Error(), errors.Is(err, cause))
}
```

Output:

```text
conflict=true msg=an item named "readme.md" already exists unwrapped=true
```

## Key Design Decisions

- **Merge preserves VNode IDs and metadata**: Matching directories stay untouched (`DirsKept`). Matching files with unchanged bytes are skipped (`FilesUnchanged`). Matching files with new content update only `file_path`, `size_bytes`, and `updated_at`, preserving `id`, `owner_id`, `role`, and `permissions` (so `ON DELETE RESTRICT` foreign keys stay valid across updates).
- **Two-phase blob staging with best-effort cleanup**: New blobs are saved to the filestore before opening the Postgres transaction (reporting `ProgressEvent{Phase: "syncing"}`). If staging or `tx.Commit` fails, newly staged blobs are deleted in a deferred rollback hook. Replaced and deleted blobs are removed only after `tx.Commit` succeeds. Both cleanup paths log errors without failing the call.
- **`Entry.Open` may run twice, and `Size: 0` is meaningful**: When `Open != nil`, `sameContent` checks `desired.Size` if `>= 0` before calling `Open()` (so leaving `Size` at its zero value `0` treats any non-empty existing file as changed; pass `-1` when unknown). `Open()` is then called again when staging an updated or new file.
- **Empty `FilePath` never matches**: `sameContent` returns `false` when `existing.FilePath == ""`, even for empty desired content.
- **Kind flips and subtree deletion**: Switching a file to a directory (or vice versa) deletes the old subtree via `path <@ $1::public.ltree` and inserts the new node. `planDiff` skips descendants of already-deleted roots.
- **Authorization scope**: When `EnforceAuth` is `true`, `SyncDirectory` verifies `authorize_create_in` for `opts.ParentID`, then verifies `authorize_change` on every updated file and every node inside each deleted subtree (including descendants).
- **Error mapping**: Unique constraint violations (`23505`) on insert become `*SyncError{Code: ErrCodeConflict}`. Other Postgres errors — such as FK `ON DELETE RESTRICT` (`23001`) on delete — are returned wrapped via `%w` so callers can inspect `*pgconn.PgError`.
- **Change notifications & defaults**: `notify_change` fires once post-commit with `NodeChangeEvent{NodeID: opts.ParentID, Subtree: true}` only if at least one node changed. When `HasPermissions` is `false`, files default to `UserRead|UserWrite|RoleRead|OtherRead` and directories add execute bits (`UserExecute|RoleExecute|OtherExec`).
- **Lazy bus resolution**: `Install` only binds the closure; `loadBusDeps` runs on each `SyncDirectory` call.
- **Duplicate detection**: `normalizeTree` rejects both duplicate sanitized names and distinct names whose encoded `ltree` labels collide with `ErrCodeValidation`.
