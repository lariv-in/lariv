package lib_test

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
)

func ExampleRegistry_Add() {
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

	for _, pm := range reg {
		fmt.Printf("%s: %d migrations\n", pm.Plugin, len(pm.Migrations))
	}
	// Output:
	// contacts: 2 migrations
	// companies: 1 migrations
}

func ExampleAfterHooks() {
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
}
