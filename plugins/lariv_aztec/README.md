# `lariv.aztec`

`lariv.aztec` (`v0.0.1`, fingerprint `a1c4e829-6d13-4f92-b571-2e9a4c6d8f01`) embeds `bwip-js` and registers the `<lariv-aztec>` custom element in `lariv.web_components` for client-side Aztec 2D barcode SVG rendering.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    WC["lariv.web_components<br/>(provide + register_route)"] --> REG["lariv.aztec.register<br/>(RegisterPhase.Begin)"]
    HS["lariv.http_server<br/>(provide_routes + provide_html_frags)"] --> REG
    REG --> OUT["web_components['lariv-aztec']"]
```

- **Plugin dependencies**: `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`).
- **Phase dependencies**: `lariv.aztec.register` (`3f7a9c12-4b81-4e6d-9a2e-7c5d1f8a3b4c`) runs in `Register` after `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, and `httpserverlib.ProvideHTMLFragsPhaseMeta`.

## Bus Keys

| Key Path | Type | Stage | Description |
| --- | --- | --- | --- |
| `("web_components")` | `*map[string]webcomponents.Component` | Register (write) | Adds the `"lariv-aztec"` component entry via `webcomponents.Register`. |

## Surface Area

### Go API (`lib`)

- `Tag = "lariv-aztec"` — custom element tag name.
- `ComponentSource() string` — returns the bundled `bwip-js-min.js` UMD wrapper concatenated with `lariv-aztec.js`.
- `RegisterPhase` (`RegisterPhaseMeta`) — registers the component in `Begin`; `End` is a no-op.
- `GetPlugin() core.Plugin` — plugin definition (re-exported by [main.go](./main.go)).

### Custom Element (`<lariv-aztec>`)

- **Observed attribute**: `value` (renders inline SVG on connect and on change while connected; empty value clears the shadow root).
- **Static API**: `LarivAztec.toSvg(text, opts)` returns the Aztec SVG string, or `""` when `text` is falsy. Passing `{ binary: true }` sets `binarytext: true` for `bwipjs.toSVG`.
- **Defaults**: `bcid: "azteccode"`, `scale: 3`, `eclevel: 23`, `includetext: false`.

## Examples

Verified in [example_test.go](./lib/example_test.go):

### Registering `<lariv-aztec>` on the bus

```go
app := &core.App{}
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

if err := (azteclib.RegisterPhase{}).Begin(app); err != nil {
	fmt.Println("error:", err)
	return
}
reg, err := webcomponents.FromApp(app)
if err != nil {
	fmt.Println("error:", err)
	return
}
comp := reg[azteclib.Tag]
fmt.Println("tag:", comp.Tag)
fmt.Println("has version:", comp.Version != "")
fmt.Println("defines element:", strings.Contains(comp.Source, `customElements.define("lariv-aztec"`))
// Output:
// tag: lariv-aztec
// has version: true
// defines element: true
```

### Inspecting the generated module source

```go
src := azteclib.ComponentSource()
fmt.Println("wraps bwipjs:", strings.HasPrefix(src, "const bwipjs ="))
fmt.Println("exposes toSvg:", strings.Contains(src, "static toSvg(text, opts)"))
fmt.Println("supports binary:", strings.Contains(src, "binarytext: true"))
// Output:
// wraps bwipjs: true
// exposes toSvg: true
// supports binary: true
```

## Key Design Decisions

- **UMD isolation via `new Function("self", ...)`**: `ComponentSource` embeds `bwip-js-min.js` with `strconv.Quote` and executes it against a fresh local object `m`, capturing `m.bwipjs` without polluting globals or failing under ES module strict mode (`this === undefined`).
- **Binary mode is static-API only**: `LarivAztec.toSvg(text, { binary: true })` enables `binarytext: true`, whereas the element's internal `#render()` calls `renderAztecSvg(val)` with default options.
- **Open Shadow DOM & idempotent registration**: The element attaches an open shadow root with `:host{display:inline-block;}svg{display:block;width:100%;height:100%;}` and guards `customElements.define` with `if (!customElements.get("lariv-aztec"))`.
- **Late registration & repinning**: `RegisterPhase.Begin` calls `webcomponents.Register` without calling `RepinVersions`; callers adding modules that import `./lariv-aztec.js` should repin versions after registration.
- **Declared route dependencies**: `RegisterPhase` declares dependencies on `lariv.http_server` and `RegisterWebComponentsRoutePhaseMeta` even though `Begin` only writes to `("web_components")`.
