package lib

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrUnknownField means a field is nil, missing from the query's models, or not
	// declared on the model referenced by a Lucene query or relation path.
	ErrUnknownField = errors.New("pgdb: unknown field")
	// ErrAmbiguousField means an unaliased column or relation name matches more than
	// one model in the current query scope.
	ErrAmbiguousField = errors.New("pgdb: ambiguous field")
	// ErrDuplicateField means a model lists two fields with the same column name.
	ErrDuplicateField = errors.New("pgdb: duplicate field name on model")
	// ErrUnknownRelation means a relation is nil, not attached to the local field,
	// or has incomplete/empty join Links.
	ErrUnknownRelation = errors.New("pgdb: unknown relation")
	// ErrRepeatedAlias means a join alias (relation name or name + "__through") is
	// already in use in the query.
	ErrRepeatedAlias = errors.New("pgdb: repeated join alias")
	// ErrJoinOnWrite means Join was called on an INSERT, UPDATE, or DELETE query.
	ErrJoinOnWrite = errors.New("pgdb: join is not allowed on insert, update, or delete")
	// ErrMissingRequired means an INSERT omitted a required field with no default,
	// or a required PhoneNumber field received an empty/nil value on write.
	ErrMissingRequired = errors.New("pgdb: missing required insert column")
	// ErrEmptyUpdate means UPDATE was rendered with no field assignments.
	ErrEmptyUpdate = errors.New("pgdb: update has no assignments")
	// ErrMissingWhere means UPDATE or DELETE had no Where clause and AllowAll was not called.
	ErrMissingWhere = errors.New("pgdb: update or delete requires Where or AllowAll")
	// ErrEmptyIn means an IN expression was rendered with zero values.
	ErrEmptyIn = errors.New("pgdb: IN requires at least one value")
	// ErrFieldNotOnJoined means a field passed to Joined.Col/Eq/OrderBy does not
	// belong to the joined model.
	ErrFieldNotOnJoined = errors.New("pgdb: field does not belong to joined model")
	// ErrNilModel means a query or helper received a nil *Model or nil *Query.
	ErrNilModel = errors.New("pgdb: nil model")
	// ErrUnknownSqlType means a field has no explicit SqlType and its Go type is unmapped,
	// or Cast was given an empty SqlType or nil expression.
	ErrUnknownSqlType = errors.New("pgdb: unknown sql type")
	// ErrInvalidOp means Op received an empty operator, disallowed characters, or a nil operand.
	ErrInvalidOp = errors.New("pgdb: invalid operator")
	// ErrInvalidFunc means Func received an empty/invalid identifier or a nil argument.
	ErrInvalidFunc = errors.New("pgdb: invalid function name")
	// ErrNotSelect means Exists received a non-SELECT query.
	ErrNotSelect = errors.New("pgdb: EXISTS requires a SELECT")
	// ErrComputedField means a computed field (no column) was referenced in SQL.
	ErrComputedField = errors.New("pgdb: computed field has no column")
	// ErrExpressionField means a read-only expression field was passed to INSERT or UPDATE.
	ErrExpressionField = errors.New("pgdb: expression field is read-only")
	// ErrExpressionJoin means an expression field was referenced through a join alias.
	ErrExpressionJoin = errors.New("pgdb: expression field cannot be used through a join")
)

type queryKind int

const (
	kindSelect queryKind = iota
	kindInsert
	kindUpdate
	kindDelete
)

type orderClause struct {
	col ColumnRef
	dir Direction
}

type joinClause struct {
	leftAlias  string // empty means root table (fully qualified)
	leftField  ModelField
	model      *Model
	rightField ModelField
	alias      string
}

// Query builds a single SQL statement against a Model.
type Query struct {
	model     *Model
	kind      queryKind
	selects   []ColumnRef
	values    []FieldValues
	wheres    []Expr
	orders    []orderClause
	limit     *int
	offset    *int
	returning []ColumnRef
	joins     []joinClause
	aliases   map[string]*Model // alias -> model, empty key unused
	allowAll  bool
	err       error
}

// Joined is a remote model pinned to a join alias.
type Joined struct {
	query *Query
	model *Model
	alias string
}

