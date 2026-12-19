package lib

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

const (
	// BusNamespace is the bus key namespace for migration hooks.
	BusNamespace = "migration"
	// AfterHooksKey is the bus collection key under BusNamespace for post-migration hooks.
	AfterHooksKey = "after"
)

// AfterHook runs after every plugin's migrations have been applied.
type AfterHook = func(context.Context, *pgxpool.Pool) error

// AddAfter registers a post-migration hook under key on app.
func AddAfter(app *core.App, key string, fn AfterHook) error {
	if key == "" {
		return errors.New("migration after hook key must not be empty")
	}
	if fn == nil {
		return errors.New("migration after hook must not be nil")
	}
	app.SetItem(fn, BusNamespace, AfterHooksKey, key)
	return nil
}

// AfterHooks returns all registered post-migration hooks sorted by key.
func AfterHooks(app *core.App) ([]AfterHook, error) {
	raw, ok := app.GetItem[*map[string]any](BusNamespace, AfterHooksKey)
	if !ok || raw == nil {
		return nil, nil
	}
	keys := make([]string, 0, len(*raw))
	for key := range *raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	hooks := make([]AfterHook, 0, len(keys))
	for _, key := range keys {
		hook, ok := (*raw)[key].(AfterHook)
		if !ok || hook == nil {
			return nil, fmt.Errorf("migration after hook %q has invalid type %T", key, (*raw)[key])
		}
		hooks = append(hooks, hook)
	}
	return hooks, nil
}

// TxFunc runs a single migration step within a transaction whose local
// search_path is set to the owning plugin's schema.
type TxFunc func(context.Context, pgx.Tx) error

// Migration defines a versioned schema change for a plugin.
// The runner validates and applies Up in ascending Version order; Down is
// stored for metadata/future rollback support and is not executed automatically.
type Migration struct {
	Name    string
	Version int
	Up      TxFunc
	Down    TxFunc
}

// PluginMigrations is one plugin's migrations, in the order they were added.
type PluginMigrations struct {
	Plugin     string
	Migrations []Migration
}

// Registry holds every plugin's migrations in plugin registration order, so the
// runner applies plugins in the same order they were installed. It is stored on the
// app bus under "migrations".
type Registry []PluginMigrations

// Add appends m to plugin's migrations, creating the plugin's entry on first use.
func (r *Registry) Add(plugin string, m Migration) {
	for i := range *r {
		if (*r)[i].Plugin == plugin {
			(*r)[i].Migrations = append((*r)[i].Migrations, m)
			return
		}
	}
	*r = append(*r, PluginMigrations{Plugin: plugin, Migrations: []Migration{m}})
}
