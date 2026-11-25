package lib

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type TxFunc func(context.Context, pgx.Tx) error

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
