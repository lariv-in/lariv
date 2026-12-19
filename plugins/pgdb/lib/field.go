package lib

import (
	"context"
	"fmt"
	"time"
)

// Field is a typed model column. The type parameter is the Go value type of
// the column. Pointer identity matters: put the same *Field[T] on Model.Fields
// and pass that same pointer into queries.
//
// If Type is empty, SqlType is derived from T for known Go types. If T is not
// a known mapping and Type is empty, SqlType returns ErrUnknownSqlType.
type Field[T any] struct {
	Column         string
	Type           SqlType
	Required       bool
	DefaultVal     T
	HasDef         bool
	ConstraintList []Constraint

	// Computed marks a field that has no column in the table. The application fills its value
	// in Go. SELECT with no columns skips it, and any SQL that names it (predicates, ORDER BY,
	// INSERT, UPDATE) fails with ErrComputedField.
	Computed bool

	// Compute, with Computed set, lets Lucene filter on the field. For a query on the field,
	// EvaluateLuceneQuery calls Compute once with every row of the model. Each row holds the id
	// column and ComputeNeeds. Compute returns one value per row, in order. A nil value is
	// unknown and matches only IS NULL. Because Compute sees every row, a value can total the
	// rows below it, as a folder size totals its files. Compute must not query the database.
	// Without Compute, Lucene does not offer the field.
	Compute      func(ctx context.Context, rows []Row) ([]any, error)
	ComputeNeeds []ModelField

	// Expression, when set, is SQL that stands in for the column wherever the field is read:
	// select, predicates, ORDER BY, and Lucene. It is trusted SQL written in code, never user
	// input, and it refers to the model's own table by bare column name, so it cannot be used
	// through a join. Writes reject expression fields with ErrExpressionField.
	Expression string

	// SubstringSearch makes Lucene match text terms on the field with a case-insensitive
	// ILIKE '%term%' substring test instead of pg_trgm word_similarity. A wildcard term uses
	// ILIKE too. Use it for codes and identifiers, where fuzzy matching returns near misses.
	// ~ and ~1 stay exact equality.
	SubstringSearch bool

	// JSONSchema lists sub-paths (such as "[any][0]", "[any][1]", or "address.city")
	// exposed in Model.LuceneSchema for autocomplete on json/jsonb fields.
	JSONSchema []string

	// DefaultCountry optionally overrides the configured default ISO 3166-1 alpha-2
	// country code when validating PhoneNumber fields.
	DefaultCountry string
}

// jsonSchemaPaths returns the configured JSON sub-paths for Lucene autocomplete.
func (f *Field[T]) jsonSchemaPaths() []string {
	if f == nil {
		return nil
	}
	return f.JSONSchema
}

// usesSubstringSearch reports whether Lucene matches the field with ILIKE rather than trigrams.
func (f *Field[T]) usesSubstringSearch() bool {
	return f != nil && f.SubstringSearch
}

// SQLExpression returns the field's Expression, or "" for a plain column.
func (f *Field[T]) SQLExpression() string {
	if f == nil {
		return ""
	}
	return f.Expression
}

// Name returns the column name, or "" for a nil receiver.
func (f *Field[T]) Name() string {
	if f == nil {
		return ""
	}
	return f.Column
}

// IsComputed reports whether the field has no column and must not appear in generated SQL.
func (f *Field[T]) IsComputed() bool {
	return f != nil && f.Computed
}

// Row holds one row's column values for a computed field, keyed by column name.
type Row map[string]any

// computeSource is the optional interface that Lucene uses to evaluate a computed field.
type computeSource interface {
	hasCompute() bool
	computeNeeds() []ModelField
	computeValues(ctx context.Context, rows []Row) ([]any, error)
}

func (f *Field[T]) hasCompute() bool {
	return f != nil && f.Computed && f.Compute != nil
}

func (f *Field[T]) computeNeeds() []ModelField {
	return f.ComputeNeeds
}

func (f *Field[T]) computeValues(ctx context.Context, rows []Row) ([]any, error) {
	return f.Compute(ctx, rows)
}

