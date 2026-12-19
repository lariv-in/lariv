# `lariv.script_env`

`lariv.script_env` (`v0.0.1`, fingerprint `78e58945-58c0-41e5-936b-2f3415654750`) maintains a concurrency-safe registry of named bindings exposed under the global `lariv` table and executes sandboxed Lua 5.1 scripts via `gopher-lua`.

It declares no plugin dependencies, consumes no bus keys, and runs everything inside its `Register` phase.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    P["lariv.script_env"] --> R["Register: lariv.script_env.register"]
    R --> I["Install(app)"]
    I --> B1["script_env.registry"]
    I --> B2["script_env.services.*"]
    C["Consumer plugins"] -->|"RegisterStatic / RegisterContextual"| B2
    C -->|"run(ctx, app, sessionID, src)"| S["Fresh Lua sandbox<br/>(base/table/string/math + lariv)"]
    S -->|"FromLua (JSON subset)"| OUT["Go return value"]
```

## Bus Keys

`lariv.script_env` reads no bus keys. All keys below are written in `Register` (`lariv.script_env.register`):

| Bus Key | Go Type | Stage | Purpose |
| --- | --- | --- | --- |
| `script_env.registry` | `*Registry` | Register (write) | Backing binding registry |
| `script_env.hitl` | `*HITLHub` | Register (write) | HITL binding registry, pending approval channels, and hooks |
| `script_env.services.register_static` | `RegisterStaticFunc` | Register (write) | Register a constant JSON-subset value |
| `script_env.services.register_contextual` | `RegisterContextualFunc` | Register (write) | Register a per-run factory returning a `Binding` |
| `script_env.services.register_hitl` | `RegisterHITLFunc` | Register (write) | Register a HITL-gated binding and immediately expose it on `script_env.registry` |
| `script_env.services.resolve_hitl` | `ResolveHITLFunc` | Register (write) | Deliver an approve/deny decision to a pending HITL request |
| `script_env.services.set_hitl_hooks` | `SetHITLHooksFunc` | Register (write) | Install host callbacks for user extraction, persistence, and event delivery |
| `script_env.services.run` | `RunFunc` | Register (write) | Run a Lua script with `DefaultLimits` |
| `script_env.services.binding_docs` | `func() []string` | Register (write) | Return non-empty binding doc strings in registration order |
| `script_env.services.names` | `func() []string` | Register (write) | Return all registered binding names in registration order |
| `script_env.services.stdlib_names` | `func() []string` | Register (write) | Return the allowlisted Lua global names (including `lariv`) |

## Surface Area

### Exported Types & Helpers (`plugins/script_env/lib`)

- **Registry & bindings**: `NewRegistry`, `Registry` (`RegisterStatic`, `RegisterContextual`, `AllNames`, `Lookup`, `BindingDocs`, `Resolve`), `Kind` (`KindStatic`, `KindFunction`), `Ctx`, `NativeFn`, `Binding`, `Value`, `Func`, `Factory`, `Info`, `Static`, `Function`, `Resolved`.
- **HITL approval hub**: `NewHITLHub`, `HITLHub` (`SetHooks`, `Register`, `List`, `RequestApproval`, `ResolveApproval`), `HITLBinding`, `HITLDecision`, `HITLEvent`, `HITLRequest`, `HITLHooks`, `GetHITLHub`, `RegisterHITL`, `ListHITLBindings`.
- **Bus function aliases**: `RegisterStaticFunc`, `RegisterContextualFunc`, `RegisterHITLFunc`, `ResolveHITLFunc`, `SetHITLHooksFunc`, `RunFunc` (type aliases so `core.App.GetItem[T]` matches across plugins).
- **Execution & limits**: `Install`, `Run`, `Limits`, `DefaultLimits` (`MaxSourceBytes: 64 KiB`, `MaxInstructions: 10_000_000`, `MaxResultBytes: 4 MiB`), `StdlibNames`.
- **Conversion**: `Normalize`, `ToLua`, `FromLua`.
- **Lifecycle**: `GetPlugin`, `RegisterPhaseMeta`, `RegisterPhase`.

### Lua Sandbox Environment

- **Allowed globals**: `_G`, `_VERSION`, `assert`, `error`, `ipairs`, `next`, `pairs`, `pcall`, `select`, `tonumber`, `tostring`, `type`, `unpack`, `xpcall`, `string`, `table`, `math`, `lariv`.
- **Built-in `lariv` helpers**: `lariv.json_encode(v)` and `lariv.json_decode(s)`, both bounded by `Limits.MaxResultBytes`.
- **Hardening**:
  - `os`, `io`, `require`, `package`, `load`, `loadfile`, `dofile`, `debug`, `print`, `collectgarbage`, `setmetatable`, `rawset`, `getmetatable`, `loadstring`, `bit32`, and `string.dump` are removed.
  - Precompiled Lua bytecode (`\x1bLua` prefix) and sources exceeding `MaxSourceBytes` are rejected.
  - `string.rep` is replaced with a bounded implementation capped at `MaxResultBytes`.
  - `pcall` and `xpcall` are wrapped so scripts cannot swallow instruction-limit or context cancellation errors.

## Examples

Focused snippets below have verified, runnable counterparts in [lib/example_test.go](./lib/example_test.go).

### 1. Installing and using the bus services

```go
app := &core.App{}
_ = scriptenv.Install(app)

