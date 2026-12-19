# `lariv.html_template`

`lariv.html_template` (v0.0.1, fingerprint `69594f49-91ea-45f2-8a28-a11051d81810`) keeps `text/template`'s internal keyword map linked and populated in the dynamic plugin runtime so later plugins (such as `net/rpc`) can parse `html/template` syntax without panicking.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    A["core/cmd opens *html_template*.so first"] --> B["init() parses '{{range .}}{{end}}'"]
    B --> C["Subsequent plugins (e.g. lariv.net_rpc) load safely"]
```

No phases (`Provide`, `Register`, or `Run`) and no plugin dependencies.

## Bus Keys

None.

## Examples

Verified in [example_test.go](./lib/example_test.go):

```go
p := htmltemplatelib.GetPlugin()
fmt.Println(p.Name, p.Version, len(p.Dependencies), len(p.Provide)+len(p.Register)+len(p.Run))
// Output:
// lariv.html_template v0.0.1 0 0
```

## Key Design Decisions

- **Real `Parse` call in `init()`**: A blank import of `html/template` is dead-code eliminated inside a Go plugin `.so`, leaving `text/template`'s keyword map uninitialized and causing `net/rpc`'s debug template (`{{range}}`) to panic.
- **Load order via `core/cmd`**: Because plugin `init()` functions run during `plugin.Open` (before `core.Run` sorts dependencies), `core/cmd`'s `htmlTemplateFirst` explicitly opens any `.so` matching `html_template` first.
- **Dependency marker**: Downstream plugins that use `html/template` or `net/rpc` still declare `lariv.html_template` in `Plugin.Dependencies` so the runtime dependency graph stays explicit.
