# `lariv.qrcodejs`

`lariv.qrcodejs` (`v0.0.1`, fingerprint `8b3f2c1a-7d4e-4b9a-9c2d-1e6f5a4b3c2d`) embeds `qrcodejs` and registers the `<lariv-qrcode>` custom element in `lariv.web_components` for client-side QR code SVG rendering.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    WC["lariv.web_components<br/>(provide + register_route)"] --> REG["lariv.qrcodejs.register<br/>(RegisterPhase.Begin)"]
    HS["lariv.http_server<br/>(provide_routes + provide_html_frags)"] --> REG
    REG --> OUT["web_components['lariv-qrcode']"]
```

- **Plugin dependencies**: `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`), `lariv.http_server` (`13d02b15-5b90-45f4-9530-8531cd408486`).
- **Phase dependencies**: `lariv.qrcodejs.register` (`8fda82c6-897f-45dd-baf4-8f3aac442f82`) runs in `Register` after `webcomponentslib.ProvideWebComponentsPhaseMeta`, `webcomponentslib.RegisterWebComponentsRoutePhaseMeta`, `httpserverlib.ProvideRoutesPhaseMeta`, and `httpserverlib.ProvideHTMLFragsPhaseMeta`.

## Bus Keys

| Key Path | Type | Stage | Description |
| --- | --- | --- | --- |
| `("web_components")` | `*map[string]webcomponents.Component` | Register (write) | Adds the `"lariv-qrcode"` component entry via `webcomponents.Register`. |

## Surface Area

### Go API (`lib`)

- `Tag = "lariv-qrcode"` — custom element tag name.
- `ComponentSource() string` — returns the bundled `qrcode.min.js` `new Function(...)` wrapper concatenated with `lariv-qrcode.js`.
- `RegisterPhase` (`RegisterPhaseMeta`) — registers the component in `Begin`; `End` is a no-op.
- `GetPlugin() core.Plugin` — plugin definition (re-exported by [main.go](./main.go)).

### Custom Element (`<lariv-qrcode>`)

- **Observed attribute**: `value` (renders inline SVG on connect and on change while connected; empty value clears the shadow root).
- **Static API**: `LarivQRCode.toSvg(text)` returns a standalone SVG string using a single crisp-edged `<path>`, or `""` when `text` is falsy or no model is built.
- **Defaults**: `width: 128`, `height: 128`, `correctLevel: QRCode.CorrectLevel.H`.

## Examples

Verified in [example_test.go](./lib/example_test.go):

### Registering `<lariv-qrcode>` on the bus

```go
app := &core.App{}
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

if err := (qrlib.RegisterPhase{}).Begin(app); err != nil {
	fmt.Println("error:", err)
	return
}
reg, err := webcomponents.FromApp(app)
if err != nil {
	fmt.Println("error:", err)
	return
}
comp := reg[qrlib.Tag]
fmt.Println("tag:", comp.Tag)
fmt.Println("has version:", comp.Version != "")
fmt.Println("defines element:", strings.Contains(comp.Source, `customElements.define("lariv-qrcode"`))
// Output:
// tag: lariv-qrcode
// has version: true
// defines element: true
```

### Inspecting the generated module source

```go
src := qrlib.ComponentSource()
fmt.Println("wraps QRCode:", strings.HasPrefix(src, "const QRCode ="))
fmt.Println("exposes toSvg:", strings.Contains(src, "static toSvg(text)"))
fmt.Println("uses level H:", strings.Contains(src, "QRCode.CorrectLevel.H"))
// Output:
// wraps QRCode: true
// exposes toSvg: true
// uses level H: true
```

## Key Design Decisions

- **Non-strict wrapper via `new Function(...)`**: `qrcode.min.js` relies on non-strict `this` in bare function calls; `ComponentSource` wraps it in `new Function` with `strconv.Quote` so it executes safely inside ES modules without `this === undefined` errors and returns the `QRCode` constructor locally.
- **Single-`<path>` vector SVG output**: `renderQrSvg` instantiates `QRCode` against a detached `div`, inspects the internal `qr._oQRCode` matrix (`getModuleCount()` / `isDark(r, c)`), and builds a single `<path>` with `shape-rendering="crispEdges"` on a `#ffffff` rect instead of retaining canvas or table elements.
- **Private library field coupling**: Reading `qr._oQRCode` ties the wrapper to the bundled `qrcode.min.js` internals.
- **Open Shadow DOM & idempotent registration**: The element attaches an open shadow root with `:host{display:inline-block;}svg{display:block;width:100%;height:100%;}` and guards `customElements.define` with `if (!customElements.get("lariv-qrcode"))`.
- **Late registration & repinning**: `RegisterPhase.Begin` calls `webcomponents.Register` without calling `RepinVersions`; callers adding modules that import `./lariv-qrcode.js` should repin versions after registration.
- **Declared route dependencies**: `RegisterPhase` declares dependencies on `lariv.http_server` and `RegisterWebComponentsRoutePhaseMeta` even though `Begin` only writes to `("web_components")`.
