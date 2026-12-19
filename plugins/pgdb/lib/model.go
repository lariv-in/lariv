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

// Model describes a PostgreSQL table, its typed columns, and its Lucene search
// configuration. Pointer identity of each ModelField in Fields matters when
// building queries.
type Model struct {
	// Table is the unqualified PostgreSQL table name.
	Table string
	// Schema optionally qualifies Table (e.g. "public"); empty omits the schema.
	Schema string

	// Fields lists the model's columns in order. Pass these exact values into
	// query builders and predicates so field membership checks succeed.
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

// maxSchemaRelationDepth is how many relation hops LuceneSchema lists, so a model reaches its
// related models' columns (transacting_party.name) and theirs (transacting_party.company.name).
const maxSchemaRelationDepth = 2

// LuceneSchema returns the JSON schema the Lucene editor uses for field completion and linting:
// {"fields":[{"name":...}]}, in model field order, with LuceneExclude removed. After the model's own
// columns it lists relation paths such as user.name, which Lucene queries can traverse. Related
// models' LuceneExclude and computed fields stay hidden.
func (m *Model) LuceneSchema() (string, error) {
	view, err := m.luceneView()
	if err != nil {
		return "", err
	}
	names, err := view.schemaNames("", 0, map[*Model]bool{m: true})
	if err != nil {
		return "", err
	}
	type field struct {
		Name string `json:"name"`
	}
	schema := struct {
		Fields []field `json:"fields"`
	}{Fields: make([]field, 0, len(names))}
	for _, name := range names {
		schema.Fields = append(schema.Fields, field{Name: name})
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// schemaNames lists the view's column names under prefix, then the names reachable through its
// relations up to maxSchemaRelationDepth hops. seen holds the models on the current path, so a
// relation back to one of them is not followed.
func (view *Model) schemaNames(prefix string, depth int, seen map[*Model]bool) ([]string, error) {
	var names []string
	for _, f := range view.Fields {
		if f == nil || f.Name() == "" || (prefix != "" && f.IsComputed()) {
			continue
		}
		names = append(names, prefix+f.Name())
		if jp, ok := f.(interface{ jsonSchemaPaths() []string }); ok {
			for _, sub := range jp.jsonSchemaPaths() {
				sub = strings.TrimSpace(sub)
				if sub == "" {
					continue
				}
				if !strings.HasPrefix(sub, "[") && !strings.HasPrefix(sub, ".") {
					sub = "." + sub
				}
				names = append(names, prefix+f.Name()+sub)
			}
		}
	}
	if depth >= maxSchemaRelationDepth {
		return names, nil
	}
	for _, f := range view.Fields {
		if f == nil {
			continue
		}
		for _, c := range f.Constraints() {
			rel, ok := c.(Relation)
			if !ok || rel == nil || rel.Name() == "" {
				continue
			}
			links := rel.Links(f)
			if len(links) == 0 || links[len(links)-1].Model == nil {
				continue
			}
			target := links[len(links)-1].Model
			if seen[target] {
				continue
			}
			remote, err := target.luceneView()
			if err != nil {
				return nil, err
			}
			seen[target] = true
			sub, err := remote.schemaNames(prefix+rel.Name()+".", depth+1, seen)
			delete(seen, target)
			if err != nil {
				return nil, err
			}
			names = append(names, sub...)
		}
	}
	return names, nil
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

// WithExtraFields returns a shallow copy of m with fields appended after m's own, so the copy
// can be handed to Select, EvaluateLuceneQuery and LuceneSchema while m stays untouched. Use it
// to add request-time read fields, such as an Expression field contributed by another plugin,
// to a model that was registered earlier. Nil fields, and fields whose Name is already taken by
// m or by an earlier extra, are skipped, so an extra can never shadow a real column. With no
// usable fields it returns m itself.
func (m *Model) WithExtraFields(fields ...ModelField) *Model {
	if m == nil {
		return nil
	}
	var extra []ModelField
	taken := func(name string) bool {
		if _, ok := m.Field(name); ok {
			return true
		}
		return slices.ContainsFunc(extra, func(f ModelField) bool { return f.Name() == name })
	}
	for _, f := range fields {
		if f == nil || f.Name() == "" || taken(f.Name()) {
			continue
		}
		extra = append(extra, f)
	}
	if len(extra) == 0 {
		return m
	}
	out := *m
	out.Fields = append(slices.Clone(m.Fields), extra...)
	return &out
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

// DBTX is the common query execution interface satisfied by *pgxpool.Pool,
// *pgx.Conn, and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// FieldValues pairs a ModelField with a value for Insert or Update.
type FieldValues struct {
	Field ModelField
	Value any
}

// SqlType is a PostgreSQL type name, such as "text" or "timestamptz".
type SqlType string

// ModelField is the non-generic interface satisfied by *Field[T] for storing
// heterogeneous columns on a Model.
type ModelField interface {
	// Name returns the column name.
	Name() string
	// IsComputed reports a field with no table column. It is never written to SQL.
	IsComputed() bool
	// SQLExpression returns SQL that replaces the column in reads, or "" for a plain column.
	SQLExpression() string
	// SqlType returns the PostgreSQL type for this field.
	// An empty type with no error means the caller should not emit a cast.
	SqlType() (SqlType, error)
	// IsRequired reports whether Insert requires a value when the field has no default.
	IsRequired() bool
	// Constraints returns the rules and relations attached to this field.
	Constraints() []Constraint
	// Default returns the configured default value, or nil if none is set.
	Default() any
	// HasDefault reports whether a default value was configured on this field.
	HasDefault() bool
}
