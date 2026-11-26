package lib

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/grindlemire/go-lucene/pkg/lucene/expr"
)

// ErrComputedQuery means a Lucene query reached a computed field through a path that cannot
// evaluate it. EvaluateLucene and relation paths cannot. EvaluateLuceneQuery on the field's own
// model can.
var ErrComputedQuery = errors.New("pgdb: computed field needs EvaluateLuceneQuery on its own model")

// ErrComputedEval means reading the rows or evaluating a computed field failed. The query may be
// fine. The failure is in the database or in Compute, so callers should not report it as a bad query.
var ErrComputedEval = errors.New("pgdb: computed field could not be evaluated")

// ErrUnsupportedComputed means a comparison on a computed field uses an operator or value that
// the field's Go type cannot compare.
var ErrUnsupportedComputed = errors.New("pgdb: operator or value is not supported for this computed field")

// luceneEnv is the database access that a query on computed fields needs. EvaluateLucene has
// none, so its env is nil.
type luceneEnv struct {
	ctx   context.Context
	q     DBTX
	model *Model // the model as declared, with its computed fields
}

// valueTest reports whether one value passes a comparison. A nil value is an unknown value.
type valueTest func(any) (bool, error)

// computedCompare turns a comparison on a computed field into id IN (...). It reads each row of
// the model, evaluates the field, and keeps the ids that pass. With no ids it returns a false
// predicate.
func computedCompare(env *luceneEnv, field ModelField, e *expr.Expression) (Expr, error) {
	src, ok := field.(computeSource)
	if !ok || !src.hasCompute() {
		return nil, ErrUnknownField
	}
	if env == nil {
		return nil, fmt.Errorf("%w: %s", ErrComputedQuery, field.Name())
	}
	test, err := computedTest(e)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, field.Name())
	}
	return env.matchIDs(src, test)
}

// matchIDs reads the id and the needed columns of every row, evaluates the computed field on
// each, and returns the ids that pass test as an IN predicate on the id field.
func (env *luceneEnv) matchIDs(src computeSource, test valueTest) (Expr, error) {
	idField, ok := env.model.Field("id")
	if !ok {
		return nil, fmt.Errorf("%w: model has no id field", ErrUnknownField)
	}
	cols := []ModelField{idField}
	seen := map[string]bool{idField.Name(): true}
	for _, f := range src.computeNeeds() {
		if f == nil || f.IsComputed() || !env.model.containsField(f) {
			return nil, fmt.Errorf("%w: a computed field may read only stored columns of its model", ErrUnknownField)
		}
		if seen[f.Name()] {
			continue
		}
		seen[f.Name()] = true
		cols = append(cols, f)
	}
	sel, _, err := env.model.Select(cols...).SQL()
	if err != nil {
		return nil, err
	}
	rows, err := readRows(env.ctx, env.q, sel, cols)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrComputedEval, err)
	}
	values, err := src.computeValues(env.ctx, rows)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrComputedEval, err)
	}
	if len(values) != len(rows) {
		return nil, fmt.Errorf("%w: %d values for %d rows", ErrComputedEval, len(values), len(rows))
	}
	var ids []any
	for i, row := range rows {
		pass, err := test(values[i])
		if err != nil {
			return nil, err
		}
		if pass {
			ids = append(ids, row[idField.Name()])
		}
	}
	if len(ids) == 0 {
		return Arg(false, "boolean"), nil
	}
	return In(idField, ids...), nil
}

