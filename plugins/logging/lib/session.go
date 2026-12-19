package lib

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// installSessionHook registers a PrepareConn hook that stamps app.user_id on every
// acquired Postgres connection so audit triggers know which user performed a mutation.
func installSessionHook(app *core.App) error {
	return pgdb.RegisterPrepareConn(app, busNamespace, prepareConn(app))
}

// prepareConn writes app.user_id at session scope (is_local=false), clearing it to ""
// when ctx has no authenticated actor so pooled connections cannot leak a prior user ID.
func prepareConn(app *core.App) pgdb.PrepareConnHook {
	return func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		val := ""
		if actor, ok := actorFromBus(app, ctx); ok && actor.UserID > 0 {
			val = strconv.FormatInt(actor.UserID, 10)
		}
		if _, err := conn.Exec(ctx, "SELECT set_config('app.user_id', $1, false)", val); err != nil {
			return false, err
		}
		return true, nil
	}
}
