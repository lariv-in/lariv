package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/grindlemire/go-lucene"
	"github.com/grindlemire/go-lucene/pkg/lucene/expr"
)

// jsonIdent matches a jsonpath key that does not need quotes.
var jsonIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// fuzzyThreshold is the word_similarity cutoff for a bare term. It matches
// lariv-core's WORD_SIMILARITY_THRESHOLD.
const fuzzyThreshold = 0.25

// EvaluateLucene parses query and returns a predicate for Where.
//
// Text modes on string terms:
//   - title:hello, title:"hello world": fuzzy (pg_trgm word_similarity, or a LIKE substring).
//   - title:hel*, title:h?llo: case-insensitive wildcard LIKE.
//   - title:hello~ or title:hello~1: exact, case-insensitive.
//   - title:hello~N for N >= 2: fuzzy with the threshold scaled by N.
//
// Bare terms use DefaultSearchField. A relation path becomes EXISTS, and a JSON
// path becomes column @? jsonpath. go-lucene's Postgres driver is not used: it
// renders JSON with ->> and its own placeholders.
//
// A query on a computed field needs the database, so EvaluateLucene rejects it with
// ErrComputedQuery. Use EvaluateLuceneQuery for those.
func (m *Model) EvaluateLucene(query string) (Expr, error) {
	return m.evaluateLucene(nil, query)
}

// EvaluateLuceneQuery is EvaluateLucene for a model whose computed fields have Compute. For a
// computed field it reads the model's rows from q, evaluates the field in Go, and returns the
// matching ids as an IN list. Compute must not query q.
func (m *Model) EvaluateLuceneQuery(ctx context.Context, q DBTX, query string) (Expr, error) {
	return m.evaluateLucene(&luceneEnv{ctx: ctx, q: q, model: m}, query)
}

func (m *Model) evaluateLucene(env *luceneEnv, query string) (Expr, error) {
	view, err := m.luceneView()
	if err != nil {
		return nil, err
	}
	jsonCols, err := view.jsonColumnNames()
	if err != nil {
		return nil, err
	}
	var opts []lucene.Opt
	if view.DefaultSearchField != "" {
		opts = append(opts, lucene.WithDefaultField(view.DefaultSearchField))
	}
	if len(jsonCols) > 0 {
		opts = append(opts, lucene.WithJSONFields(jsonCols...))
	}
	normalized, err := normalizeJSONBrackets(query)
	if err != nil {
		return nil, err
	}
	ast, err := lucene.Parse(normalized, opts...)
	if err != nil {
		return nil, err
	}
	if ast == nil {
		return nil, fmt.Errorf("%w: empty lucene expression", ErrUnknownField)
	}
	return view.rewrite(env, ast)
}

func (m *Model) jsonColumnNames() ([]string, error) {
	var names []string
	for _, f := range m.Fields {
		if f == nil {
			continue
		}
		name := f.Name()
		if name == "" || strings.Contains(name, ".") {
			continue
		}
		ok, err := isJSONField(f)
		if err != nil {
			return nil, err
		}
		if ok {
			names = append(names, name)
		}
	}
	return names, nil
}

func isJSONField(f ModelField) (bool, error) {
	t, err := f.SqlType()
	if err != nil {
		if errors.Is(err, ErrUnknownSqlType) {
			return false, nil
		}
		return false, err
	}
	return t == "json" || t == "jsonb", nil
}

func (m *Model) rewrite(env *luceneEnv, e *expr.Expression) (Expr, error) {
	if e == nil {
		return nil, fmt.Errorf("pgdb: malformed lucene expression")
	}
	switch e.Op {
	case expr.And, expr.Or:
		left, err := childExpr(e.Left)
		if err != nil {
			return nil, err
		}
		right, err := childExpr(e.Right)
		if err != nil {
			return nil, err
		}
		l, err := m.rewrite(env, left)
		if err != nil {
			return nil, err
		}
		r, err := m.rewrite(env, right)
		if err != nil {
			return nil, err
		}
		if e.Op == expr.And {
			return And(l, r), nil
		}
		return Or(l, r), nil
	case expr.Not, expr.MustNot:
		inner, err := childExpr(e.Left)
		if err != nil {
			return nil, err
		}
		rewritten, err := m.rewrite(env, inner)
		if err != nil {
			return nil, err
		}
		return Not(rewritten), nil
	case expr.Must:
		inner, err := childExpr(e.Left)
		if err != nil {
			return nil, err
		}
		return m.rewrite(env, inner)
	case expr.Equals, expr.Like, expr.In, expr.Range, expr.Greater, expr.Less, expr.GreaterEq, expr.LessEq:
		return m.compare(env, e)
	case expr.Fuzzy:
		return m.rewriteFuzzy(env, e)
	case expr.Literal, expr.Wild, expr.Regexp, expr.Null:
		return nil, ErrUnknownField
	default:
		return nil, fmt.Errorf("pgdb: unsupported lucene operator %s", e.Op)
	}
}

