package lib

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// Expr is a SQL expression fragment. Only this package can construct values.
type Expr interface {
	writeSQL(b *sqlBuilder) error
}

// ColumnRef is a column that may be pinned to a join alias.
type ColumnRef struct {
	field ModelField
	alias string // empty means resolve against included models
}

func (c ColumnRef) writeSQL(b *sqlBuilder) error {
	col, err := b.resolveColumn(c)
	if err != nil {
		return err
	}
	b.write(col)
	return nil
}

// Col builds a column expression from a model field.
func Col(field ModelField) Expr {
	return ColumnRef{field: field}
}

type binaryExpr struct {
	left  Expr
	op    string
	right Expr
}

func (e binaryExpr) writeSQL(b *sqlBuilder) error {
	if err := e.left.writeSQL(b); err != nil {
		return err
	}
	b.write(" ")
	b.write(e.op)
	b.write(" ")
	return e.right.writeSQL(b)
}

type opExpr struct {
	left  Expr
	op    string
	right Expr
}

func (e opExpr) writeSQL(b *sqlBuilder) error {
	if err := validateOp(e.op); err != nil {
		return err
	}
	if e.left == nil || e.right == nil {
		return fmt.Errorf("%w: nil operand", ErrInvalidOp)
	}
	if err := e.left.writeSQL(b); err != nil {
		return err
	}
	b.write(" ")
	b.write(e.op)
	b.write(" ")
	return e.right.writeSQL(b)
}

// Op builds left op right for Postgres operators such as @>, <=>, or <->.
func Op(left Expr, op string, right Expr) Expr {
	return opExpr{left: left, op: op, right: right}
}

type funcExpr struct {
	name string
	args []Expr
}

func (e funcExpr) writeSQL(b *sqlBuilder) error {
	if err := validateFuncName(e.name); err != nil {
		return err
	}
	b.write(e.name)
	b.write("(")
	for i, arg := range e.args {
		if arg == nil {
			return fmt.Errorf("%w: nil argument", ErrInvalidFunc)
		}
		if i > 0 {
			b.write(", ")
		}
		if err := arg.writeSQL(b); err != nil {
			return err
		}
	}
	b.write(")")
	return nil
}

// Func builds name(args...). name may be schema-qualified (e.g. public.st_dwithin).
func Func(name string, args ...Expr) Expr {
	return funcExpr{name: name, args: args}
}

type castExpr struct {
	expr    Expr
	sqlType SqlType
}

func (e castExpr) writeSQL(b *sqlBuilder) error {
	if e.sqlType == "" {
		return ErrUnknownSqlType
	}
	if e.expr == nil {
		return ErrUnknownSqlType
	}
	if err := e.expr.writeSQL(b); err != nil {
		return err
	}
	b.write("::")
	b.write(string(e.sqlType))
	return nil
}

// Cast builds expr::sqlType.
func Cast(expr Expr, sqlType SqlType) Expr {
	return castExpr{expr: expr, sqlType: sqlType}
}

type unaryExpr struct {
	op   string
	expr Expr
}

func (e unaryExpr) writeSQL(b *sqlBuilder) error {
	b.write(e.op)
	b.write("(")
	if err := e.expr.writeSQL(b); err != nil {
		return err
	}
	b.write(")")
	return nil
}

type nullCheckExpr struct {
	col    Expr
	isNull bool
}

func (e nullCheckExpr) writeSQL(b *sqlBuilder) error {
	if err := e.col.writeSQL(b); err != nil {
		return err
	}
	if e.isNull {
		b.write(" IS NULL")
	} else {
		b.write(" IS NOT NULL")
	}
	return nil
}

type inExpr struct {
	col    Expr
	field  ModelField
	values []any
}

func (e inExpr) writeSQL(b *sqlBuilder) error {
	if len(e.values) == 0 {
		return ErrEmptyIn
	}
	if err := e.col.writeSQL(b); err != nil {
		return err
	}
	sqlType, err := modelFieldSqlType(e.field)
	if err != nil {
		return err
	}
	b.write(" IN (")
	for i, v := range e.values {
		if i > 0 {
			b.write(", ")
		}
		b.writeArg(v, sqlType)
	}
	b.write(")")
	return nil
}

type argExpr struct {
	value any
	field ModelField
}

func (e argExpr) writeSQL(b *sqlBuilder) error {
	sqlType, err := modelFieldSqlType(e.field)
	if err != nil {
		return err
	}
	b.writeArg(e.value, sqlType)
	return nil
}

type argLit struct {
	value   any
	sqlType SqlType
}

func (e argLit) writeSQL(b *sqlBuilder) error {
	b.writeArg(e.value, e.sqlType)
	return nil
}

