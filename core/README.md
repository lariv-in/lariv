# `core`

`core` is Lariv's plugin and phase execution runtime.

> Requires Go 1.27+ (generic methods on `App`).

## Lifecycle

```mermaid
flowchart LR
    A["ValidatePluginFingerprints"] --> B["TopoSortPlugins"]
    B --> C["ValidatePlugins"]
    C --> D["FlattenPhases<br/>(Provide → Register → Run + TopoSortPhases)"]
    D --> E["ValidatePhaseFingerprints"]
    E --> F["ValidatePhases"]
    F --> G["Begin(app) + defer End(app)"]
```

## Examples

### 1. Sample `main.go` loading plugins from `plugins/`

`config`, `commands`, and `http_server` form a self-contained stack with no database required (`commands` declares `pgdb` and `migration` in `After`, so they are skipped when absent):

```go
package main

import (
	"log"

	"github.com/lariv-in/lariv/core"
	commandslib "github.com/lariv-in/lariv/plugins/commands/lib"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func main() {
	// Order passed to core.Run does not matter: plugins and phases are
	// topologically sorted using Plugin.Dependencies, Phase.Dependencies,
	// and Phase.After.
	err := core.Run(
		httpserverlib.GetPlugin(), // depends on config + commands
		commandslib.GetPlugin(),   // depends on config; optional After pgdb/migration
		configlib.GetPlugin(),     // no dependencies
	)
	if err != nil {
		log.Fatal(err)
	}
}
```

### 2. Two plugins with `Dependencies`, `After`, and LIFO teardown

Focused snippets below have verified, runnable counterparts in [example_test.go](./example_test.go).

`appPlugin` depends on `configPlugin` (plugin-level) and `provideConfigMeta` (phase-level). `After` references a phase that isn't installed, so it's ignored. Even though `core.Run` receives them in reverse order, `Begin` runs in dependency order and `End` unwinds in reverse:

```go
configPlugin := core.Plugin{
	PluginMeta: configMeta,
	Provide: []core.Phase{{
		PhaseMeta: provideConfigMeta,
		PhaseInterface: printPhase{
			name: "config.provide",
			run: func(app *core.App) error {
				app.SetItem(":8080", "config", "addr")
				return nil
			},
		},
	}},
}

appPlugin := core.Plugin{
	PluginMeta:   appMeta,
	Dependencies: []core.PluginMeta{configMeta},
	Run: []core.Phase{{
		PhaseMeta:    appRunMeta,
		Dependencies: []core.PhaseMeta{provideConfigMeta},
		After:        []core.PhaseMeta{optionalMigrationsMeta}, // not installed: ignored
		PhaseInterface: printPhase{
			name: "app.run",
			run: func(app *core.App) error {
				addr, _ := app.GetItem[string]("config", "addr")
				fmt.Println("serving on", addr)
				return nil
			},
		},
	}},
}

_ = core.Run(appPlugin, configPlugin)
```

Output:

```text
begin: config.provide
begin: app.run
serving on :8080
end: app.run
end: config.provide
```

### 3. Reading, writing, and popping from the `App` bus

```go
app := &core.App{}
app.SetItem(":8080", "config", "addr")

addr, ok := app.GetItem[string]("config", "addr")     // ":8080", true
val, err := app.Getter[string]("config", "addr")(app) // ":8080", nil

_, ok = app.PopItem[string]("missing", "nested")      // false (does not mutate app)
popped, ok := app.PopItem[string]("config", "addr")   // ":8080", true
_, ok = app.GetItem[string]("config", "addr")         // false
```

Intermediate keys must be `*map[string]any`. `SetItem` creates/replaces non-map intermediates; `GetItem` and `PopItem` return `(zero, false)` without mutating `app`.

### 4. Observing phases with `PhaseHook`

```go
PhaseHooks: []core.PhaseHook{
	func(_ core.App, ev core.PhaseEvent) {
		fmt.Printf("%s %s/%s (%d/%d)\n",
			ev.Phase, ev.Stage, ev.Status, ev.PhasesCompleted, ev.TotalPhases)
	},
},
```

Output for a single-phase plugin:

```text
worker.run begin/running (0/1)
begin: worker.run
worker.run begin/completed (1/1)
worker.run end/running (1/1)
end: worker.run
worker.run end/completed (1/1)
```

### 5. Signaling readiness early with `CompleteRunningPhase`

Long-lived phases (like `http_server`'s serve loop) block inside `Begin`. Call `core.CompleteRunningPhase(app)` right after setup (e.g. after `net.Listen`) to emit `begin/completed` immediately. Repeated calls or calls outside `core.Run` are no-ops.

```go
func (p servePhase) Begin(app *core.App) error {
	// ... bind listener, run startup hooks ...
	core.CompleteRunningPhase(app) // emits begin/completed now
	core.CompleteRunningPhase(app) // safe no-op
	fmt.Println("accepting requests")
	return nil
}
```

Output:

```text
http.serve begin/running
begin: http.serve
http.serve begin/completed
accepting requests
http.serve end/running
end: http.serve
http.serve end/completed
```

### 6. Optional ordering with `Phase.After`

```go
// "a" installed: "b" runs after "a" even though "b" is listed first.
withA, _ := core.TopoSortPhases(
	core.Phase{PhaseMeta: bMeta, After: []core.PhaseMeta{aMeta}},
	core.Phase{PhaseMeta: aMeta},
) // order: a, b

// "a" missing: no error.
withoutA, err := core.TopoSortPhases(
	core.Phase{PhaseMeta: bMeta, After: []core.PhaseMeta{aMeta}},
) // order: b, err: <nil>
```

### 7. Running via `core/cmd`

Build each plugin as a Go `.so` exporting `func GetPlugin() core.Plugin`, place them directly in `plugins/` (no subdirectories), and run `core/cmd`.

## Key Design Decisions

- **`*App` and `*map[string]any`**: `map[string]any` lets plugins store arbitrary values on the bus; passing pointers avoids passing/returning a map per phase `Begin`/`End`, reducing GC pressure.
- **Two dependency layers**: `Plugin.Dependencies` declares a preliminary graph across all `Provide`/`Register`/`Run` phases; `Phase.Dependencies` and `Phase.After` handle granular ordering.
- **`ValidatePhaseFingerprints` skips `After` intentionally**: optional ordering targets may not be installed.
- **Stage flattening + min-heap sort**: `FlattenPhases` concatenates `Provide` → `Register` → `Run` before `TopoSortPhases`. Kahn's algorithm uses `ds.MinHeap` keyed by input index so ready phases keep stage and input order.
- **UUID v4 `Fingerprint` & `Url` as `string`**: Immutable identity matched across dependencies; `Url` is a `string` because `*url.URL` breaks Go struct equality and map keys.
- **`htmlTemplateFirst` in `core/cmd`**: `plugin.Open` runs `init` functions before dependency resolution, and `net/rpc.init` parses an `html/template`, so any plugin matching `html_template` is opened first.
- **`PhaseHook` snapshot**: `emitPhaseEvent` passes `app App` as a shallow copy of the root map header; underlying map storage and nested `*map[string]any` pointers remain shared.
