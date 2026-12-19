# `lariv.codemirror`

`lariv.codemirror` (`v0.0.1`, fingerprint `d6047760-0819-4294-b095-78bca2edfd61`) provides the CodeMirror 6 editor custom elements (`<lariv-input-code-textarea>` and `<lariv-codemirror-singleline>`) and dynamically loaded language modules under `lariv.web_components`.

## Lifecycle & Dependencies

Plugin dependency: `lariv.web_components` (`d9e07f18-cbd7-4018-88a7-45b66b7ff49c`).

```mermaid
flowchart LR
    subgraph Build["Build time (go generate)"]
        direction LR
        P["web/packages.json + pkg.lock"] --> B1["bundle (inline CodeMirror)"]
        P --> B2["bundle -shared"]
        S1["web/src/code-textarea.js"] --> B1
        S2["web/src/singleline.js + languages/*.js"] --> B2
        B1 --> J1["lib/js/lariv-input-code-textarea.js"]
        B2 --> J2["lib/js/lariv-codemirror-singleline.js + lib/languages/*.js"]
    end

    subgraph Provide["Provide phase"]
        direction LR
        PC["lariv.codemirror.provide"] --> SEED["codemirror.languages (9 defaults)"]
        PC --> REG["RegisterComponents (2 elements)"]
        EXT["Other plugins' Provide"] -.->|"app.SetItem(src, 'codemirror', 'languages', name)"| SEED
    end

    subgraph Register["Register phase"]
        direction LR
        PC --> RC["lariv.codemirror.register"]
        WC["web_components provide"] --> RC
        SEED --> RC
        RC --> LANG["RegisterCodeLanguage (lariv-code-language-*)"]
        LANG --> PIN["webcomponents.RepinVersions(app)"]
    end
```

- `lariv.codemirror.provide` (`50eaa4cc-82e7-4d5e-a848-7e2a2bafe00b`): seeds `codemirror.languages`, registers the embedded editor elements (`lariv-input-code-textarea`, `lariv-codemirror-singleline`), and writes the 9 default languages. `End` deletes `"codemirror"` (`BusNamespace`) from `*core.App`.
- `lariv.codemirror.register` (`17d8ee7f-4b7f-4029-8181-ce63e26b6634`): depends on `ProvideCodemirrorPhaseMeta` and `webcomponentslib.ProvideWebComponentsPhaseMeta`; registers every entry on `codemirror.languages` as `lariv-code-language-<name>` (sorted by name) and calls `webcomponents.RepinVersions(app)`.

## Bus Keys

| Key path on `*core.App` | Go type | R/W | Stage / Notes |
| --- | --- | --- | --- |
| `codemirror.languages` | `*map[string]any` | R/W | Seeded in `ProvideCodemirrorPhase.Begin` (values must be `string` JS module source); extensible by other plugins during `Provide`; read in `RegisterCodemirrorPhase.Begin`; deleted with `codemirror` in `ProvideCodemirrorPhase.End` |
| `web_components` | `*map[string]webcomponents.Component` | R/W | Receives `lariv-input-code-textarea` and `lariv-codemirror-singleline` in `Provide`, and `lariv-code-language-<name>` in `Register`, followed by `webcomponents.RepinVersions` |

## Surface Area

### Custom Elements & Default Languages

- **Editor elements** (`lib/js/`, registered in `Provide`):
  - `lariv-input-code-textarea`: inlines CodeMirror 6 and exports `registerCodeLanguage`, `findCodeLanguage`, `loadCodeLanguage`, `StreamLanguage`, `classHighlighter`, `EditorState`, `HighlightStyle`. Reads language module URL templates from `script[data-lariv-routes]`.
  - `lariv-codemirror-singleline`: single-line editor element built with `-shared`, importing CodeMirror from `./lariv-input-code-textarea.js`; dispatches `lariv-codemirror-singleline-submit`.
- **Default language modules** (`lib/languages/`, seeded in `Provide` and registered in `Register` as `lariv-code-language-<name>`):
  - `css`, `html`, `js`, `json`, `lua`, `lucene`, `markdown`, `svg`, `typst`.

### Contributing Custom Languages

Plugins that depend on `lariv.codemirror` can add a language module during their `Provide` phase:

```go
app.SetItem(jsModuleSource, codemirror.BusNamespace, codemirror.LanguagesKey, "python")
```

Language names must match `^[a-z][a-z0-9-]*$`. The module must import and call `registerCodeLanguage(name, factory)` from `./lariv-input-code-textarea.js`.

### Exported Go API