regStatic, _ := app.GetItem[scriptenv.RegisterStaticFunc]("script_env", "services", "register_static")
regCtx, _ := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
runFn, _ := app.GetItem[scriptenv.RunFunc]("script_env", "services", "run")

_ = regStatic("tax_rate", "tax_rate: float", 0.18)
regCtx("total", "total(subtotal) -> float", func(ctx scriptenv.Ctx) scriptenv.Binding {
	return scriptenv.Func(func(_ scriptenv.Ctx, args ...any) (any, error) {
		sub := args[0].(int64)
		return float64(sub) * 1.18, nil
	})
})

out, err := runFn(context.Background(), app, nil, `return { tax = lariv.tax_rate, total = lariv.total(100) }`)
m := out.(map[string]any)
fmt.Println(m["tax"], m["total"], err)
```

Output:

```text
0.18 118 <nil>
```

### 2. Direct `Registry` with contextual session binding

```go
reg := scriptenv.NewRegistry()
_ = reg.RegisterStatic("site", "site: {name: string}", map[string]any{"name": "Lariv"})
reg.RegisterContextual("session", "session() -> int|nil", func(c scriptenv.Ctx) scriptenv.Binding {
	return scriptenv.Func(func(_ scriptenv.Ctx, _ ...any) (any, error) {
		if c.SessionID == nil {
			return nil, nil
		}
		return *c.SessionID, nil
	})
})

sid := int64(42)
ctx := scriptenv.Ctx{Context: context.Background(), App: &core.App{}, SessionID: &sid}
out, _ := scriptenv.Run(ctx, reg, `return lariv.site.name .. "#" .. lariv.session()`, scriptenv.DefaultLimits)
fmt.Println("out:", out)
fmt.Println("names:", reg.AllNames())
```

Output:

```text
out: Lariv#42
names: [site session]
```

### 3. Normalizing Go values to the JSON subset

```go
out, err := scriptenv.Normalize(map[string]any{
	"count": uint64(7),
	"tags":  []string(nil),
})
m := out.(map[string]any)
fmt.Printf("count=%T(%v) tags=%v err=%v\n", m["count"], m["count"], m["tags"], err)
```

Output:

```text
count=int64(7) tags=[] err=<nil>
```

### 4. Instruction limits and bytecode rejection

```go
reg := scriptenv.NewRegistry()
ctx := scriptenv.Ctx{Context: context.Background(), App: &core.App{}}

lim := scriptenv.DefaultLimits
lim.MaxInstructions = 10_000
_, err := scriptenv.Run(ctx, reg, `while true do pcall(function() while true do end end) end`, lim)
fmt.Println("loop:", err)

_, err = scriptenv.Run(ctx, reg, "\x1bLua\x52\x00", scriptenv.DefaultLimits)
fmt.Println("bytecode:", err)
```

Output:

```text
loop: script:1: instruction limit exceeded
stack traceback:
	[G]: in function 'pcall'
	script:1: in main chunk
	[G]: ?
bytecode: precompiled chunks are not allowed
```

## Key Design Decisions

- **No `Provide` or `Run` phase**: The plugin holds no external resources, so `Install` runs directly in `Register` with a no-op `End`.
- **HITL ownership without plugin dependencies**: `HITLHub` owns binding registration, immediate bridging into `Registry`, and pending approval channels. Host apps (such as `lariv.llm_assistant`) plug in user ID extraction, audit persistence, and WebSocket event delivery via `HITLHooks` (`script_env.services.set_hitl_hooks`). `RequestApproval` fails immediately if `OnEvent` is unset (preventing deadlocks), fails closed if `OnCreate` returns an error, always emits `binding_name` on both `hitl_request` and `hitl_resolved`, and passes `context.Background()` to `OnStatus("expired")` on cancellation.
- **Function type aliases on the bus**: `RegisterStaticFunc`, `RegisterContextualFunc`, and `RunFunc` are aliases (`=`) so `core.App.GetItem[T]` matches identically from any plugin, even without named-type identity coupling.
- **Stable upsert ordering & lock-free factory calls**: `upsert` overwrites existing entries in place to preserve registration order, and `snapshot` copies the slice under `RLock` so contextual factories never run while holding the registry mutex.
- **Silent handling in contextual registration/resolution**: `RegisterContextual` ignores empty names or `nil` factories without error; `Resolve` skips a contextual value whose `Normalize` fails so one bad binding cannot break every script run.
- **JSON-subset conversion rules**:
  - `Normalize` converts `uint*` values `<= math.MaxInt64` to `int64` and larger ones to `float64`; `nil` slices become `[]any{}` and `nil` pointers/interfaces become `nil`.
  - `FromLua` converts dense 1-indexed integer-keyed tables and empty tables `{}` to `[]any`; sparse or mixed tables become `map[string]any`. Nesting deeper than 64 levels is rejected (catching cyclic tables).
- **`Lookup` kind rule**: `Registry.Lookup` reports `KindFunction` for every contextual binding (any entry with a non-nil factory), even if the factory returns `Value(...)` at `Resolve` time.
