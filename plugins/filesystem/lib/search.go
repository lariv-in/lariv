package lib

import (
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Name search is a Lucene expression over each node's decoded name. The predicate is built by
// pgdb against nodeNamesTable, then used as a subquery on the node ids in ListChildren.

var (
	nodeNameID   = &pgdb.Field[int64]{Column: "id"}
	nodeNameName = &pgdb.Field[string]{Column: "name"}
)

// nodeNamesModel is the read model for the id subquery.
var nodeNamesModel = &pgdb.Model{
	Schema:             "filesystem",
	Table:              nodeNamesTable,
	Fields:             []pgdb.ModelField{nodeNameID, nodeNameName},
	DefaultSearchField: "name",
}

// nameSearchModel exposes only name to the Lucene parser, so a query cannot reach the id column.
var nameSearchModel = &pgdb.Model{
	Schema:             "filesystem",
	Table:              nodeNamesTable,
	Fields:             []pgdb.ModelField{nodeNameName},
	DefaultSearchField: "name",
}

// nameMatchSubquery returns SQL that selects the ids of nodes whose name matches query, and its
// arguments. The placeholders start at $1, so the caller must not add arguments before them.
func nameMatchSubquery(query string) (string, []any, error) {
	pred, err := nameSearchModel.EvaluateLucene(query)
	if err != nil {
		return "", nil, validationf("invalid search: %v", err)
	}
	return nodeNamesModel.Select(nodeNameID).Where(pred).SQL()
}
