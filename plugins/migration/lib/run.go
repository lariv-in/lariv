package lib

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// RunMigrationsPhase applies all pending plugin migrations and then executes
// registered post-migration AfterHooks in ascending key order.
type RunMigrationsPhase struct{}

// Begin pops ("migrations") and reads ("db", "pg"), runs each plugin's pending
// migrations in registration order, pops ("migration", "after"), and invokes
// each AfterHook in sorted key order.
func (RunMigrationsPhase) Begin(app *core.App) error {
	registry, ok := app.PopItem[*Registry]("migrations")
	if !ok {
		return errors.New("migrations entry from context was removed by some other plugins.")
	}

	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok {
		return errors.New("pg database pool not found; is lariv.pgdb installed?")
	}

	ctx := context.Background()
	// Registry is ordered by plugin registration, so plugins migrate in install order.
	for _, pm := range *registry {
		if err := runPluginMigrations(ctx, pool, pm.Plugin, pm.Migrations); err != nil {
			return err
		}
	}

	afterHooks, err := AfterHooks(app)
	if err != nil {
		return err
	}
	app.PopItem[*map[string]any](BusNamespace, AfterHooksKey)
	for _, hook := range afterHooks {
		if err := hook(ctx, pool); err != nil {
			return err
		}
	}

	return nil
}

// End is a no-op; RunMigrationsPhase.Begin consumes the registry and hook map.
func (RunMigrationsPhase) End(app *core.App) error {
	return nil
}

func runPluginMigrations(ctx context.Context, pool *pgxpool.Pool, plugin string, migrationList []Migration) error {
	schemaIdent := pgx.Identifier{plugin}.Sanitize()

	if _, err := pool.Exec(ctx, fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", schemaIdent)); err != nil {
		return fmt.Errorf("create schema %s: %w", plugin, err)
	}

	createTracking := fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %s.schema_migrations (
	version    bigint PRIMARY KEY,
	name       text        NOT NULL,
	applied_at timestamptz NOT NULL DEFAULT now()
)`, schemaIdent)
	if _, err := pool.Exec(ctx, createTracking); err != nil {
		return fmt.Errorf("create schema_migrations in %s: %w", plugin, err)
	}

	sorted := slices.Clone(migrationList)
	slices.SortFunc(sorted, func(a, b Migration) int {
		return a.Version - b.Version
	})

	seenVersions := make(map[int]struct{}, len(sorted))
	for _, m := range sorted {
		if _, dup := seenVersions[m.Version]; dup {
			return fmt.Errorf("plugin %s: duplicate migration version %d", plugin, m.Version)
		}
		seenVersions[m.Version] = struct{}{}
		if m.Up == nil {
			return fmt.Errorf("plugin %s: migration version %d (%s) has nil Up", plugin, m.Version, m.Name)
		}
	}

	rows, err := pool.Query(ctx, fmt.Sprintf("SELECT version FROM %s.schema_migrations", schemaIdent))
	if err != nil {
		return fmt.Errorf("load applied migrations for %s: %w", plugin, err)
	}
	defer rows.Close()

	applied := make(map[int64]struct{})
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			return fmt.Errorf("scan applied migration for %s: %w", plugin, err)
		}
		applied[version] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate applied migrations for %s: %w", plugin, err)
	}

	for _, m := range sorted {
		if _, ok := applied[int64(m.Version)]; ok {
			continue
		}
		if err := applyMigration(ctx, pool, schemaIdent, plugin, m); err != nil {
			return err
		}
	}

	return nil
}

func applyMigration(ctx context.Context, pool *pgxpool.Pool, schemaIdent, plugin string, m Migration) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("plugin %s version %d (%s): begin tx: %w", plugin, m.Version, m.Name, err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL search_path TO %s", schemaIdent)); err != nil {
		return fmt.Errorf("plugin %s version %d (%s): set search_path: %w", plugin, m.Version, m.Name, err)
	}

	if err := m.Up(ctx, tx); err != nil {
		return fmt.Errorf("plugin %s version %d (%s): up: %w", plugin, m.Version, m.Name, err)
	}

	if _, err := tx.Exec(ctx,
		"INSERT INTO schema_migrations (version, name) VALUES ($1, $2)",
		m.Version, m.Name,
	); err != nil {
		return fmt.Errorf("plugin %s version %d (%s): record migration: %w", plugin, m.Version, m.Name, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("plugin %s version %d (%s): commit: %w", plugin, m.Version, m.Name, err)
	}

	return nil
}