// Select starts a SELECT query. With no columns, every field of the root model
// is selected in Fields order.
func (m *Model) Select(cols ...ModelField) *Query {
	q := newQuery(m, kindSelect)
	if len(cols) == 0 {
		return q
	}
	for _, c := range cols {
		q.selects = append(q.selects, ColumnRef{field: c})
	}
	return q
}

// Insert starts a single-row INSERT.
func (m *Model) Insert(values ...FieldValues) *Query {
	q := newQuery(m, kindInsert)
	q.values = values
	return q
}

// Update starts an UPDATE of the root model.
func (m *Model) Update(values ...FieldValues) *Query {
	q := newQuery(m, kindUpdate)
	q.values = values
	return q
}

// Delete starts a DELETE against the root model.
func (m *Model) Delete() *Query {
	return newQuery(m, kindDelete)
}

func newQuery(m *Model, kind queryKind) *Query {
	q := &Query{
		model:   m,
		kind:    kind,
		aliases: make(map[string]*Model),
	}
	if m == nil {
		q.err = ErrNilModel
	}
	return q
}

// Where appends a predicate combined with AND.
func (q *Query) Where(expr Expr) *Query {
	if q == nil {
		return q
	}
	q.wheres = append(q.wheres, expr)
	return q
}

// OrderBy appends an ORDER BY clause.
func (q *Query) OrderBy(field ModelField, dir Direction) *Query {
	if q == nil {
		return q
	}
	if dir == "" {
		dir = Asc
	}
	q.orders = append(q.orders, orderClause{col: ColumnRef{field: field}, dir: dir})
	return q
}

// Limit sets LIMIT n.
func (q *Query) Limit(n int) *Query {
	if q == nil {
		return q
	}
	q.limit = &n
	return q
}

// Offset sets OFFSET n.
func (q *Query) Offset(n int) *Query {
	if q == nil {
		return q
	}
	q.offset = &n
	return q
}

// Returning appends RETURNING columns.
func (q *Query) Returning(cols ...ModelField) *Query {
	if q == nil {
		return q
	}
	for _, c := range cols {
		q.returning = append(q.returning, ColumnRef{field: c})
	}
	return q
}

// AllowAll opts out of the missing-WHERE guard on update and delete.
func (q *Query) AllowAll() *Query {
	if q == nil {
		return q
	}
	q.allowAll = true
	return q
}

// Join adds INNER JOINs from rel.Links(field). The returned Joined is pinned
// to the remote model under the constraint name as alias.
func (q *Query) Join(field ModelField, rel Relation) *Joined {
	if q == nil {
		return &Joined{query: q}
	}
	if q.err != nil {
		return &Joined{query: q}
	}
	if q.kind != kindSelect {
		q.err = ErrJoinOnWrite
		return &Joined{query: q}
	}
	if rel == nil {
		q.err = ErrUnknownRelation
		return &Joined{query: q}
	}

	leftAlias, ok := q.findFieldScope(field)
	if !ok {
		q.err = ErrUnknownField
		return &Joined{query: q}
	}

	if !relationOnField(field, rel) {
		q.err = ErrUnknownRelation
		return &Joined{query: q}
	}

	links := rel.Links(field)
	if len(links) == 0 {
		q.err = ErrUnknownRelation
		return &Joined{query: q}
	}

	name := rel.Name()
	var remote *Joined
	stepLeftAlias := leftAlias
	for i, link := range links {
		if link.Model == nil || link.Left == nil || link.Right == nil {
			q.err = ErrUnknownRelation
			return &Joined{query: q}
		}
		if !link.Model.containsField(link.Right) {
			q.err = ErrUnknownField
			return &Joined{query: q}
		}
		if i == 0 {
			if link.Left != field {
				q.err = ErrUnknownRelation
				return &Joined{query: q}
			}
		} else if prev, ok := q.aliases[stepLeftAlias]; !ok || !prev.containsField(link.Left) {
			q.err = ErrUnknownField
			return &Joined{query: q}
		}

		alias := name
		if i < len(links)-1 {
			alias = name + "__through"
		}
		if _, exists := q.aliases[alias]; exists {
			q.err = ErrRepeatedAlias
			return &Joined{query: q}
		}

		q.joins = append(q.joins, joinClause{
			leftAlias:  stepLeftAlias,
			leftField:  link.Left,
			model:      link.Model,
			rightField: link.Right,
			alias:      alias,
		})
		q.aliases[alias] = link.Model
		remote = &Joined{query: q, model: link.Model, alias: alias}
		stepLeftAlias = alias
	}
	return remote
}

