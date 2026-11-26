package lib

import (
	"context"
	"errors"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Name search is a Lucene expression over the VNode model. The name is an expression field, so
// pgdb builds the predicate against the decoded label. ListChildren uses the predicate as a
// subquery on the node ids.

// nameMatchSubquery returns SQL that selects the ids of nodes whose name matches query, and its
// arguments. The placeholders start at $1, so the caller must not add arguments before them.
// Lucene reads the cached sizes, so any file still without one is cached first. That read can reach
// the Filestore, so it needs ctx, q, and store. A failure there is returned as is, and only a bad
// query becomes a validation error.
func nameMatchSubquery(ctx context.Context, q querier, store Filestore, m *pgdb.Model, query string) (string, []any, error) {
	if err := cacheSizes(ctx, m, q, store); err != nil {
		return "", nil, err
	}
	pred, err := m.EvaluateLuceneQuery(ctx, q, query)
	if err != nil {
		if errors.Is(err, pgdb.ErrComputedEval) {
			return "", nil, err
		}
		return "", nil, validationf("invalid search: %v", err)
	}
	id, ok := m.Field("id")
	if !ok {
		return "", nil, validationf("invalid search: model has no id field")
	}
	return m.Select(id).Where(pred).SQL()
}
