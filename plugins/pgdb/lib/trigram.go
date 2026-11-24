package lib

import (
	"fmt"

	"github.com/jackc/pgx/v5"
)

// TrigramIndexSQL returns the statements that enable pg_trgm and create the GIN
// index behind fuzzy and wildcard search on each field. The index is on
// LOWER(column) so it serves the case-insensitive predicates EvaluateLucene
// emits. Apply the statements with the migrations for this model.
func (m *Model) TrigramIndexSQL(fields ...ModelField) ([]string, error) {
	if m == nil {
		return nil, ErrNilModel
	}
	stmts := []string{"CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public"}
	table := m.tableIdent()
	for _, f := range fields {
		if f == nil || !m.containsField(f) {
			return nil, fmt.Errorf("%w: trigram index field", ErrUnknownField)
		}
		index := pgx.Identifier{m.Table + "_" + f.Name() + "_trgm"}.Sanitize()
		column := pgx.Identifier{f.Name()}.Sanitize()
		stmts = append(stmts, fmt.Sprintf(
			"CREATE INDEX IF NOT EXISTS %s ON %s USING gin (LOWER(%s) public.gin_trgm_ops)",
			index, table, column,
		))
	}
	return stmts, nil
}
