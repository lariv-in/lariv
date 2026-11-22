package main

import (
	"context"
	"errors"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

type InitialiseDatabaseConnection struct{}

func (InitialiseDatabaseConnection) Begin(app *core.App) error {
	config, ok := app.GetItem[*PgDBConfig]("config", "pgdb")
	if !ok {
		log.Println(config)
		return errors.New("DB Config not set")
	}

	ctx := context.Background()
	pgPool, err := pgxpool.New(ctx, config.DSN)
	if err != nil {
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
