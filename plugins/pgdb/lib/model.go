package lib

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Model struct {
	Table  string
	Schema string

	Fields []ModelField

	// DefaultSearchField is the column name used for Lucene terms that have
	// no field prefix. EvaluateLucene looks it up with SearchField.
	DefaultSearchField string
}

// SearchField returns the field named by DefaultSearchField.
func (m *Model) SearchField() (ModelField, bool) {
	if m == nil {
		return nil, false
	}
	return m.Field(m.DefaultSearchField)
}

// Field returns the first field whose Name matches name.
func (m *Model) Field(name string) (ModelField, bool) {
	if m == nil {
		return nil, false
	}
	for _, f := range m.Fields {
		if f != nil && f.Name() == name {
			return f, true
		}
	}
	return nil, false
}

// containsField reports whether field is present in m.Fields by interface equality.
func (m *Model) containsField(field ModelField) bool {
	if m == nil || field == nil {
		return false
	}
	for _, f := range m.Fields {
		if f == field {
			return true
		}
	}
	return false
}

// tableIdent returns the sanitized schema-qualified or bare table identifier.
func (m *Model) tableIdent() string {
	if m == nil {
		return ""
	}
	if m.Schema != "" {
		return pgx.Identifier{m.Schema, m.Table}.Sanitize()
	}
	return pgx.Identifier{m.Table}.Sanitize()
}

type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type FieldValues struct {
	Field ModelField
	Value any
}

// SqlType is a PostgreSQL type name, such as "text" or "timestamptz".
type SqlType string

type ModelField interface {
	Name() string
	// SqlType returns the PostgreSQL type for this field.
	// An empty type with no error means the caller should not emit a cast.
	SqlType() (SqlType, error)
	IsRequired() bool
	Constraints() []Constraint
	Default() any
	HasDefault() bool
}
