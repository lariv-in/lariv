package lib

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// DocLabel is the text a document picker shows for document id of table (a
// trusted, schema-qualified table name interpolated directly into SQL): its
// number, or "#id" when it has none. A lookup failure falls back to "#id" too.
func DocLabel(ctx context.Context, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, table string, id int64) string {
	label := fmt.Sprintf("#%d", id)
	var found string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(number, ''), '#' || id::text) FROM `+table+` WHERE id = $1`, id).Scan(&found); err == nil && found != "" {
		label = found
	}
	return label
}
