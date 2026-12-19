# `lariv.migration`

`lariv.migration` (v0.0.1, fingerprint `4cbeb23e-f98f-4e8c-9452-d5fdb8062881`) collects versioned PostgreSQL migrations per plugin, runs them inside isolated plugin schemas, and executes post-migration `AfterHook` callbacks in deterministic key order.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    PG["lariv.pgdb<br/>(InitialiseDatabaseConnectionMeta)"] --> R["RunMigrationsPhase"]
    P["ProvideMigrationPhase<br/>('migrations' + 'migration.after')"] --> REG["Plugins append migrations<br/>& register AfterHooks"]
    REG --> R
    R --> S["Per-plugin schema +<br/>schema_migrations tx"]
    S --> H["Sorted AfterHooks"]
```

## Bus Keys

| Key Path | Type | Stage | Description |
| :--- | :--- | :--- | :--- |
| `("migrations")` | `*Registry` | Provide (write), Register (append), Run (pop) | Slice of `PluginMigrations` kept in plugin registration order. |
| `("migration", "after")` | `*map[string]any` | Provide (write), Register (write), Run (pop), End (delete `"migration"`) | Map of hook keys to `AfterHook` callbacks. |
| `("db", "pg")` | `*pgxpool.Pool` | Run (read) | PostgreSQL pool provided by `lariv.pgdb`. |

## Surface Area

- `Registry` & `(*Registry).Add(plugin string, m Migration)`: appends a migration under `plugin` while preserving first-seen plugin order.
- `Migration` (`Name`, `Version`, `Up`, `Down`) and `TxFunc`.
- `AfterHook`, `AddAfter(app *core.App, key string, fn AfterHook) error`, `AfterHooks(app *core.App) ([]AfterHook, error)`.
- Constants: `BusNamespace` (`"migration"`), `AfterHooksKey` (`"after"`).

## Examples

Verified in [example_test.go](./lib/example_test.go):

### Registering per-plugin migrations

```go
var reg migrationlib.Registry
reg.Add("contacts", migrationlib.Migration{
	Version: 1,
	Name:    "create_contacts",
	Up:      func(context.Context, pgx.Tx) error { return nil },
})
reg.Add("companies", migrationlib.Migration{
	Version: 1,
	Name:    "create_companies",
	Up:      func(context.Context, pgx.Tx) error { return nil },
})
reg.Add("contacts", migrationlib.Migration{
	Version: 2,
	Name:    "add_phone_index",
	Up:      func(context.Context, pgx.Tx) error { return nil },
})
// Output:
// contacts: 2 migrations
// companies: 1 migrations
```

### Post-migration hooks execute in sorted key order

```go
app := &core.App{}
provide := migrationlib.ProvideMigrationPhase{}
_ = provide.Begin(app)
defer provide.End(app)

_ = migrationlib.AddAfter(app, "zeta", func(context.Context, *pgxpool.Pool) error {
	fmt.Println("zeta")
	return nil
})
_ = migrationlib.AddAfter(app, "alpha", func(context.Context, *pgxpool.Pool) error {
	fmt.Println("alpha")
	return nil
})

hooks, _ := migrationlib.AfterHooks(app)
for _, h := range hooks {
	_ = h(context.Background(), nil)
}
// Output:
// alpha
// zeta
```

## Key Design Decisions

- **One schema per plugin**: `runPluginMigrations` creates schema `<plugin>` and `<plugin>.schema_migrations` (`version`, `name`, `applied_at`). Each unapplied migration runs inside a transaction with `SET LOCAL search_path TO <plugin>`.
- **Ordered plugin & version execution**: Plugins migrate in `Registry` registration order; within each plugin, migrations are cloned and sorted ascending by `Version`, rejecting duplicate versions and `nil` `Up` functions.
- **`Down` is not executed automatically**: `Migration.Down` is present on the struct, but `RunMigrationsPhase` only applies `Up`.
- **Single-use bus entries**: `RunMigrationsPhase.Begin` pops both `("migrations")` and `("migration", "after")`, and `ProvideMigrationPhase.End` deletes `("migration")`.
- **Key-sorted `AfterHook`s**: `AfterHooks` sorts registered keys lexicographically; re-registering an existing key overwrites the earlier hook.