// rewriteFuzzy handles the postfix ~. go-lucene may wrap the whole field
// comparison in Fuzzy, so the distance is moved onto the term, where compare
// reads it.
func (m *Model) rewriteFuzzy(env *luceneEnv, e *expr.Expression) (Expr, error) {
	inner, err := childExpr(e.Left)
	if err != nil {
		return nil, err
	}
	switch inner.Op {
	case expr.Literal:
		// A term with no field, such as hello~ with no default field.
		return nil, ErrUnknownField
	case expr.Equals:
	default:
		return nil, fmt.Errorf("pgdb: ~ cannot apply to %s", inner.Op)
	}
	d, err := fuzzyDistanceOf(e)
	if err != nil {
		return nil, err
	}
	cp := *inner
	cp.Right = expr.FUZZY(inner.Right, d)
	return m.compare(env, &cp)
}

// fuzzyDistanceOf returns N for ~N, or 1 for a bare ~. go-lucene keeps the
// distance unexported but writes it to JSON when it is not 1, so a bare ~ and
// ~1 both read as 1.
func fuzzyDistanceOf(e *expr.Expression) (int, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return 0, err
	}
	var d struct {
		Distance *int `json:"distance"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return 0, err
	}
	if d.Distance == nil {
		return 1, nil
	}
	return *d.Distance, nil
}

// fuzzyThresholdFor returns the word_similarity cutoff for ~N. Larger N loosens
// the cutoff. The formula is an approximation of edit distance, not a count.
func fuzzyThresholdFor(distance int) float64 {
	if distance <= 1 {
		return fuzzyThreshold
	}
	return fuzzyThreshold / float64(distance)
}

func childExpr(in any) (*expr.Expression, error) {
	e, ok := in.(*expr.Expression)
	if !ok || e == nil {
		return nil, fmt.Errorf("pgdb: malformed lucene expression")
	}
	return e, nil
}

type luceneTarget struct {
	field ModelField
	path  []string
	local ModelField
	rel   Relation
	sub   string
	kind  targetKind
}

type targetKind int

const (
	targetColumn targetKind = iota
	targetJSON
	targetRelation
)

func (m *Model) compare(env *luceneEnv, e *expr.Expression) (Expr, error) {
	if e.Left == nil {
		return nil, ErrUnknownField
	}
	target, err := m.resolve(e.Left)
	if err != nil {
		return nil, err
	}
	switch target.kind {
	case targetColumn:
		if target.field.IsComputed() {
			return computedCompare(env, target.field, e)
		}
		if isJSON, err := isJSONField(target.field); err != nil {
			return nil, err
		} else if isJSON {
			return jsonCompare(target.field, nil, e)
		}
		return plainCompare(target.field, e)
	case targetJSON:
		return jsonCompare(target.field, target.path, e)
	case targetRelation:
		links := target.rel.Links(target.local)
		if len(links) == 0 || links[len(links)-1].Model == nil {
			return nil, ErrUnknownRelation
		}
		remote, err := links[len(links)-1].Model.luceneView()
		if err != nil {
			return nil, err
		}
		// A computed field on the related model has no id set on this model, so it cannot be
		// evaluated here. The nil env makes that case fail with ErrComputedQuery.
		pred, err := remote.compare(nil, retarget(e, target.sub))
		if err != nil {
			return nil, err
		}
		return existsQuery(target.local, target.rel, pred)
	default:
		return nil, fmt.Errorf("pgdb: unknown lucene target")
	}
}

func retarget(e *expr.Expression, column string) *expr.Expression {
	cp := *e
	cp.Left = expr.Lit(expr.Column(column))
	return &cp
}

func (m *Model) resolve(left any) (luceneTarget, error) {
	col, path, err := leftColumn(left)
	if err != nil {
		return luceneTarget{}, err
	}
	if path != nil {
		field, ok := m.Field(string(path.Column))
		if !ok {
			return luceneTarget{}, fmt.Errorf("%w: %s", ErrUnknownField, path.Column)
		}
		if err := validateSegments(path.Path); err != nil {
			return luceneTarget{}, err
		}
		return luceneTarget{kind: targetJSON, field: field, path: path.Path}, nil
	}

	name := string(col)
	if field, ok := m.Field(name); ok {
		return luceneTarget{kind: targetColumn, field: field}, nil
	}
	if _, rel, err := m.relation(name); err != nil {
		return luceneTarget{}, err
	} else if rel != nil {
		return luceneTarget{}, fmt.Errorf("%w: relation %s requires a field", ErrUnknownField, name)
	}

	base, rest, dotted := strings.Cut(name, ".")
	if !dotted || rest == "" {
		return luceneTarget{}, fmt.Errorf("%w: %s", ErrUnknownField, name)
	}
	if _, isCol := m.Field(base); !isCol {
		local, rel, err := m.relation(base)
		if err != nil {
			return luceneTarget{}, err
		}
		if rel != nil {
			return luceneTarget{kind: targetRelation, local: local, rel: rel, sub: rest}, nil
		}
	}
	field, ok := m.Field(base)
	if !ok {
		return luceneTarget{}, fmt.Errorf("%w: %s", ErrUnknownField, name)
	}
	isJSON, err := isJSONField(field)
	if err != nil {
		return luceneTarget{}, err
	}
	if !isJSON {
		return luceneTarget{}, fmt.Errorf("%w: %s", ErrUnknownField, name)
	}
	segs := strings.Split(rest, ".")
	if err := validateSegments(segs); err != nil {
		return luceneTarget{}, err
	}
	return luceneTarget{kind: targetJSON, field: field, path: segs}, nil
}

func leftColumn(left any) (expr.Column, *expr.JSONPath, error) {
	if e, ok := left.(*expr.Expression); ok && e != nil {
		if e.Op != expr.Literal {
			return "", nil, fmt.Errorf("pgdb: lucene field must be a column")
		}
		left = e.Left
	}
	switch v := left.(type) {
	case expr.Column:
		return v, nil, nil
	case expr.JSONPath:
		if err := v.Validate(); err != nil {
			return "", nil, err
		}
		path := v
		return "", &path, nil
	case string:
		return expr.Column(v), nil, nil
	default:
		return "", nil, fmt.Errorf("pgdb: lucene field must be a column")
	}
}

func (m *Model) relation(name string) (ModelField, Relation, error) {
	var (
		local ModelField
		rel   Relation
		found bool
	)
	for _, f := range m.Fields {
		if f == nil {
			continue
		}
		for _, c := range f.Constraints() {
			r, ok := c.(Relation)
			if !ok || r == nil || r.Name() != name {
				continue
			}
			if found {
				return nil, nil, fmt.Errorf("%w: %s", ErrAmbiguousField, name)
			}
			local = f
			rel = r
			found = true
		}
	}
	if !found {
		return nil, nil, nil
	}
	return local, rel, nil
}

func existsQuery(local ModelField, rel Relation, pred Expr) (Expr, error) {
	if local == nil || rel == nil || pred == nil || rel.Name() == "" {
		return nil, ErrUnknownRelation
	}
	links := rel.Links(local)
	if len(links) == 0 || links[0].Model == nil || links[0].Right == nil {
		return nil, ErrUnknownRelation
	}
	if !links[0].Model.containsField(links[0].Right) {
		return nil, fmt.Errorf("%w: %s", ErrUnknownField, links[0].Right.Name())
	}
	sub := links[0].Model.Select(links[0].Right)
	if sub.err != nil {
		return nil, sub.err
	}
	sub.Where(Op(Col(local), "=", Col(links[0].Right)))

	stepAlias := ""
	for i := 1; i < len(links); i++ {
		link := links[i]
		if link.Model == nil || link.Left == nil || link.Right == nil {
			return nil, ErrUnknownRelation
		}
		if !link.Model.containsField(link.Right) {
			return nil, fmt.Errorf("%w: %s", ErrUnknownField, link.Right.Name())
		}
		alias := rel.Name()
		if i < len(links)-1 {
			alias = rel.Name() + "__through"
		}
		if _, exists := sub.aliases[alias]; exists {
			return nil, fmt.Errorf("%w: %s", ErrRepeatedAlias, alias)
		}
		sub.joins = append(sub.joins, joinClause{
			leftAlias:  stepAlias,
			leftField:  link.Left,
			model:      link.Model,
			rightField: link.Right,
			alias:      alias,
		})
		sub.aliases[alias] = link.Model
		stepAlias = alias
	}
	sub.Where(pred)
	return Exists(sub), nil
}

// term is one value on the right of a comparison.
type term struct {
	kind expr.Operator
	val  any
	text string
	// distance is the N in ~N for a Fuzzy term. A bare ~ is 1, and so is ~1.
	distance int
}

func termOf(in any) (term, error) {
	if in == nil {
		return term{kind: expr.Null}, nil
	}
	e, ok := in.(*expr.Expression)
	if !ok {
		if _, isCol := in.(expr.Column); isCol {
			return term{}, fmt.Errorf("pgdb: unsupported lucene value")
		}
		if _, isPath := in.(expr.JSONPath); isPath {
			return term{}, fmt.Errorf("pgdb: unsupported lucene value")
		}
		return term{kind: expr.Literal, val: in}, nil
	}
	if e == nil {
		return term{kind: expr.Null}, nil
	}
	switch e.Op {
	case expr.Null:
		return term{kind: expr.Null}, nil
	case expr.Literal:
		switch e.Left.(type) {
		case expr.Column, expr.JSONPath, nil:
			return term{}, fmt.Errorf("pgdb: unsupported lucene value")
		}
		return term{kind: expr.Literal, val: e.Left, text: e.NumberText()}, nil
	case expr.Wild:
		s, ok := e.Left.(string)
		if !ok {
			return term{}, fmt.Errorf("pgdb: lucene wildcard must be a string")
		}
		return term{kind: expr.Wild, val: s}, nil
	case expr.Regexp:
		s, ok := e.Left.(string)
		if !ok {
			return term{}, fmt.Errorf("pgdb: lucene regexp must be a string")
		}
		return term{kind: expr.Regexp, val: s}, nil
	case expr.Fuzzy:
		inner, ok := e.Left.(*expr.Expression)
		if !ok || inner == nil || inner.Op != expr.Literal {
			return term{}, fmt.Errorf("pgdb: ~ applies only to a single term")
		}
		s, ok := inner.Left.(string)
		if !ok {
			return term{}, fmt.Errorf("pgdb: ~ applies only to a text term")
		}
		d, err := fuzzyDistanceOf(e)
		if err != nil {
			return term{}, err
		}
		return term{kind: expr.Fuzzy, val: s, distance: d}, nil
	default:
		return term{}, fmt.Errorf("pgdb: unsupported lucene value %s", e.Op)
	}
}

// textExpr renders a string term on a plain column. A bare string is fuzzy, a
// wildcard is LIKE, a regex is ~, and a ~ term is exact (N = 1) or fuzzy (N >= 2).
func textExpr(field ModelField, t term) (Expr, error) {
	s, err := termString(t)
	if err != nil {
		return nil, err
	}
	if usesSubstringSearch(field) {
		switch t.kind {
		case expr.Wild:
			return ilikeText(field, likePattern(s)), nil
		case expr.Literal:
			return ilikeText(field, "%"+escapeLike(s)+"%"), nil
		case expr.Fuzzy:
			if t.distance > 1 {
				return ilikeText(field, "%"+escapeLike(s)+"%"), nil
			}
		}
	}
	switch t.kind {
	case expr.Wild:
		return binaryExpr{left: Func("LOWER", Col(field)), op: "LIKE", right: Arg(likePattern(s), "text")}, nil
	case expr.Regexp:
		return binaryExpr{left: Col(field), op: "~", right: fieldArg(field, stripRegexp(s))}, nil
	case expr.Fuzzy:
		if t.distance <= 1 {
			return exactText(field, s), nil
		}
		return fuzzyText(field, s, fuzzyThresholdFor(t.distance)), nil
	case expr.Literal:
		return fuzzyText(field, s, fuzzyThreshold), nil
	default:
		return nil, fmt.Errorf("pgdb: unsupported text term %s", t.kind)
	}
}

// usesSubstringSearch reports whether field opted out of trigram matching.
func usesSubstringSearch(field ModelField) bool {
	f, ok := field.(interface{ usesSubstringSearch() bool })
	return ok && f.usesSubstringSearch()
}

// ilikeText is a case-insensitive LIKE on the column, with pattern already escaped.
func ilikeText(field ModelField, pattern string) Expr {
	return binaryExpr{left: Col(field), op: "ILIKE", right: Arg(pattern, "text")}
}

// exactText is case-insensitive equality.
func exactText(field ModelField, s string) Expr {
	return Op(Func("LOWER", Col(field)), "=", Func("LOWER", Arg(s, "text")))
}

// fuzzyText matches when word_similarity reaches threshold, or when the value
// contains the text. The LIKE keeps short queries matching, as in lariv-core.
func fuzzyText(field ModelField, s string, threshold float64) Expr {
	needle := strings.ToLower(s)
	return Or(
		Op(Func("word_similarity", Arg(needle, "text"), Func("LOWER", Col(field))), ">=", Arg(threshold, "real")),
		binaryExpr{left: Func("LOWER", Col(field)), op: "LIKE", right: Arg("%"+escapeLike(needle)+"%", "text")},
	)
}

func plainCompare(field ModelField, e *expr.Expression) (Expr, error) {
	switch e.Op {
	case expr.Range:
		boundary, err := rangeBoundary(e.Right)
		if err != nil {
			return nil, err
		}
		return plainRange(field, boundary)
	case expr.In:
		return plainIn(field, e.Right)
	default:
		t, err := termOf(e.Right)
		if err != nil {
			return nil, err
		}
		return plainTerm(field, e.Op, binarySizeTerm(field, t))
	}
}

// binarySizeTerm turns a literal compared with a BinarySize field into its byte
// count, so the comparison runs on the bigint column. Other terms, and literals
// that do not parse, are returned unchanged.
func binarySizeTerm(field ModelField, t term) term {
	if t.kind != expr.Literal || !isBinarySizeField(field) {
		return t
	}
	n, ok := parseBinarySizeLiteral(t.val)
	if !ok {
		return t
	}
	return term{kind: expr.Literal, val: n}
}

func plainTerm(field ModelField, op expr.Operator, t term) (Expr, error) {
	switch t.kind {
	case expr.Null:
		if op != expr.Equals {
			return nil, fmt.Errorf("pgdb: comparison operator %s cannot be used with null", op)
		}
		return IsNull(field), nil
	case expr.Wild, expr.Regexp, expr.Fuzzy:
		return textExpr(field, t)
	case expr.Literal:
		if isTextField(field) {
			if s, isStr := t.val.(string); isStr {
				if op == expr.Equals {
					return textExpr(field, term{kind: expr.Literal, val: s})
				}
			} else if s, ok := numericLiteralText(t); ok {
				// Preserve raw text for unquoted numeric tokens (e.g. pincode 1, 504, or 00123) on text columns.
				// go-lucene's NumberText() is empty when a number prints canonically (e.g. 1, 504, or 504273).
				if op == expr.Equals {
					return textExpr(field, term{kind: expr.Literal, val: s, text: s})
				}
				t.val = s
			}
		}
	}
	switch op {
	case expr.Equals:
		return Eq(field, t.val), nil
	case expr.Greater:
		return Gt(field, t.val), nil
	case expr.GreaterEq:
		return Gte(field, t.val), nil
	case expr.Less:
		return Lt(field, t.val), nil
	case expr.LessEq:
		return Lte(field, t.val), nil
	default:
		return nil, fmt.Errorf("pgdb: unsupported lucene operator %s", op)
	}
}

// numericLiteralText formats a numeric literal term as text, preserving raw NumberText when set.
func numericLiteralText(t term) (string, bool) {
	if t.text != "" {
		return t.text, true
	}
	switch v := t.val.(type) {
	case int:
		return strconv.Itoa(v), true
	case int8:
		return strconv.FormatInt(int64(v), 10), true
	case int16:
		return strconv.FormatInt(int64(v), 10), true
	case int32:
		return strconv.FormatInt(int64(v), 10), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case uint:
		return strconv.FormatUint(uint64(v), 10), true
	case uint8:
		return strconv.FormatUint(uint64(v), 10), true
	case uint16:
		return strconv.FormatUint(uint64(v), 10), true
	case uint32:
		return strconv.FormatUint(uint64(v), 10), true
	case uint64:
		return strconv.FormatUint(v, 10), true
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	default:
		return "", false
	}
}

// isTextField reports whether field holds text, so a string term gets text matching. A field
// with no known or empty type is treated as text, as before. Other types get a typed comparison,
// so Postgres parses the string, as it does for true on a boolean or a date on a timestamptz.
func isTextField(field ModelField) bool {
	t, err := field.SqlType()
	if err != nil || t == "" {
		return true
	}
	switch s := strings.ToLower(string(t)); {
	case s == "text", strings.HasPrefix(s, "varchar"), strings.HasPrefix(s, "character"), s == "citext":
		return true
	default:
		return false
	}
}

func plainIn(field ModelField, right any) (Expr, error) {
	items, err := inItems(right)
	if err != nil {
		return nil, err
	}
	var values []any
	var parts []Expr
	nulls := 0
	for _, item := range items {
		t, err := termOf(item)
		if err != nil {
			return nil, err
		}
		t = binarySizeTerm(field, t)
		switch t.kind {
		case expr.Null:
			nulls++
		case expr.Literal:
			if isTextField(field) {
				if s, isStr := t.val.(string); isStr {
					p, err := textExpr(field, term{kind: expr.Literal, val: s})
					if err != nil {
						return nil, err
					}
					parts = append(parts, p)
					continue
				}
				if s, ok := numericLiteralText(t); ok {
					p, err := textExpr(field, term{kind: expr.Literal, val: s, text: s})
					if err != nil {
						return nil, err
					}
					parts = append(parts, p)
					continue
				}
			}
			values = append(values, t.val)
		default:
			return nil, fmt.Errorf("pgdb: IN list item must be a value")
		}
	}
	if len(values) > 0 {
		parts = append(parts, In(field, values...))
	}
	if nulls > 0 {
		parts = append(parts, IsNull(field))
	}
	if len(parts) == 0 {
		return nil, ErrEmptyIn
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	return Or(parts...), nil
}

func plainRange(field ModelField, boundary *expr.RangeBoundary) (Expr, error) {
	lo, loOpen, err := boundTerm(boundary.Min)
	if err != nil {
		return nil, err
	}
	hi, hiOpen, err := boundTerm(boundary.Max)
	if err != nil {
		return nil, err
	}
	lo = binarySizeTerm(field, lo)
	hi = binarySizeTerm(field, hi)
	if isTextField(field) {
		if !loOpen {
			if s, ok := numericLiteralText(lo); ok {
				lo.val = s
			}
		}
		if !hiOpen {
			if s, ok := numericLiteralText(hi); ok {
				hi.val = s
			}
		}
	}
	if loOpen && hiOpen {
		return Or(IsNull(field), IsNotNull(field)), nil
	}
	if loOpen {
		if boundary.Inclusive {
			return Lte(field, hi.val), nil
		}
		return Lt(field, hi.val), nil
	}
	if hiOpen {
		if boundary.Inclusive {
			return Gte(field, lo.val), nil
		}
		return Gt(field, lo.val), nil
	}
	if boundary.Inclusive {
		return And(Gte(field, lo.val), Lte(field, hi.val)), nil
	}
	return And(Gt(field, lo.val), Lt(field, hi.val)), nil
}

func jsonCompare(field ModelField, path []string, e *expr.Expression) (Expr, error) {
	switch e.Op {
	case expr.Range:
		boundary, err := rangeBoundary(e.Right)
		if err != nil {
			return nil, err
		}
		return jsonRange(field, path, boundary)
	case expr.In:
		return jsonIn(field, path, e.Right)
	default:
		t, err := termOf(e.Right)
		if err != nil {
			return nil, err
		}
		return jsonTerm(field, path, e.Op, t)
	}
}

func jsonTerm(field ModelField, path []string, op expr.Operator, t term) (Expr, error) {
	if t.kind == expr.Null {
		if op != expr.Equals {
			return nil, fmt.Errorf("pgdb: comparison operator %s cannot be used with null", op)
		}
		return Not(jsonProbe(field, jsonPath(path, ""))), nil
	}
	if len(path) == 0 && op == expr.Equals && t.kind == expr.Literal {
		if _, isBool := t.val.(bool); !isBool {
			s, isStr := t.val.(string)
			if !isStr {
				var err error
				s, err = formatJSONValue(t)
				if err != nil {
					return nil, err
				}
			}
			filter := "@ like_regex " + jsonQuote(regexp.QuoteMeta(s)) + ` flag "i"`
			return jsonProbe(field, jsonPath(path, filter)), nil
		}
	}
	filter, err := jsonFilter(op, t)
	if err != nil {
		return nil, err
	}
	return jsonProbe(field, jsonPath(path, filter)), nil
}

// jsonFilter returns the jsonpath filter for one term. An empty filter means
// the key only has to exist, which is a bare * wildcard.
//
// Text is case-insensitive, as like_regex with flag "i". Exact (~) anchors the
// regex. A bare term and ~N (N >= 2) match a substring, since jsonpath has no
// similarity operator.
func jsonFilter(op expr.Operator, t term) (string, error) {
	switch t.kind {
	case expr.Wild:
		pattern, err := termString(t)
		if err != nil {
			return "", err
		}
		if pattern == "*" {
			return "", nil
		}
		return "@ like_regex " + jsonQuote(wildcardToRegex(pattern)) + ` flag "i"`, nil
	case expr.Regexp:
		pattern, err := termString(t)
		if err != nil {
			return "", err
		}
		return "@ like_regex " + jsonQuote(stripRegexp(pattern)), nil
	case expr.Fuzzy:
		s, err := termString(t)
		if err != nil {
			return "", err
		}
		if t.distance <= 1 {
			return "@ like_regex " + jsonQuote("^"+regexp.QuoteMeta(s)+"$") + ` flag "i"`, nil
		}
		return "@ like_regex " + jsonQuote(regexp.QuoteMeta(s)) + ` flag "i"`, nil
	case expr.Literal:
		if s, isStr := t.val.(string); isStr && op == expr.Equals {
			return "@ like_regex " + jsonQuote(regexp.QuoteMeta(s)) + ` flag "i"`, nil
		}
	}
	symbol, err := cmpSymbol(op)
	if err != nil {
		return "", err
	}
	lit, err := formatJSONValue(t)
	if err != nil {
		return "", err
	}
	return "@ " + symbol + " " + lit, nil
}

func jsonIn(field ModelField, path []string, right any) (Expr, error) {
	items, err := inItems(right)
	if err != nil {
		return nil, err
	}
	var checks []string
	nulls := 0
	for _, item := range items {
		t, err := termOf(item)
		if err != nil {
			return nil, err
		}
		switch t.kind {
		case expr.Null:
			nulls++
		case expr.Literal:
			check, err := jsonFilter(expr.Equals, t)
			if err != nil {
				return nil, err
			}
			checks = append(checks, check)
		default:
			return nil, fmt.Errorf("pgdb: IN list item must be a value")
		}
	}
	var parts []Expr
	if len(checks) > 0 {
		parts = append(parts, jsonProbe(field, jsonPath(path, strings.Join(checks, " || "))))
	}
	if nulls > 0 {
		parts = append(parts, Not(jsonProbe(field, jsonPath(path, ""))))
	}
	if len(parts) == 0 {
		return nil, ErrEmptyIn
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	return Or(parts...), nil
}

func jsonRange(field ModelField, path []string, boundary *expr.RangeBoundary) (Expr, error) {
	lo, loOpen, err := boundTerm(boundary.Min)
	if err != nil {
		return nil, err
	}
	hi, hiOpen, err := boundTerm(boundary.Max)
	if err != nil {
		return nil, err
	}
	if loOpen && hiOpen {
		return jsonProbe(field, jsonPath(path, "")), nil
	}
	loSym := ">"
	hiSym := "<"
	if boundary.Inclusive {
		loSym = ">="
		hiSym = "<="
	}
	var filter string
	switch {
	case loOpen:
		lit, err := formatJSONValue(hi)
		if err != nil {
			return nil, err
		}
		filter = "@ " + hiSym + " " + lit
	case hiOpen:
		lit, err := formatJSONValue(lo)
		if err != nil {
			return nil, err
		}
		filter = "@ " + loSym + " " + lit
	default:
		loLit, err := formatJSONValue(lo)
		if err != nil {
			return nil, err
		}
		hiLit, err := formatJSONValue(hi)
		if err != nil {
			return nil, err
		}
		filter = "@ " + loSym + " " + loLit + " && @ " + hiSym + " " + hiLit
	}
	return jsonProbe(field, jsonPath(path, filter)), nil
}

func jsonProbe(field ModelField, path string) Expr {
	return Op(Col(field), "@?", Arg(path, "jsonpath"))
}

func rangeBoundary(right any) (*expr.RangeBoundary, error) {
	switch b := right.(type) {
	case *expr.RangeBoundary:
		if b == nil {
			return nil, fmt.Errorf("pgdb: malformed lucene range")
		}
		return b, nil
	case expr.RangeBoundary:
		return &b, nil
	default:
		return nil, fmt.Errorf("pgdb: malformed lucene range")
	}
}

func boundTerm(bound any) (term, bool, error) {
	e, ok := bound.(*expr.Expression)
	if !ok || e == nil {
		if bound == nil {
			return term{}, false, fmt.Errorf("pgdb: a range bound is missing")
		}
		return term{kind: expr.Literal, val: bound}, false, nil
	}
	switch e.Op {
	case expr.Null:
		return term{}, false, fmt.Errorf("pgdb: null is not allowed as a range bound")
	case expr.Wild:
		s, ok := e.Left.(string)
		if !ok {
			return term{}, false, fmt.Errorf("pgdb: a range bound is missing")
		}
		if s == "*" {
			return term{}, true, nil
		}
		return term{kind: expr.Literal, val: unescapeWild(s)}, false, nil
	case expr.Literal, expr.Regexp:
		if e.Left == nil {
			return term{}, false, fmt.Errorf("pgdb: a range bound is missing")
		}
		text := ""
		if e.Op == expr.Literal {
			text = e.NumberText()
		}
		return term{kind: expr.Literal, val: e.Left, text: text}, false, nil
	default:
		return term{}, false, fmt.Errorf("pgdb: range bound must be a single term")
	}
}

func inItems(right any) ([]*expr.Expression, error) {
	list, ok := right.(*expr.Expression)
	if !ok || list == nil || list.Op != expr.List {
		return nil, fmt.Errorf("pgdb: malformed lucene IN list")
	}
	items, ok := list.Left.([]*expr.Expression)
	if !ok {
		return nil, fmt.Errorf("pgdb: malformed lucene IN list")
	}
	return items, nil
}

func termString(t term) (string, error) {
	s, ok := t.val.(string)
	if !ok {
		return "", fmt.Errorf("pgdb: lucene pattern must be a string")
	}
	return s, nil
}

func formatJSONValue(t term) (string, error) {
	if t.kind == expr.Null {
		return "", fmt.Errorf("pgdb: null is not allowed in this jsonpath comparison")
	}
	if t.text != "" {
		return t.text, nil
	}
	switch v := t.val.(type) {
	case string:
		return jsonQuote(v), nil
	case bool:
		if v {
			return "true", nil
		}
		return "false", nil
	case int:
		return strconv.Itoa(v), nil
	case int8:
		return strconv.FormatInt(int64(v), 10), nil
	case int16:
		return strconv.FormatInt(int64(v), 10), nil
	case int32:
		return strconv.FormatInt(int64(v), 10), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case uint:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint64:
		return strconv.FormatUint(v, 10), nil
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32), nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	default:
		return "", fmt.Errorf("pgdb: unsupported jsonpath value %T", t.val)
	}
}

func cmpSymbol(op expr.Operator) (string, error) {
	switch op {
	case expr.Equals:
		return "==", nil
	case expr.Greater:
		return ">", nil
	case expr.GreaterEq:
		return ">=", nil
	case expr.Less:
		return "<", nil
	case expr.LessEq:
		return "<=", nil
	default:
		return "", fmt.Errorf("pgdb: unsupported lucene operator %s", op)
	}
}

func jsonPath(segs []string, filter string) string {
	var b strings.Builder
	b.WriteByte('$')
	if len(segs) == 0 {
		if filter != "" {
			b.WriteString(".** ? (")
			b.WriteString(filter)
			b.WriteByte(')')
		}
		return b.String()
	}
	for _, seg := range segs {
		if seg == "__arr_any" {
			b.WriteString("[*]")
			continue
		}
		if idx, ok := strings.CutPrefix(seg, "__arr_"); ok {
			b.WriteByte('[')
			b.WriteString(idx)
			b.WriteByte(']')
			continue
		}
		b.WriteByte('.')
		if jsonIdent.MatchString(seg) {
			b.WriteString(seg)
			continue
		}
		b.WriteByte('"')
		b.WriteString(seg)
		b.WriteByte('"')
	}
	if filter != "" {
		b.WriteString(" ? (")
		b.WriteString(filter)
		b.WriteByte(')')
	}
	return b.String()
}

func isJSONIdentChar(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// normalizeJSONBrackets rewrites bracketed array segments on field names (such as
// references[any][1]:"sdf" or meta.items[0].name:foo) into internal dotted segments before
// go-lucene parses the query, leaving value-side range brackets [a TO b] untouched.
func normalizeJSONBrackets(query string) (string, error) {
	var out strings.Builder
	out.Grow(len(query))
	for i := 0; i < len(query); {
		ch := query[i]
		if ch == '"' || ch == '/' {
			quote := ch
			out.WriteByte(ch)
			i++
			for i < len(query) {
				c := query[i]
				out.WriteByte(c)
				i++
				if c == '\\' && i < len(query) {
					out.WriteByte(query[i])
					i++
					continue
				}
				if c == quote {
					break
				}
			}
			continue
		}
		if ch == '[' && i > 0 && isJSONIdentChar(query[i-1]) {
			// Scan contiguous [seg] and .ident parts until ':'.
			j := i
			var segs strings.Builder
			validChain := true
			for j < len(query) {
				if query[j] == '[' {
					closeIdx := strings.IndexByte(query[j+1:], ']')
					if closeIdx < 0 {
						validChain = false
						break
					}
					seg := strings.TrimSpace(query[j+1 : j+1+closeIdx])
					if seg == "any" || seg == "*" {
						segs.WriteString(".__arr_any")
					} else if isAllDigits(seg) {
						segs.WriteString(".__arr_")
						segs.WriteString(seg)
					} else {
						return "", fmt.Errorf("pgdb: invalid json array segment %q", seg)
					}
					j += closeIdx + 2
				} else if query[j] == '.' {
					k := j + 1
					for k < len(query) && isJSONIdentChar(query[k]) {
						k++
					}
					if k == j+1 {
						validChain = false
						break
					}
					segs.WriteString(query[j:k])
					j = k
				} else {
					break
				}
			}
			if validChain && j < len(query) && query[j] == ':' {
				out.WriteString(segs.String())
				i = j
				continue
			}
		}
		out.WriteByte(ch)
		i++
	}
	return out.String(), nil
}

func jsonQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if unicode.IsControl(r) {
				fmt.Fprintf(&b, `\u%04x`, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func validateSegments(segs []string) error {
	if len(segs) == 0 {
		return fmt.Errorf("pgdb: json path is empty")
	}
	for _, seg := range segs {
		if seg == "" || !utf8.ValidString(seg) || strings.ContainsAny(seg, `"\`) || strings.ContainsFunc(seg, unicode.IsControl) {
			return fmt.Errorf("pgdb: invalid json path segment %q", seg)
		}
	}
	return nil
}

