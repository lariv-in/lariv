package lib

import (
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
}

func (f *Field[T]) Name() string {
	if f == nil {
		return ""
	}
	return f.Column
}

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

func sqlTypeOf[T any]() (SqlType, bool) {
	var zero T
	switch any(zero).(type) {
	case string, *string:
		return "text", true
	case bool, *bool:
		return "boolean", true
	case int, *int, int32, *int32:
		return "integer", true
	case int16, *int16:
		return "smallint", true
	case int64, *int64:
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

func (f *Field[T]) IsRequired() bool {
	return f != nil && f.Required
}

func (f *Field[T]) Constraints() []Constraint {
	if f == nil {
		return nil
	}
	return f.ConstraintList
}

func (f *Field[T]) Default() any {
	if f == nil || !f.HasDef {
		return nil
	}
	return f.DefaultVal
}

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