// Arg binds a value with an optional explicit SqlType cast.
func Arg(value any, sqlType SqlType) Expr {
	return argLit{value: value, sqlType: sqlType}
}

func fieldArg(field ModelField, value any) Expr {
	return argExpr{value: value, field: field}
}

func modelFieldSqlType(field ModelField) (SqlType, error) {
	if field == nil {
		return "", nil
	}
	return field.SqlType()
}

// validateOp allows only PostgreSQL operator characters to prevent SQL injection via Op.
func validateOp(op string) error {
	if op == "" {
		return fmt.Errorf("%w: empty", ErrInvalidOp)
	}
	for _, r := range op {
		switch r {
		case '+', '-', '*', '/', '<', '>', '=', '~', '!', '@', '#', '%', '^', '&', '|', '`', '?':
			continue
		default:
			return fmt.Errorf("%w: %q", ErrInvalidOp, op)
		}
	}
	return nil
}

// validateFuncName ensures each dot-separated segment is an unquoted SQL identifier
// to prevent SQL injection via Func.
func validateFuncName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: empty", ErrInvalidFunc)
	}
	for part := range strings.SplitSeq(name, ".") {
		if part == "" || !isSQLIdent(part) {
			return fmt.Errorf("%w: %q", ErrInvalidFunc, name)
		}
	}
	return nil
}

