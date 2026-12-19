package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPgDBConfigPhase registers an empty PgDBConfig pointer at
// ("config", "pgdb") so lariv.config can populate it during config parsing.
type RegisterPgDBConfigPhase struct{}

// PgDBConfig holds the [pgdb] TOML configuration section.
type PgDBConfig struct {
	// DSN is the PostgreSQL connection string parsed by pgxpool.ParseConfig.
	DSN string
	// DefaultCountry is the required ISO 3166-1 alpha-2 region code used as the
	// fallback when validating and normalizing PhoneNumber values.
	DefaultCountry string `toml:"defaultCountry"`
}

// Begin stores a zero-valued *PgDBConfig at ("config", "pgdb").
func (RegisterPgDBConfigPhase) Begin(app *core.App) error {
	app.SetItem(&PgDBConfig{}, "config", "pgdb")
	return nil
}

// End is a no-op; configuration lifetime is managed by lariv.config.
func (RegisterPgDBConfigPhase) End(app *core.App) error {
	return nil
}
