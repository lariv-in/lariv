# `lariv.net_rpc`

`lariv.net_rpc` (v0.0.1, fingerprint `faf3d80d-aacd-476f-a7fb-fba8b870069a`) links Go's standard `net/rpc` package into the dynamic plugin runtime after `lariv.html_template` initializes the shared template keyword map.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    H["lariv.html_template"] --> N["lariv.net_rpc<br/>(blank import _ 'net/rpc')"]
```

No phases (`Provide`, `Register`, or `Run`).

## Bus Keys

None.

## Examples

Verified in [example_test.go](./lib/example_test.go):

```go
p := netrpclib.GetPlugin()
fmt.Println(p.Name, p.Dependencies[0].Name, len(p.Provide)+len(p.Register)+len(p.Run))
// Output:
// lariv.net_rpc lariv.html_template 0
```

## Key Design Decisions

- **Side-effect-only plugin**: Blank-imports `net/rpc` once so downstream plugins (e.g. `filesystem`, `llm_assistant`) can share the initialized package without triggering duplicate template parsing bugs.
- **Explicit dependency on `lariv.html_template`**: Declares `lariv.html_template` in `Plugin.Dependencies`; actual `init()` ordering at `plugin.Open` time is enforced by `core/cmd`'s `htmlTemplateFirst`.
