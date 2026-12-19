package lib

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// SearchError reports a search query the user must fix. List pages show it in a banner.
type SearchError struct{ Message string }

func (e SearchError) Error() string { return e.Message }

// IsLuceneQuery reports whether query uses field syntax (such as number:INV-1), so a model's Lucene
// evaluation must run. Plain text stays a simple substring match (such as via PlainTextMatch).
func IsLuceneQuery(query string) bool { return strings.Contains(query, ":") }

// LuceneIDSubquery evaluates query against m and returns SQL selecting the matching ids, with its
// $1-based arguments. A bad query comes back as a SearchError.
func LuceneIDSubquery(ctx context.Context, q DBTX, m *Model, query string) (string, []any, error) {
	if m == nil {
		return "", nil, fmt.Errorf("search model is not registered")
	}
	pred, err := m.EvaluateLuceneQuery(ctx, q, query)
	if err != nil {
		return "", nil, SearchError{Message: fmt.Sprintf("invalid search: %v", err)}
	}
	idField, ok := m.Field("id")
	if !ok {
		return "", nil, fmt.Errorf("search model has no id field")
	}
	sql, args, err := m.Select(idField).Where(pred).SQL()
	if err != nil {
		return "", nil, SearchError{Message: fmt.Sprintf("invalid search: %v", err)}
	}
	return sql, args, nil
}

// LuceneSchemaJSON is the model's field list for the search box's autocomplete, or "{}".
func LuceneSchemaJSON(m *Model) string {
	if m == nil {
		return "{}"
	}
	s, err := m.LuceneSchema()
	if err != nil {
		return "{}"
	}
	return s
}

// ShiftPlaceholders adds offset to every $N placeholder in sql, so a subquery built with its own
// $1-based arguments can follow offset arguments of the statement it joins. It scans raw text
// and does not skip SQL string literals or comments containing $N.
func ShiftPlaceholders(sql string, offset int) string {
	if offset == 0 {
		return sql
	}
	var b strings.Builder
	b.Grow(len(sql) + 8)
	for i := 0; i < len(sql); i++ {
		if sql[i] == '$' && i+1 < len(sql) && sql[i+1] >= '0' && sql[i+1] <= '9' {
			j := i + 1
			for j < len(sql) && sql[j] >= '0' && sql[j] <= '9' {
				j++
			}
			n, _ := strconv.Atoi(sql[i+1 : j])
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n + offset))
			i = j - 1
			continue
		}
		b.WriteByte(sql[i])
	}
	return b.String()
}

// TextColumns returns the names of the model's stored text columns, in field order. Columns in
// LuceneExclude are left out, since they must not be searched at all.
func (m *Model) TextColumns() []string {
	if m == nil {
		return nil
	}
	excluded := func(name string) bool {
		for _, e := range m.LuceneExclude {
			if e == name {
				return true
			}
		}
		return false
	}
	var out []string
	for _, f := range m.Fields {
		if f == nil || f.IsComputed() {
			continue
		}
		switch f.(type) {
		case *Field[string], *Field[*string]:
		default:
			continue
		}
		if name := f.Name(); name != "" && !excluded(name) {
			out = append(out, name)
		}
	}
	return out
}

// PlainTextMatch returns SQL that is true when the LikePattern parameter $n matches any text
// column of m. alias qualifies the columns ("" for none). It is "FALSE" when m has no text column.
// The SQL contains no % signs, so it can be spliced into a fmt.Sprintf template.
func (m *Model) PlainTextMatch(alias string, n int) string {
	cols := m.TextColumns()
	if len(cols) == 0 {
		return "FALSE"
	}
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	parts := make([]string, 0, len(cols))
	for _, c := range cols {
		parts = append(parts, fmt.Sprintf("LOWER(COALESCE(%s%s::text, '')) LIKE $%d", prefix, c, n))
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// LikePattern turns plain search text into the lowercase LIKE pattern PlainTextMatch expects. It
// matches anywhere in a value, and %, _ and \ are taken literally. An empty query gives "".
func LikePattern(query string) string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return ""
	}
	return "%" + likeEscaper.Replace(query) + "%"
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