// likePattern turns a Lucene wildcard into a lowercase LIKE pattern. * is %,
// ? is _, a backslash makes the next character literal, and %, _ and \ are
// escaped for LIKE.
func likePattern(pattern string) string {
	var b strings.Builder
	escaped := false
	for _, r := range strings.ToLower(pattern) {
		if escaped {
			writeLikeLiteral(&b, r)
			escaped = false
			continue
		}
		switch r {
		case '\\':
			escaped = true
		case '*':
			b.WriteByte('%')
		case '?':
			b.WriteByte('_')
		default:
			writeLikeLiteral(&b, r)
		}
	}
	if escaped {
		writeLikeLiteral(&b, '\\')
	}
	return b.String()
}

// escapeLike lowercases s and escapes it so LIKE matches it literally.
func escapeLike(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		writeLikeLiteral(&b, r)
	}
	return b.String()
}

func writeLikeLiteral(b *strings.Builder, r rune) {
	if r == '%' || r == '_' || r == '\\' {
		b.WriteByte('\\')
	}
	b.WriteRune(r)
}

func wildcardToRegex(pattern string) string {
	var b strings.Builder
	b.WriteByte('^')
	escaped := false
	for _, r := range pattern {
		if escaped {
			b.WriteString(regexp.QuoteMeta(string(r)))
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteByte('.')
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	if escaped {
		b.WriteString(regexp.QuoteMeta(`\`))
	}
	b.WriteByte('$')
	return b.String()
}

func unescapeWild(s string) string {
	var b strings.Builder
	escaped := false
	for _, r := range s {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		b.WriteRune(r)
	}
	if escaped {
		b.WriteByte('\\')
	}
	return b.String()
}

func stripRegexp(s string) string {
	if len(s) >= 2 && s[0] == '/' && s[len(s)-1] == '/' {
		return s[1 : len(s)-1]
	}
	return s
}
