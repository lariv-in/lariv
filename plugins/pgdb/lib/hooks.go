package lib

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
)

const (
	// BusNamespace is the bus key namespace for pgdb hooks.
	BusNamespace = "pgdb"
	// PrepareConnKey is the bus collection key under BusNamespace for PrepareConn hooks.
	PrepareConnKey = "prepare_conn"
)

// PrepareConnHook runs before a pooled connection is acquired or reused for a
// query, matching pgxpool.Config.PrepareConn. Returning false or a non-nil
// error stops subsequent hooks and signals pgxpool to discard the connection.
type PrepareConnHook = func(context.Context, *pgx.Conn) (bool, error)

// RegisterPrepareConn registers a PrepareConn hook under key on app,
// replacing any previous hook with the same key. Hooks must be registered
// before InitialiseDatabaseConnectionMeta runs; hooks are read once at pool
// creation time.
func RegisterPrepareConn(app *core.App, key string, fn PrepareConnHook) error {
	if key == "" {
		return errors.New("pgdb prepare_conn hook key must not be empty")
	}
	if fn == nil {
		return errors.New("pgdb prepare_conn hook must not be nil")
	}
	app.SetItem(fn, BusNamespace, PrepareConnKey, key)
	return nil
}

// PrepareConnHooks returns all registered PrepareConn hooks sorted by key.
func PrepareConnHooks(app *core.App) ([]PrepareConnHook, error) {
	raw, ok := app.GetItem[*map[string]any](BusNamespace, PrepareConnKey)
	if !ok || raw == nil {
		return nil, nil
	}
	keys := make([]string, 0, len(*raw))
	for key := range *raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	hooks := make([]PrepareConnHook, 0, len(keys))
	for _, key := range keys {
		hook, ok := (*raw)[key].(PrepareConnHook)
		if !ok || hook == nil {
			return nil, fmt.Errorf("pgdb prepare_conn hook %q has invalid type %T", key, (*raw)[key])
		}
		hooks = append(hooks, hook)
	}
	return hooks, nil
}