// SqlType returns Type if set, or derives a PostgreSQL type from T via sqlTypeOf.
// It returns ErrUnknownSqlType for nil receivers or unmapped Go types.
func (f *Field[T]) SqlType() (SqlType, error) {
	if f == nil {
		return "", ErrUnknownSqlType
	}
	if f.Type != "" {
		return f.Type, nil
	}
	if t, ok := sqlTypeOf[T](); ok {
		return t, nil
	}
	var zero T
	return "", fmt.Errorf("%w for %T", ErrUnknownSqlType, zero)
}

// sqlTypeOf maps built-in and pgdb domain Go types to default PostgreSQL casts
// when Field.Type is left empty.
func sqlTypeOf[T any]() (SqlType, bool) {
	var zero T
	switch any(zero).(type) {
	case string, *string, PhoneNumber, *PhoneNumber:
		return "text", true
	case bool, *bool:
		return "boolean", true
	case int, *int, int32, *int32:
		return "integer", true
	case int16, *int16:
		return "smallint", true
	case int64, *int64:
		return "bigint", true
	case BinarySize, *BinarySize:
		return "bigint", true
	case float32, *float32:
		return "real", true
	case float64, *float64:
		return "double precision", true
	case []byte:
		return "bytea", true
	case time.Time, *time.Time:
		return "timestamptz", true
	default:
		return "", false
	}
}

// IsRequired reports whether Insert requires a value when no default is set.
func (f *Field[T]) IsRequired() bool {
	return f != nil && f.Required
}

// Constraints returns the field's ConstraintList, or nil for a nil receiver.
func (f *Field[T]) Constraints() []Constraint {
	if f == nil {
		return nil
	}
	return f.ConstraintList
}

// Default returns DefaultVal when HasDef is true, or nil otherwise.
func (f *Field[T]) Default() any {
	if f == nil || !f.HasDef {
		return nil
	}
	return f.DefaultVal
}

// HasDefault reports whether a default value was configured on the field.
func (f *Field[T]) HasDefault() bool {
	return f != nil && f.HasDef
}

// Value pairs this field with a typed value for Insert or Update.
func (f *Field[T]) Value(v T) FieldValues {
	return FieldValues{Field: f, Value: v}
}

// WithDefault marks the field as having database/application default v.
func (f *Field[T]) WithDefault(v T) *Field[T] {
	f.DefaultVal = v
	f.HasDef = true
	return f
}

// WithConstraints replaces the field's constraint list.
func (f *Field[T]) WithConstraints(cs ...Constraint) *Field[T] {
	f.ConstraintList = cs
	return f
}

// Eq builds field = value.
func (f *Field[T]) Eq(v T) Expr {
	return Eq(f, v)
}

// NotEq builds field <> value.
func (f *Field[T]) NotEq(v T) Expr {
	return NotEq(f, v)
}

// Gt builds field > value.
func (f *Field[T]) Gt(v T) Expr {
	return Gt(f, v)
}

// Gte builds field >= value.
func (f *Field[T]) Gte(v T) Expr {
	return Gte(f, v)
}

// Lt builds field < value.
func (f *Field[T]) Lt(v T) Expr {
	return Lt(f, v)
}

// Lte builds field <= value.
func (f *Field[T]) Lte(v T) Expr {
	return Lte(f, v)
}

// In builds field IN (...).
func (f *Field[T]) In(values ...T) Expr {
	args := make([]any, len(values))
	for i, v := range values {
		args[i] = v
	}
	return In(f, args...)
}

// Like builds field LIKE pattern. Only meaningful for string-like columns.
func (f *Field[T]) Like(pattern string) Expr {
	return Like(f, pattern)
}

// ILike builds field ILIKE pattern. Only meaningful for string-like columns.
func (f *Field[T]) ILike(pattern string) Expr {
	return ILike(f, pattern)
}

// IsNull builds field IS NULL.
func (f *Field[T]) IsNull() Expr {
	return IsNull(f)
}

// IsNotNull builds field IS NOT NULL.
func (f *Field[T]) IsNotNull() Expr {
	return IsNotNull(f)
}
