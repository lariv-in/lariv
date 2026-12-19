# `lariv.config`

`lariv.config` (v0.0.1, fingerprint `8f8349e5-1d0e-4265-86b9-1ae4db49919d`) provides the shared `config` registry on the `*core.App` bus and decodes TOML sections from `config.toml` into registered plugin configuration structs.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    P["ProvideConfigPhase<br/>(sets bus 'config')"] --> R["Other plugins register<br/>config pointers in Register"]
    R --> X["ParseConfigPhase<br/>(decodes config.toml + Validate)"]
```

No plugin dependencies.

## Bus Keys

| Key Path | Type | Stage | Description |
| :--- | :--- | :--- | :--- |
| `("config")` | `*map[string]any` | Provide (write), Run (read), End (delete) | Maps TOML section names to pointers to plugin config structs. |

## Surface Area

- `Validator` interface (`Validate() error`): optionally implemented by registered config structs to run validation immediately after TOML decoding.
- `ProvideConfigPhase` (`ProvideConfigPhaseMeta`): allocates and tears down the `("config")` map.
- `ParseConfigPhase` (`ParseConfigPhaseMeta`): decodes `config.toml` and invokes `Validator.Validate()`.

## Examples

### Registering a config struct on the bus

Verified in [example_test.go](./lib/example_test.go):

```go
app := &core.App{}
phase := configlib.ProvideConfigPhase{}
_ = phase.Begin(app)

cfg := &sampleConfig{Addr: ":8080"}
app.SetItem(cfg, "config", "http")

got, ok := app.GetItem[*sampleConfig]("config", "http")
fmt.Println(ok, got.Addr)

_ = phase.End(app)
_, ok = app.GetItem[*map[string]any]("config")
fmt.Println("after end:", ok)
// Output:
// true :8080
// after end: false
```

### Matching `config.toml` section

```toml
[http]
addr = ":8080"
```

## Key Design Decisions

- **Deferred decoding via `toml.Primitive`**: `config.toml` is decoded into `map[string]toml.Primitive` once, then each registered section is decoded directly into the plugin's own pointer via `meta.PrimitiveDecode`, so plugins keep full control over struct types and defaults.
- **Hardcoded path**: `ParseConfigPhase.Begin` always reads `"config.toml"` from the process working directory.
- **Undefined keys are not yet rejected**: Unknown TOML keys are currently ignored (noted by `TODO` in `lib/run.go`).
- **Missing section behavior**: If a registered key is absent from `config.toml`, `meta.PrimitiveDecode` receives a zero `toml.Primitive` and leaves existing defaults intact before `Validate()` runs.
- **LIFO cleanup**: `ProvideConfigPhase.End` deletes `("config")` from the bus; `ParseConfigPhase.End` is a no-op.
