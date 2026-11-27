package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func luceneIDClause(ctx context.Context, pool *pgxpool.Pool, m *pgdb.Model, q, idCol string, argOffset int) (string, []any, error) {
	if strings.TrimSpace(q) == "" || m == nil {
		return "TRUE", nil, nil
	}
	pred, err := m.EvaluateLuceneQuery(ctx, pool, q)
	if err != nil {
		return "", nil, err
	}
	idField, ok := m.Field("id")
	if !ok {
		return "", nil, errors.New("model missing id field")
	}
	subSQL, subArgs, err := m.Select(idField).Where(pred).SQL()
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("%s IN (%s)", idCol, shiftPlaceholders(subSQL, argOffset)), subArgs, nil
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found in the app bus; is lariv.pgdb installed?")
	}
	return pool, nil
}

func withTx[T any](ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) (T, error)) (T, error) {
	var zero T
	tx, err := pool.Begin(ctx)
	if err != nil {
		return zero, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	out, err := fn(tx)
	if err != nil {
		return zero, err
	}
	if err := tx.Commit(ctx); err != nil {
		return zero, err
	}
	return out, nil
}
