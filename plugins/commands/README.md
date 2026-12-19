# `lariv.commands`

`lariv.commands` (v0.0.1, fingerprint `ca7b6fc1-8851-4afb-adb1-90b76a3ac672`) owns the shared Cobra CLI command registry on the `*core.App` bus and executes the root `lariv` command during the `Run` stage.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    C["lariv.config<br/>(ParseConfigPhase)"] --> R["RunCommandsPhase<br/>(root 'lariv' Execute)"]
    P["ProvideCommandsPhase<br/>(sets bus 'commands')"] --> R
    PG["lariv.pgdb (optional After)"] -.-> R
    M["lariv.migration (optional After)"] -.-> R
```

## Bus Keys

| Key Path | Type | Stage | Description |
| :--- | :--- | :--- | :--- |
| `("commands")` | `*map[string]*cobra.Command` | Provide (write), Run (read), End (delete) | Subcommands keyed by `cmd.Name()`. |

## Surface Area

- `Register(app *core.App, cmd *cobra.Command) error`: registers a Cobra subcommand under `cmd.Name()`.
- `ProvideCommandsPhase` (`ProvideCommandsPhaseMeta`): allocates and deletes `("commands")`.
- `RunCommandsPhase` (`RunCommandsPhaseMeta`): builds the root `lariv` command, attaches all registered subcommands, and calls `root.Execute()`.

## Examples

Verified in [example_test.go](./lib/example_test.go):

```go
app := &core.App{}
provide := commandslib.ProvideCommandsPhase{}
_ = provide.Begin(app)
defer provide.End(app)

err := commandslib.Register(app, &cobra.Command{Use: "serve", Short: "Start HTTP server"})
dupErr := commandslib.Register(app, &cobra.Command{Use: "serve"})
reg, _ := app.GetItem[*map[string]*cobra.Command]("commands")

fmt.Println("first:", err)
fmt.Println("duplicate:", dupErr)
fmt.Println("registered:", (*reg)["serve"].Short)
// Output:
// first: <nil>
// duplicate: command "serve" is already registered
// registered: Start HTTP server
```

## Key Design Decisions

- **Optional database ordering via `Phase.After`**: `RunCommandsPhase` lists `pgdb.InitialiseDatabaseConnectionMeta` and `migration.RunMigrationsPhaseMeta` in `After` rather than `Dependencies`, so database-free stacks (like `config` + `commands` + `http_server`) still run without error.
- **Strict registration validation**: `Register` rejects a `nil` command, an empty `cmd.Name()`, a missing `("commands")` registry, and duplicate command names.
- **LIFO cleanup**: `ProvideCommandsPhase.End` deletes `("commands")`; `RunCommandsPhase.End` is a no-op.
