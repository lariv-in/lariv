package main

import (
	"context"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

type InitialiseDatabaseConnection struct{}

func (InitialiseDatabaseConnection) Begin(app *core.App) error {
	config, ok := app.GetItem[*PgDBConfig]("config", "pgdb")
	if !ok {
		log.Println(config)
		return errors.New("DB Config not set")
	}

	ctx := context.Background()
	poolCfg, err := pgxpool.ParseConfig(config.DSN)
	if err != nil {
		return err
	}
	hooks, err := pgdblib.PrepareConnHooks(app)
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
