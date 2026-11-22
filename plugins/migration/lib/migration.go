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