- `GetPlugin`, `ProvideCodemirrorPhaseMeta`, `RegisterCodemirrorPhaseMeta`, `ProvideCodemirrorPhase`, `RegisterCodemirrorPhase`
- `BusNamespace` (`"codemirror"`), `LanguagesKey` (`"languages"`)
- `RegisterComponents(app)`
- `DefaultLanguages()`, `SeedDefaultLanguages(app)`, `RegisterLanguages(app)`
- `RegisterCodeLanguage(app, name, source)`

### Asset Pipeline (`go generate`)

[lib/generate.go](./lib/generate.go) runs `plugins/web_components/cmd/bundle` twice against `web/packages.json` (CodeMirror 6, Lezer, `codemirror-lang-typst` `0.6.0`):

1. Without `-shared`: bundles `web/src/code-textarea.js` -> `lib/js/lariv-input-code-textarea.js` (inlines CodeMirror so there is a single runtime instance).
2. With `-shared`: bundles `web/src/singleline.js` -> `lib/js/lariv-codemirror-singleline.js` and all 9 `web/src/languages/*.js` -> `lib/languages/*.js`, externalizing `@codemirror/*` and `@lezer/*` to `./lariv-input-code-textarea.js`.

## Examples

Verified, runnable counterparts live in [lib/example_test.go](./lib/example_test.go).

### 1. Listing embedded default languages

```go
langs, _ := codemirror.DefaultLanguages()
names := make([]string, 0, len(langs))
for name := range langs {
	names = append(names, name)
}
sort.Strings(names)
fmt.Println(names)
```

Output:

```text
[css html js json lua lucene markdown svg typst]
```

### 2. Contributing and registering a custom language

```go
app := &core.App{}
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

_ = (codemirror.ProvideCodemirrorPhase{}).Begin(app)
app.SetItem(
	`import { registerCodeLanguage } from "./lariv-input-code-textarea.js"; registerCodeLanguage("python", () => []);`,
	codemirror.BusNamespace, codemirror.LanguagesKey, "python",
)
_ = (codemirror.RegisterCodemirrorPhase{}).Begin(app)

reg, _ := webcomponents.FromApp(app)
fmt.Println("textarea:", reg["lariv-input-code-textarea"].Version != "")
fmt.Println("singleline:", reg["lariv-codemirror-singleline"].Version != "")
fmt.Println("python:", reg["lariv-code-language-python"].Version != "")
fmt.Println("typst:", reg["lariv-code-language-typst"].Version != "")
```

Output:

```text
textarea: true
singleline: true
python: true
typst: true
```

### 3. Language name validation

```go
app := &core.App{}
app.SetItem(&map[string]webcomponents.Component{}, "web_components")

src := `import { registerCodeLanguage } from "./lariv-input-code-textarea.js"; registerCodeLanguage("sql", () => []);`
fmt.Println("valid slug:", codemirror.RegisterCodeLanguage(app, "sql", src) == nil)
fmt.Println("uppercase rejected:", codemirror.RegisterCodeLanguage(app, "SQL", src) != nil)
fmt.Println("underscore rejected:", codemirror.RegisterCodeLanguage(app, "my_sql", src) != nil)
```

Output:

```text
valid slug: true
uppercase rejected: true
underscore rejected: true
```

## Key Design Decisions

- **Single shared CodeMirror instance via `-shared`**: `lariv-input-code-textarea.js` inlines CodeMirror and Lezer while `lariv-codemirror-singleline.js` and every language module externalize those imports to `./lariv-input-code-textarea.js`. `web_components.Handler` rewrites that relative import to `?v=<textarea.Version>` so browsers never evaluate a second copy of `@codemirror/state` or `@lezer/*`.
- **Two-phase collection across plugins**: Default languages and editor elements are registered in `Provide`; language modules are converted into served components in `Register`, after every plugin's `Provide` phase has had a chance to write to `codemirror.languages`.
- **`RepinVersions` at the end of `RegisterLanguages`**: Ensures every language module and `lariv-codemirror-singleline` hash the rewritten `?v=` import URL of `lariv-input-code-textarea`.
- **Strict slug & type validation**: `RegisterCodeLanguage` rejects names not matching `^[a-z][a-z0-9-]*$` (URL safety and parity with `web/src/code/registry.js`). `RegisterLanguages` sorts keys for deterministic behavior and errors if any bus entry is not a `string`.
- **Bus cleanup on teardown**: `ProvideCodemirrorPhase.End` deletes the `"codemirror"` namespace from `*core.App`.
