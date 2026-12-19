# `lariv.documents_filesystem`

`lariv.documents_filesystem` (`v0.0.1`, fingerprint `8f8f46dc-1ae7-4f6d-89be-3a6fb878476b`) patches `lariv.documents` so Lua scripts and Go text/HTML templates have read-only, permission-checked access to `lariv.filesystem` VNodes.

## Lifecycle & Dependencies

```mermaid
flowchart TD
    HT["lariv.html_template"]
    DOC["lariv.documents (provide, register)"]
    FS["lariv.filesystem (provide, register)"]
    US["lariv.users (lariv.users.register)"]

    R["Register: lariv.documents_filesystem.register (Install)"]

    DOC --> R
    FS --> R
    US --> R
    HT -.->|"plugin dep"| R

    R --> P1["RegisterLuaEnvPatch (fs + require)"]
    R --> P2["RegisterTextTemplatePatch"]
    R --> P3["RegisterHTMLTemplatePatch"]
    R --> P4["RegisterLuaTooltipPatch"]
```

- **Plugin dependencies**: `lariv.html_template` (`69594f49-91ea-45f2-8a28-a11051d81810`), `lariv.documents` (`ab608158-26ad-4680-9dbb-5bccc047e373`), `lariv.filesystem` (`9d9d86f2-a618-42a3-a86a-f21c0d409fcb`), `lariv.users` (`7edd2810-b778-4441-84b1-d25c3b25ea47`).
- **Phase dependencies** (`lariv.documents_filesystem.register`): `documentslib.ProvidePhaseMeta`, `documentslib.RegisterPhaseMeta`, `filesystemlib.ProvideFilesystemPhaseMeta`, `filesystemlib.RegisterPhaseMeta`, and `userslib.RegisterPhaseMeta`.
- There is no `Provide` phase.

## Bus Keys

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `db.pg` | `*pgxpool.Pool` | Render-time read | Queries filesystem node metadata via `filesystem.*` helpers |
| `users.current_user` | `func(context.Context) (int64, string, bool, bool)` | Render-time read | Builds `users.Actor` for permission checks; missing/unauthenticated yields anonymous `Actor{}` |

The plugin publishes no bus keys of its own. It also resolves the filesystem model and blob store through `filesystem.Model(app)` and `filesystem.StoreFromBus(app)`, and registers all four patches under key `"lariv.documents_filesystem"` via `lariv.documents`.

## Surface Area

### Lua Globals (`fs.go`)

Installed per document render by `installLuaFS`:

| Global | Signature | Behavior |
| --- | --- | --- |
| `fs.read` | `fs.read(path_or_id) -> string` | Reads file content up to 4 MiB (`maxReadBytes`). Rejects root and directories; requires `AuthorizeView`. Empty `FilePath` returns `""`. |
| `fs.list` | `fs.list(path_or_id?) -> [{ id, name, path, is_dir, size }]` | Omitted/`nil`/`0`/`""`/`"/"` lists root (requires `AuthorizeViewRoot`). Non-root requires directory + `AuthorizeView` + `AuthorizeOpen`. Filters returned children with `AuthorizeView`. |
| `fs.stat` | `fs.stat(path_or_id?) -> { id, name, path, is_dir, size }` | Allows root (returns `{ id=0, name="/", path="/", is_dir=true, size=0 }` if `AuthorizeViewRoot`). Non-root requires `AuthorizeView`. |
| `fs.exists` | `fs.exists(path_or_id?) -> bool` | Checks root via `AuthorizeViewRoot`. Returns `false` for `errNotFound` or `filesystem.ErrForbidden`, and raises on other errors. |
| `require` | `require(module) -> value` | Loads `.lua` modules from the VNode tree (max 64 KiB, `maxLuaModuleBytes`), rejects `\x1bLua` bytecode, caches per render by raw `modname`, detects cycles by both `modname` and `target.ID`, and turns `nil` returns into `true`. |

`require(modname)` candidate search order:
- Starts with `"/"`: `[modname]` plus `modname + ".lua"` if missing `.lua`.
- Ends with `".lua"`: `["/" + modname]`.
- Otherwise: `["/" + dotsToSlashes + ".lua"]`, plus `["/" + modname + ".lua"]` if `modname` contained dots, plus `["/" + modname]`.

### Template Patches (`template.go`)

- Registers both `patchTextTemplate` (`text/template`) and `patchHTMLTemplate` (`html/template`).
- Resolves `{{ template "/path/or/id" . }}` references recursively up to depth 32 (`maxTemplateDepth`).
- Skips names already defined on the template (`tmpl.Lookup(name) != nil`) or already visited; inline-only templates never touch the DB pool.
- Positive integer names without `"/"` load by node ID; all other names load as slash paths. Rejects directories, checks `AuthorizeView`, and caps template size at 4 MiB (`maxReadBytes`).

### Tooltip Patch (`install.go`)

Appends a short reference documenting `fs.read`, `fs.list`, `fs.stat`, `fs.exists`, `require`, and `{{ template "/path/or/id" . }}` to `lariv.documents`'s Lua tooltip (separated by `\n\n` when existing text is non-empty).

### Exported Go API (`plugins/documents_filesystem/lib`)

- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase` (`Begin`, `End`).
- **Setup**: `Install(app *core.App) error`.

## Examples

The snippet below has a verified, runnable counterpart in [lib/example_test.go](./lib/example_test.go).

```go
app := &core.App{}
_ = (documents.ProvidePhase{}).Begin(app)
_ = docsfs.Install(app)

out, err := documents.RenderDocumentHTML(context.Background(), app, documents.Document{
	LuaScript: `return {
		has_fs = type(fs) == "table",
		has_require = type(require) == "function",
	}`,
	Content: `{{define "badge"}}fs={{.has_fs}} require={{.has_require}}{{end}}{{template "badge" .}}`,
}, `{{.Content}}`)
if err != nil {
	fmt.Println("error:", err)
	return
}
tooltip := documents.BuildLuaTooltip(context.Background(), app)
fmt.Println("rendered:", strings.TrimSpace(out))
fmt.Println("tooltip:", strings.Contains(tooltip, "fs.read(path_or_id)"))
```

Output:

```text
rendered: <p>fs=true require=true</p>
tooltip: true
```

## Key Design Decisions

- **Read-only sandbox with hard caps**: Exposes no write operations, blocks precompiled Lua bytecode (`\x1bLua`), limits Lua modules to 64 KiB, limits `fs.read` and templates to 4 MiB, and limits template nesting to 32.
- **Lazy DB lookup**: `Install` only attaches patch callbacks. Inline-only templates and Lua scripts that never call `fs.*` or `require` run without a Postgres pool.
- **Path vs. ID permission checks**: `resolvePath` walks `filesystem.Ancestors` and enforces `AuthorizeOpen` on every ancestor. Direct numeric node ID lookups in `resolveTarget` and `readTemplateVNode` skip ancestor `AuthorizeOpen` checks, though `AuthorizeView` (and `AuthorizeOpen` for `fs.list`) is still enforced on the target node.
- **Tooltip vs. runtime root support**: The tooltip text writes `fs.stat(path_or_id)` and `fs.exists(path_or_id)` without `?`, though both handlers accept omitted/`nil`/`0`/`""`/`"/"` as root (`allowRoot = true`).
- **Template AST walk scope**: `collectTemplateRefs` descends into `ListNode`, `IfNode`, `RangeNode`, and `WithNode` to find `TemplateNode` references; it does not recurse into `DefineNode` bodies or `BlockNode`.
- **Non-destructive `End`**: `RegisterPhase.End` is a no-op.