func relationOnField(field ModelField, rel Relation) bool {
	if field == nil {
		return false
	}
	for _, c := range field.Constraints() {
		r, ok := c.(Relation)
		if !ok {
			continue
		}
		if r.Name() == rel.Name() {
			return true
		}
	}
	return false
}

// findFieldScope returns the alias of the model that owns field.
// Root model uses empty alias.
func (q *Query) findFieldScope(field ModelField) (string, bool) {
	if q.model != nil && q.model.containsField(field) {
		return "", true
	}
	for alias, m := range q.aliases {
		if m.containsField(field) {
			return alias, true
		}
	}
	return "", false
}

// Col returns a column reference pinned to this join alias.
func (j *Joined) Col(field ModelField) ColumnRef {
	if j == nil || j.query == nil {
		return ColumnRef{field: field}
	}
	if j.model != nil && !j.model.containsField(field) {
		j.query.err = ErrFieldNotOnJoined
	}
	return ColumnRef{field: field, alias: j.alias}
}

// Eq builds field = value pinned to this join alias.
func (j *Joined) Eq(field ModelField, value any) Expr {
	col := j.Col(field)
	if value == nil {
		return nullCheckExpr{col: col, isNull: true}
	}
	return binaryExpr{left: col, op: "=", right: fieldArg(field, value)}
}

// Query returns the parent query so chaining can continue.
func (j *Joined) Query() *Query {
	if j == nil {
		return nil
	}
	return j.query
}

// Select adds pinned columns from this join to the select list and returns
// the parent query.
func (j *Joined) Select(cols ...ModelField) *Query {
	if j == nil || j.query == nil {
		return nil
	}
	for _, c := range cols {
		j.query.selects = append(j.query.selects, j.Col(c))
	}
	return j.query
}

// Where appends a predicate on the parent query.
func (j *Joined) Where(expr Expr) *Joined {
	if j == nil || j.query == nil {
		return j
	}
	j.query.Where(expr)
	return j
}

// OrderBy appends an ORDER BY on a field of the joined model.
func (j *Joined) OrderBy(field ModelField, dir Direction) *Joined {
	if j == nil || j.query == nil {
		return j
	}
	if dir == "" {
		dir = Asc
	}
	j.query.orders = append(j.query.orders, orderClause{col: j.Col(field), dir: dir})
	return j
}

// Limit sets LIMIT on the parent query.
func (j *Joined) Limit(n int) *Joined {
	if j == nil || j.query == nil {
		return j
	}
	j.query.Limit(n)
	return j
}

// Offset sets OFFSET on the parent query.
func (j *Joined) Offset(n int) *Joined {
	if j == nil || j.query == nil {
		return j
	}
	j.query.Offset(n)
	return j
}

// Join continues from the parent query.
func (j *Joined) Join(field ModelField, rel Relation) *Joined {
	if j == nil || j.query == nil {
		return j
	}
	return j.query.Join(field, rel)
}

// SQL renders the parent query.
func (j *Joined) SQL() (string, []any, error) {
	if j == nil || j.query == nil {
		return "", nil, ErrNilModel
	}
	return j.query.SQL()
}

// SQL renders the statement and its arguments. Any deferred error recorded on
// the query (such as from a nil model, Join, or Joined.Col) is returned here.
func (q *Query) SQL() (string, []any, error) {
	if q == nil {
		return "", nil, ErrNilModel
	}
	if q.err != nil {
		return "", nil, q.err
	}
	if q.model == nil {
		return "", nil, ErrNilModel
	}
	if err := q.checkDuplicateFieldNames(); err != nil {
		return "", nil, err
	}

	b := &sqlBuilder{}
	b.pushQueryScope(q)

	var err error
	switch q.kind {
	case kindSelect:
		err = q.writeSelect(b)
	case kindInsert:
		err = q.writeInsert(b)
	case kindUpdate:
		err = q.writeUpdate(b)
	case kindDelete:
		err = q.writeDelete(b)
	default:
		err = fmt.Errorf("pgdb: unknown query kind %d", q.kind)
	}
	if err != nil {
		return "", nil, err
	}
	return b.String(), b.args, nil
}

