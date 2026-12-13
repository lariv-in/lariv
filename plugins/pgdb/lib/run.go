package lib

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/nyaruka/phonenumbers"
)

type InitialiseDatabaseConnection struct{}

func validatePgDBDefaultCountry(config *PgDBConfig) (string, error) {
	if config == nil {
		return "", errors.New("DB Config not set")
	}
	country := strings.ToUpper(strings.TrimSpace(config.DefaultCountry))
	if country == "" {
		return "", errors.New("[pgdb].defaultCountry is required")
	}
	if phonenumbers.GetCountryCodeForRegion(country) == 0 {
		return "", fmt.Errorf("invalid [pgdb].defaultCountry %q: must be a valid ISO 3166-1 alpha-2 country code", country)
	}
	config.DefaultCountry = country
	return country, nil
}

func (InitialiseDatabaseConnection) Begin(app *core.App) error {
	config, ok := app.GetItem[*PgDBConfig]("config", "pgdb")
	if !ok {
		log.Println(config)
		return errors.New("DB Config not set")
	}
	country, err := validatePgDBDefaultCountry(config)
	if err != nil {
		return err
	}
	SetDefaultPhoneCountry(country)

	ctx := context.Background()
	poolCfg, err := pgxpool.ParseConfig(config.DSN)
	if err != nil {
		return err
	}
	hooks, err := PrepareConnHooks(app)
	if err != nil {
		return err
	}
	if len(hooks) > 0 {
		poolCfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
			for _, hook := range hooks {
				ok, err := hook(ctx, conn)
				if !ok || err != nil {
					return ok, err
				}
			}
			return true, nil
		}
	}
	pgPool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return err
	}
	if _, err := pgPool.Exec(ctx, `CREATE COLLATION IF NOT EXISTS public.natural_sort (provider = icu, locale = 'en-u-kn-true')`); err != nil {
		pgPool.Close()
		return err
	}
	app.SetItem(pgPool, "db", "pg")
	return nil
}

func (InitialiseDatabaseConnection) End(app *core.App) error {
	pool, ok := app.PopItem[*pgxpool.Pool]("db", "pg")
	if !ok {
		return errors.New("Somehow, some other plugins has taken out the pool")
	}
	pool.Close()

	return nil
}