// readRows runs sel and returns each row keyed by the column names in cols.
func readRows(ctx context.Context, q DBTX, sel string, cols []ModelField) ([]Row, error) {
	rows, err := q.Query(ctx, sel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		if len(vals) != len(cols) {
			return nil, fmt.Errorf("pgdb: select returned %d columns, want %d", len(vals), len(cols))
		}
		row := make(Row, len(cols))
		for i, f := range cols {
			row[f.Name()] = vals[i]
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// computedTest returns the predicate for one Lucene comparison on a computed value.
func computedTest(e *expr.Expression) (valueTest, error) {
	switch e.Op {
	case expr.Range:
		boundary, err := rangeBoundary(e.Right)
		if err != nil {
			return nil, err
		}
		return computedRange(boundary)
	case expr.In:
		items, err := inItems(e.Right)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, ErrEmptyIn
		}
		tests := make([]valueTest, 0, len(items))
		for _, item := range items {
			t, err := termOf(item)
			if err != nil {
				return nil, err
			}
			test, err := termTest(expr.Equals, t)
			if err != nil {
				return nil, err
			}
			tests = append(tests, test)
		}
		return anyOf(tests), nil
	default:
		t, err := termOf(e.Right)
		if err != nil {
			return nil, err
		}
		return termTest(e.Op, t)
	}
}

// termTest is a comparison of the value with one term.
func termTest(op expr.Operator, t term) (valueTest, error) {
	if t.kind == expr.Null {
		if op != expr.Equals {
			return nil, fmt.Errorf("pgdb: comparison operator %s cannot be used with null", op)
		}
		return func(v any) (bool, error) { return v == nil, nil }, nil
	}
	if t.kind != expr.Literal {
		return nil, fmt.Errorf("%w: wildcard, regexp, and fuzzy terms", ErrUnsupportedComputed)
	}
	var keep func(int) bool
	switch op {
	case expr.Equals:
		keep = func(c int) bool { return c == 0 }
	case expr.Greater:
		keep = func(c int) bool { return c > 0 }
	case expr.GreaterEq:
		keep = func(c int) bool { return c >= 0 }
	case expr.Less:
		keep = func(c int) bool { return c < 0 }
	case expr.LessEq:
		keep = func(c int) bool { return c <= 0 }
	default:
		return nil, fmt.Errorf("%w: operator %s", ErrUnsupportedComputed, op)
	}
	return func(v any) (bool, error) {
		if v == nil {
			return false, nil
		}
		c, err := computedOrder(v, t)
		if err != nil {
			return false, err
		}
		return keep(c), nil
	}, nil
}

// computedRange is a range such as [1 TO 10]. An open bound is not checked. A range with two
// open bounds matches every value, as the plain range does.
func computedRange(boundary *expr.RangeBoundary) (valueTest, error) {
	lo, loOpen, err := boundTerm(boundary.Min)
	if err != nil {
		return nil, err
	}
	hi, hiOpen, err := boundTerm(boundary.Max)
	if err != nil {
		return nil, err
	}
	if loOpen && hiOpen {
		return func(any) (bool, error) { return true, nil }, nil
	}
	return func(v any) (bool, error) {
		if v == nil {
			return false, nil
		}
		if !loOpen {
			c, err := computedOrder(v, lo)
			if err != nil {
				return false, err
			}
			if c < 0 || (c == 0 && !boundary.Inclusive) {
				return false, nil
			}
		}
		if !hiOpen {
			c, err := computedOrder(v, hi)
			if err != nil {
				return false, err
			}
			if c > 0 || (c == 0 && !boundary.Inclusive) {
				return false, nil
			}
		}
		return true, nil
	}, nil
}

// anyOf passes when any test passes.
func anyOf(tests []valueTest) valueTest {
	return func(v any) (bool, error) {
		for _, test := range tests {
			ok, err := test(v)
			if err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	}
}

// computedOrder compares a computed value with a literal, and returns -1, 0, or 1. A BinarySize
// reads the literal as a size, such as "1 KiB" or a byte count. An integer reads an integer.
// Text compares case-insensitively, which is exact matching and not the fuzzy matching of a
// stored text column.
func computedOrder(v any, t term) (int, error) {
	if have, ok := v.(BinarySize); ok {
		want, ok := parseBinarySizeLiteral(t.val)
		if !ok {
			return 0, fmt.Errorf("%w: %v is not a size", ErrUnsupportedComputed, t.val)
		}
		return cmp.Compare(int64(have), int64(want)), nil
	}
	if have, ok := asInt64(v); ok {
		want, ok := asInt64(t.val)
		if !ok {
			return 0, fmt.Errorf("%w: %v is not an integer", ErrUnsupportedComputed, t.val)
		}
		return cmp.Compare(have, want), nil
	}
	if have, ok := v.(string); ok {
		want, ok := t.val.(string)
		if !ok {
			return 0, fmt.Errorf("%w: %v is not text", ErrUnsupportedComputed, t.val)
		}
		return strings.Compare(strings.ToLower(have), strings.ToLower(want)), nil
	}
	return 0, fmt.Errorf("%w: value of type %T", ErrUnsupportedComputed, v)
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	default:
		return 0, false
	}
}
