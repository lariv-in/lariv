# `lariv.jsondiff`

`lariv.jsondiff` (`v0.0.1`, fingerprint `04dd6b41-1caa-48c6-b259-00931fdf5c0b`) bundles `jsondiffpatch` and registers the `<lariv-json-diff>` custom element in `lariv.web_components` for client-side visual JSON diffs.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    subgraph Build["Build time (go generate)"]
        direction LR
        S["web/src/lariv-json-diff.js<br/>(+ jsondiffpatch)"] --> B["web_components/cmd/bundle"]
        B --> J["lib/js/lariv-json-diff.js"]
    end

    subgraph Runtime["Runtime (Provide)"]
        direction LR
        WC["lariv.web_components<br/>(plugin dependency)"] --> P["lariv.jsondiff.provide<br/>(ProvideJsonDiffPhase.Begin)"]
        J --> P
        P --> OUT["web_components['lariv-json-diff']"]
    end
```

- **Plugin dependencies**: `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`).
- **Phase dependencies**: `lariv.jsondiff.provide` (`1a38713e-d0e5-48d1-ac3e-3df1ac92ace0`) runs in `Provide` and declares no explicit `Phase.Dependencies` (it relies on the plugin dependency ordering to run after `web_components` seeds the registry).

## Bus Keys

| Key Path | Type | Stage | Description |
| --- | --- | --- | --- |
| `("web_components")` | `*map[string]webcomponents.Component` | Provide (write) | Adds `"lariv-json-diff"` (and any other embedded `lib/js/*.js`) via `webcomponents.Register`. |

## Surface Area

### Go API (`lib`)

- `Tag = "lariv-json-diff"` — custom element tag name.
- `RegisterComponents(app *core.App) error` — walks embedded `js/` and registers every `*.js` file using its filename stem as the tag.
- `ProvideJsonDiffPhase` (`ProvideJsonDiffPhaseMeta`) — calls `RegisterComponents` in `Begin`; `End` is a no-op.
- `GetPlugin() core.Plugin` — plugin definition (re-exported by [main.go](./main.go)).
- `go:generate` ([generate.go](./lib/generate.go)) — runs `web_components/cmd/bundle` to rebuild `lib/js/lariv-json-diff.js` from `web/src/lariv-json-diff.js`.

### Custom Element (`<lariv-json-diff>`)

- **Observed attributes**: `left`, `right` (JSON strings). If an attribute is absent, reads child `<script data-jsondiff-side="left|right">` text content, defaulting to `"null"`.
- **Shadow DOM**: open shadow root containing scoped styles and `<div part="host"></div>`.
- **Theming**: inherits `--lariv-base-content`, `--lariv-diff-added-bg`, `--lariv-diff-deleted-bg`, `--lariv-diff-moved-bg`, and `--lariv-diff-moved-fg`. Injects dark-mode defaults onto `document.head` once under `<style id="lariv-json-diff-theme">` for `[data-theme="dark"]`.

## Examples

Verified in [example_test.go](./lib/example_test.go):

### Registering `<lariv-json-diff>` and resolving its versioned script URL

```go
app := &core.App{}
app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
app.SetItem(&map[string]webcomponents.Component{}, "web_components")
if err := webcomponents.RegisterRoutes(app); err != nil {
	fmt.Println("error:", err)
	return
}
if err := (jsondifflib.ProvideJsonDiffPhase{}).Begin(app); err != nil {
	fmt.Println("error:", err)
	return
}
reg, err := webcomponents.FromApp(app)
if err != nil {
	fmt.Println("error:", err)
	return
}
comp := reg[jsondifflib.Tag]
scriptPath, err := webcomponents.ScriptPath(app, comp)
if err != nil {
	fmt.Println("error:", err)
	return
}
fmt.Println("tag:", comp.Tag)
fmt.Println("has version:", comp.Version != "")
fmt.Println("path prefix:", strings.HasPrefix(scriptPath, "/web-components/lariv-json-diff.js?v="))
// Output:
// tag: lariv-json-diff
// has version: true
// path prefix: true
```

## Key Design Decisions

- **Missing explicit phase dependency**: `ProvideJsonDiffPhase` declares `lariv.web_components` as a plugin dependency, but `Provide[0].Dependencies` is empty. Ensure `web_components` creates `("web_components")` before calling `ProvideJsonDiffPhase.Begin` directly.
- **Embed walk registration**: `RegisterComponents` walks `//go:embed js/*` and registers every `*.js` file by filename stem; duplicate tags fail with an error from `webcomponents.Register`.
- **Attribute or `<script>` input**: Falling back to child `script[data-jsondiff-side="left|right"]` nodes avoids attribute-escaping overhead for large JSON documents.
- **Invalid JSON fallback**: If `JSON.parse` throws on either side, the element renders `${leftRaw}\n${rightRaw}` via `textContent` (preventing HTML injection) instead of throwing.
- **Equal object rendering**: When `jsondiffpatch.diff(left, right)` returns `undefined` for non-null objects or arrays, the element substitutes `{}` so `showUnchanged(true, host)` still displays the unchanged structure.
- **Dark-mode CSS custom properties**: Dark-mode variables are injected once onto `document.head` (`#lariv-json-diff-theme`) so Shadow DOM hosts inherit them consistently across browsers when `[data-theme="dark"]` is set.
- **Bundler reuse**: `lib/generate.go` invokes `go run -C ../../web_components/cmd/bundle . -root ../../../lariv_jsondiff -entry web/src/lariv-json-diff.js=lib/js/lariv-json-diff.js` rather than maintaining a separate bundler.
