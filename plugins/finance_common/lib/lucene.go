package lib

import (
	"context"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// SearchError reports a search query the user must fix. See pgdb.SearchError.
type SearchError = pgdb.SearchError

// IsLuceneQuery reports whether query uses field syntax. See pgdb.IsLuceneQuery.
func IsLuceneQuery(query string) bool { return pgdb.IsLuceneQuery(query) }

// LuceneIDSubquery is pgdb.LuceneIDSubquery.
func LuceneIDSubquery(ctx context.Context, q pgdb.DBTX, m *pgdb.Model, query string) (string, []any, error) {
	return pgdb.LuceneIDSubquery(ctx, q, m, query)
}

// LuceneSchemaJSON is pgdb.LuceneSchemaJSON.
func LuceneSchemaJSON(m *pgdb.Model) string { return pgdb.LuceneSchemaJSON(m) }

// ShiftPlaceholders is pgdb.ShiftPlaceholders.
func ShiftPlaceholders(sql string, offset int) string { return pgdb.ShiftPlaceholders(sql, offset) }
