package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrUnknownLuceneExclude means LuceneExclude names a column the model does not have. A typo
// there would otherwise leave the real column searchable.
var ErrUnknownLuceneExclude = errors.New("pgdb: lucene exclude names no field")

type Model struct {
	Table  string
	Schema string

	Fields []ModelField

	// DefaultSearchField is the column name used for Lucene terms that have
	// no field prefix. EvaluateLucene looks it up with SearchField.
	DefaultSearchField string

	// LuceneExclude lists column names that Lucene queries must not reference. They are hidden
	// from parsing, from error messages, and from the editor schema from LuceneSchema.
	LuceneExclude []string
}

// Title returns a human-readable title derived from the model's table name.
// For example, "lead_tags" becomes "Lead tags".
func (m *Model) Title() string {
	if m == nil || m.Table == "" {
		return ""
	}
	title := strings.ReplaceAll(m.Table, "_", " ")
	if title == "" {
		return ""
	}
	return strings.ToUpper(title[:1]) + title[1:]
}

// luceneView returns a shallow copy of m whose Fields omit LuceneExclude and computed fields that
// have no Compute. A computed field with Compute is kept, because EvaluateLuceneQuery evaluates it.
// Every name in LuceneExclude must match a field, so a typo fails loudly instead of exposing a column.
func (m *Model) luceneView() (*Model, error) {
	if m == nil {
		return nil, ErrNilModel
	}
	for _, name := range m.LuceneExclude {
		if _, ok := m.Field(name); !ok {
			return nil, fmt.Errorf("%w: %s", ErrUnknownLuceneExclude, name)
		}
	}
	view := *m
	view.Fields = make([]ModelField, 0, len(m.Fields))
	for _, f := range m.Fields {
		if f == nil || slices.Contains(m.LuceneExclude, f.Name()) {
			continue
		}
		if src, ok := f.(computeSource); f.IsComputed() && (!ok || !src.hasCompute()) {
			continue
		}
		view.Fields = append(view.Fields, f)
	}
	return &view, nil
}

// LuceneSchema returns the JSON schema the Lucene editor uses for field completion and linting:
// {"fields":[{"name":...}]}, in model field order, with LuceneExclude removed.
func (m *Model) LuceneSchema() (string, error) {
	view, err := m.luceneView()
	if err != nil {
		return "", err
	}
	type field struct {
		Name string `json:"name"`
	}
	schema := struct {
		Fields []field `json:"fields"`
	}{Fields: make([]field, 0, len(view.Fields))}
	for _, f := range view.Fields {
		if name := f.Name(); name != "" {
			schema.Fields = append(schema.Fields, field{Name: name})
		}
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		return "", err
	}
	return string(raw), nil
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
	return slices.Contains(m.Fields, field)
}

// TableIdent returns the sanitized, schema-qualified table name. Raw SQL that must target the
// model's table uses it, so the model stays the only place the table name is written.
func (m *Model) TableIdent() string {
	return m.tableIdent()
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
	// IsComputed reports a field with no table column. It is never written to SQL.
	IsComputed() bool
	// SQLExpression returns SQL that replaces the column in reads, or "" for a plain column.
	SQLExpression() string
	// SqlType returns the PostgreSQL type for this field.
	// An empty type with no error means the caller should not emit a cast.
	SqlType() (SqlType, error)
	IsRequired() bool
	Constraints() []Constraint
	Default() any
	HasDefault() bool
}