func (q *Query) checkDuplicateFieldNames() error {
	seen := make(map[string]struct{}, len(q.model.Fields))
	for _, f := range q.model.Fields {
		if f == nil {
			continue
		}
		name := f.Name()
		if _, ok := seen[name]; ok {
			return fmt.Errorf("%w: %s", ErrDuplicateField, name)
		}
		seen[name] = struct{}{}
	}
	for _, j := range q.joins {
		seen = make(map[string]struct{}, len(j.model.Fields))
		for _, f := range j.model.Fields {
			if f == nil {
				continue
			}
			name := f.Name()
			if _, ok := seen[name]; ok {
				return fmt.Errorf("%w: %s", ErrDuplicateField, name)
			}
			seen[name] = struct{}{}
		}
	}
	return nil
}

func (q *Query) writeSelect(b *sqlBuilder) error {
	b.write("SELECT ")
	cols := q.selects
	if len(cols) == 0 {
		for _, f := range q.model.Fields {
			if f == nil || f.IsComputed() {
				continue
			}
			cols = append(cols, ColumnRef{field: f})
		}
	}
	if len(cols) == 0 {
		b.write("*")
	} else {
		for i, c := range cols {
			if i > 0 {
				b.write(", ")
			}
			if err := c.writeSQL(b); err != nil {
				return err
			}
		}
	}
	b.write(" FROM ")
	b.write(q.model.tableIdent())
	if err := q.writeJoins(b); err != nil {
		return err
	}
	if err := q.writeWhere(b); err != nil {
		return err
	}
	if err := q.writeOrderBy(b); err != nil {
		return err
	}
	if q.limit != nil {
		b.write(" LIMIT ")
		b.writeArg(*q.limit, "")
	}
	if q.offset != nil {
		b.write(" OFFSET ")
		b.writeArg(*q.offset, "")
	}
	return nil
}

func (q *Query) writeJoins(b *sqlBuilder) error {
	for _, j := range q.joins {
		b.write(" JOIN ")
		b.write(j.model.tableIdent())
		b.write(" AS ")
		b.write(pgx.Identifier{j.alias}.Sanitize())
		b.write(" ON ")

		left := ColumnRef{field: j.leftField, alias: j.leftAlias}
		if err := left.writeSQL(b); err != nil {
			return err
		}
		b.write(" = ")
		right := ColumnRef{field: j.rightField, alias: j.alias}
		if err := right.writeSQL(b); err != nil {
			return err
		}
	}
	return nil
}

func (q *Query) writeWhere(b *sqlBuilder) error {
	if len(q.wheres) == 0 {
		return nil
	}
	b.write(" WHERE ")
	for i, w := range q.wheres {
		if i > 0 {
			b.write(" AND ")
		}
		if err := w.writeSQL(b); err != nil {
			return err
		}
	}
	return nil
}

func (q *Query) writeOrderBy(b *sqlBuilder) error {
	if len(q.orders) == 0 {
		return nil
	}
	b.write(" ORDER BY ")
	for i, o := range q.orders {
		if i > 0 {
			b.write(", ")
		}
		if err := o.col.writeSQL(b); err != nil {
			return err
		}
		b.write(" ")
		b.write(string(o.dir))
	}
	return nil
}

func (q *Query) writeReturning(b *sqlBuilder) error {
	if len(q.returning) == 0 {
		return nil
	}
	b.write(" RETURNING ")
	for i, c := range q.returning {
		if i > 0 {
			b.write(", ")
		}
		if err := c.writeSQL(b); err != nil {
			return err
		}
	}
	return nil
}

// checkWritable rejects fields that have no column to write: computed fields and expression
// fields.
func checkWritable(f ModelField) error {
	if f.IsComputed() {
		return fmt.Errorf("%w: %s", ErrComputedField, f.Name())
	}
	if f.SQLExpression() != "" {
		return fmt.Errorf("%w: %s", ErrExpressionField, f.Name())
	}
	return nil
}