func isSQLIdent(s string) bool {
	for i, r := range s {
		if i == 0 {
			if r != '_' && !unicode.IsLetter(r) {
				return false
			}
			continue
		}
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

type andExpr struct {
	parts []Expr
}

func (e andExpr) writeSQL(b *sqlBuilder) error {
	return writeJoined(b, " AND ", e.parts)
}

type orExpr struct {
	parts []Expr
}

func (e orExpr) writeSQL(b *sqlBuilder) error {
	return writeJoined(b, " OR ", e.parts)
}

func writeJoined(b *sqlBuilder, sep string, parts []Expr) error {
	if len(parts) == 0 {
		return nil
	}
	if len(parts) == 1 {
		return parts[0].writeSQL(b)
	}
	b.write("(")
	for i, p := range parts {
		if i > 0 {
			b.write(sep)
		}
		if err := p.writeSQL(b); err != nil {
			return err
		}
	}
	b.write(")")
	return nil
}

func colExpr(field ModelField) Expr {
	return Col(field)
}

// Eq builds field = value. A nil value becomes IS NULL.
func Eq(field ModelField, value any) Expr {
	if value == nil {
		return nullCheckExpr{col: colExpr(field), isNull: true}
	}
	return binaryExpr{left: colExpr(field), op: "=", right: fieldArg(field, value)}
}

// NotEq builds field <> value. A nil value becomes IS NOT NULL.
func NotEq(field ModelField, value any) Expr {
	if value == nil {
		return nullCheckExpr{col: colExpr(field), isNull: false}
	}
	return binaryExpr{left: colExpr(field), op: "<>", right: fieldArg(field, value)}
}

// Gt builds field > value.
func Gt(field ModelField, value any) Expr {
	return binaryExpr{left: colExpr(field), op: ">", right: fieldArg(field, value)}
}

// Gte builds field >= value.
func Gte(field ModelField, value any) Expr {
	return binaryExpr{left: colExpr(field), op: ">=", right: fieldArg(field, value)}
}

// Lt builds field < value.
func Lt(field ModelField, value any) Expr {
	return binaryExpr{left: colExpr(field), op: "<", right: fieldArg(field, value)}
}

// Lte builds field <= value.
func Lte(field ModelField, value any) Expr {
	return binaryExpr{left: colExpr(field), op: "<=", right: fieldArg(field, value)}
}

// In builds field IN (...). An empty values slice is an error at SQL time.
func In(field ModelField, values ...any) Expr {
	return inExpr{col: colExpr(field), field: field, values: values}
}

// Like builds field LIKE pattern.
func Like(field ModelField, pattern string) Expr {
	return binaryExpr{left: colExpr(field), op: "LIKE", right: fieldArg(field, pattern)}
}

// ILike builds field ILIKE pattern.
func ILike(field ModelField, pattern string) Expr {
	return binaryExpr{left: colExpr(field), op: "ILIKE", right: fieldArg(field, pattern)}
}

// IsNull builds field IS NULL.
func IsNull(field ModelField) Expr {
	return nullCheckExpr{col: colExpr(field), isNull: true}
}

// IsNotNull builds field IS NOT NULL.
func IsNotNull(field ModelField) Expr {
	return nullCheckExpr{col: colExpr(field), isNull: false}
}

// And combines expressions with AND.
func And(parts ...Expr) Expr {
	return andExpr{parts: parts}
}

// Or combines expressions with OR.
func Or(parts ...Expr) Expr {
	return orExpr{parts: parts}
}

// Not negates an expression.
func Not(expr Expr) Expr {
	return unaryExpr{op: "NOT", expr: expr}
}

type existsExpr struct {
	query *Query
}

func (e existsExpr) writeSQL(b *sqlBuilder) error {
	q := e.query
	if q == nil || q.model == nil {
		return ErrNilModel
	}
	if q.err != nil {
		return q.err
	}
	if q.kind != kindSelect {
		return ErrNotSelect
	}
	if err := q.checkDuplicateFieldNames(); err != nil {
		return err
	}

	b.write("EXISTS (")
	b.pushQueryScope(q)
	defer b.popScope()
	if err := q.writeSelect(b); err != nil {
		return err
	}
	b.write(")")
	return nil
}

// Exists builds EXISTS (query). query must be a SELECT.
// Placeholders continue the outer argument list, and outer columns stay
// visible so the subquery can correlate.
func Exists(query *Query) Expr {
	return existsExpr{query: query}
}

// Direction is ASC or DESC for OrderBy.
type Direction string

const (
	// Asc orders rows in ascending order.
	Asc Direction = "ASC"
	// Desc orders rows in descending order.
	Desc Direction = "DESC"
)

type sqlBuilder struct {
	buf    strings.Builder
	args   []any
	frames [][]modelScope // outermost first; the last frame is the current query
}

type modelScope struct {
	model *Model
	alias string // empty means use fully-qualified table, no AS
}

func (b *sqlBuilder) write(s string) {
	b.buf.WriteString(s)
}

func (b *sqlBuilder) writeArg(v any, sqlType SqlType) {
	b.args = append(b.args, v)
	fmt.Fprintf(&b.buf, "$%d", len(b.args))
	if sqlType != "" {
		b.write("::")
		b.write(string(sqlType))
	}
}

func (b *sqlBuilder) pushQueryScope(q *Query) {
	frame := make([]modelScope, 0, 1+len(q.joins))
	frame = append(frame, modelScope{model: q.model, alias: ""})
	for _, j := range q.joins {
		frame = append(frame, modelScope{model: j.model, alias: j.alias})
	}
	b.frames = append(b.frames, frame)
}

func (b *sqlBuilder) popScope() {
	b.frames = b.frames[:len(b.frames)-1]
}

func (b *sqlBuilder) resolveColumn(c ColumnRef) (string, error) {
	if c.field == nil {
		return "", ErrUnknownField
	}
	if c.field.IsComputed() {
		return "", fmt.Errorf("%w: %s", ErrComputedField, c.field.Name())
	}
	for _, v := range slices.Backward(b.frames) {
		col, found, err := resolveInFrame(v, c)
		if err != nil {
			return "", err
		}
		if found {
			return col, nil
		}
	}
	return "", ErrUnknownField
}

// resolveInFrame looks up c in one query's FROM/JOIN list.
// An alias that exists in this frame is final: a missing field does not fall
// through to an outer query that happens to reuse the alias.
func resolveInFrame(scopes []modelScope, c ColumnRef) (string, bool, error) {
	if c.alias != "" {
		for _, s := range scopes {
			if s.alias == c.alias {
				if !s.model.containsField(c.field) {
					return "", false, ErrUnknownField
				}
				if c.field.SQLExpression() != "" {
					return "", false, ErrExpressionJoin
				}
				return pgx.Identifier{c.alias, c.field.Name()}.Sanitize(), true, nil
			}
		}
		return "", false, nil
	}

	var match *modelScope
	for i := range scopes {
		s := &scopes[i]
		if s.model.containsField(c.field) {
			if match != nil {
				return "", false, ErrAmbiguousField
			}
			match = s
		}
	}
	if match == nil {
		return "", false, nil
	}
	if expr := c.field.SQLExpression(); expr != "" {
		if match.alias != "" {
			return "", false, ErrExpressionJoin
		}
		return "(" + expr + ")", true, nil
	}
	if match.alias != "" {
		return pgx.Identifier{match.alias, c.field.Name()}.Sanitize(), true, nil
	}
	if match.model.Schema != "" {
		return pgx.Identifier{match.model.Schema, match.model.Table, c.field.Name()}.Sanitize(), true, nil
	}
	return pgx.Identifier{match.model.Table, c.field.Name()}.Sanitize(), true, nil
}

func (b *sqlBuilder) String() string {
	return b.buf.String()
}