func (q *Query) writeInsert(b *sqlBuilder) error {
	if len(q.joins) > 0 {
		return ErrJoinOnWrite
	}

	provided := make(map[ModelField]any, len(q.values))
	for _, v := range q.values {
		if v.Field == nil || !q.model.containsField(v.Field) {
			return ErrUnknownField
		}
		if err := checkWritable(v.Field); err != nil {
			return err
		}
		provided[v.Field] = v.Value
	}

	var cols []ModelField
	var args []any
	for _, f := range q.model.Fields {
		if f == nil || f.IsComputed() || f.SQLExpression() != "" {
			continue
		}
		val, ok := provided[f]
		if ok {
			if validator, isVal := f.(valueValidator); isVal {
				var err error
				val, err = validator.validateAndNormalize(val)
				if err != nil {
					return err
				}
			}
			cols = append(cols, f)
			args = append(args, val)
			continue
		}
		if f.HasDefault() {
			continue
		}
		if f.IsRequired() {
			return fmt.Errorf("%w: %s", ErrMissingRequired, f.Name())
		}
	}

	b.write("INSERT INTO ")
	b.write(q.model.tableIdent())
	if len(cols) == 0 {
		b.write(" DEFAULT VALUES")
	} else {
		b.write(" (")
		for i, c := range cols {
			if i > 0 {
				b.write(", ")
			}
			b.write(pgx.Identifier{c.Name()}.Sanitize())
		}
		b.write(") VALUES (")
		for i, a := range args {
			if i > 0 {
				b.write(", ")
			}
			sqlType, err := cols[i].SqlType()
			if err != nil {
				return err
			}
			b.writeArg(a, sqlType)
		}
		b.write(")")
	}
	return q.writeReturning(b)
}

func (q *Query) writeUpdate(b *sqlBuilder) error {
	if len(q.joins) > 0 {
		return ErrJoinOnWrite
	}
	if len(q.values) == 0 {
		return ErrEmptyUpdate
	}
	if len(q.wheres) == 0 && !q.allowAll {
		return ErrMissingWhere
	}

	b.write("UPDATE ")
	b.write(q.model.tableIdent())
	b.write(" SET ")
	for i, v := range q.values {
		if v.Field == nil || !q.model.containsField(v.Field) {
			return ErrUnknownField
		}
		if err := checkWritable(v.Field); err != nil {
			return err
		}
		if i > 0 {
			b.write(", ")
		}
		b.write(pgx.Identifier{v.Field.Name()}.Sanitize())
		b.write(" = ")
		sqlType, err := v.Field.SqlType()
		if err != nil {
			return err
		}
		val := v.Value
		if validator, isVal := v.Field.(valueValidator); isVal {
			var err error
			val, err = validator.validateAndNormalize(val)
			if err != nil {
				return err
			}
		}
		b.writeArg(val, sqlType)
	}
	if err := q.writeWhere(b); err != nil {
		return err
	}
	return q.writeReturning(b)
}

func (q *Query) writeDelete(b *sqlBuilder) error {
	if len(q.joins) > 0 {
		return ErrJoinOnWrite
	}
	if len(q.wheres) == 0 && !q.allowAll {
		return ErrMissingWhere
	}

	b.write("DELETE FROM ")
	b.write(q.model.tableIdent())
	if err := q.writeWhere(b); err != nil {
		return err
	}
	return q.writeReturning(b)
}

// Query executes the statement and returns rows.
func (q *Query) Query(ctx context.Context, db DBTX) (pgx.Rows, error) {
	sql, args, err := q.SQL()
	if err != nil {
		return nil, err
	}
	return db.Query(ctx, sql, args...)
}

// QueryRow executes the statement expecting a single row.
func (q *Query) QueryRow(ctx context.Context, db DBTX) (pgx.Row, error) {
	sql, args, err := q.SQL()
	if err != nil {
		return nil, err
	}
	return db.QueryRow(ctx, sql, args...), nil
}

// Exec executes the statement.
func (q *Query) Exec(ctx context.Context, db DBTX) (pgconn.CommandTag, error) {
	sql, args, err := q.SQL()
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return db.Exec(ctx, sql, args...)
}
