package lib

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"
)

// Templates saved by the Rust version are Jinja (minijinja). The Go renderer
// only runs Go text/template. scripts/jinja_to_gotemplate.py converts Jinja
// templates (files or database rows) ahead of time. The converted templates call
// the small `j*` helpers below for the Jinja behaviour text/template lacks
// (tolerant comparisons, `in`, loop bookkeeping), so they stay registered here.

// RejectJinjaStatements returns the conversion hint when src holds Jinja
// statement or comment tags. Go's text/template would print `{% ... %}` as
// literal text and never report an error, so check before rendering.
func RejectJinjaStatements(src string) error {
	if strings.Contains(src, "{%") || strings.Contains(src, "{#") {
		return JinjaHintError(src, fmt.Errorf("the template contains {%% ... %%} or {# ... #} tags"))
	}
	return nil
}

// JinjaHintError wraps err with the conversion instructions when src is Jinja.
func JinjaHintError(src string, err error) error {
	if err == nil || !LooksLikeJinja(src) {
		return err
	}
	return fmt.Errorf("%w (this template uses Jinja syntax from the Rust version; "+
		"convert it with scripts/jinja_to_gotemplate.py or rewrite it as a Go template: "+
		"{{ if .CurrencySymbol }}{{ .CurrencySymbol }} {{ end }})", err)
}

// goTemplateKeywords are words that start a Go template action.
var goTemplateKeywords = map[string]bool{
	"if": true, "else": true, "end": true, "range": true, "with": true, "define": true,
	"template": true, "block": true, "break": true, "continue": true, "nil": true,
	"true": true, "false": true,
}

// LooksLikeJinja reports whether src is Jinja rather than Go template syntax.
// `{% %}` and `{# #}` are always Jinja. A `{{ }}` action is Jinja when it starts
// with a bare name that is not a Go keyword or template function, or calls a
// function with parentheses (`f(x)`).
func LooksLikeJinja(src string) bool {
	if strings.Contains(src, "{%") || strings.Contains(src, "{#") {
		return true
	}
	known := knownFuncNames()
	rest := src
	for {
		start := strings.Index(rest, "{{")
		if start < 0 {
			return false
		}
		rest = rest[start+2:]
		end := strings.Index(rest, "}}")
		if end < 0 {
			return false
		}
		action := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest[:end]), "-"))
		action = strings.TrimSpace(strings.TrimSuffix(action, "-"))
		rest = rest[end+2:]
		if action == "" || strings.HasPrefix(action, "/*") {
			continue
		}
		if hasIdentCall(action) {
			return true
		}
		first := action
		if i := strings.IndexFunc(action, func(r rune) bool {
			return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_')
		}); i >= 0 {
			first = action[:i]
		}
		if first == "" || unicode.IsDigit(rune(first[0])) {
			continue
		}
		if goTemplateKeywords[first] || known[first] {
			continue
		}
		return true
	}
}

// hasIdentCall finds `name(` with no space, which Go templates never use.
func hasIdentCall(action string) bool {
	inString := rune(0)
	for i, r := range action {
		if inString != 0 {
			if r == inString {
				inString = 0
			}
			continue
		}
		if r == '"' || r == '\'' || r == '`' {
			inString = r
			continue
		}
		if r == '(' && i > 0 {
			prev := rune(action[i-1])
			if unicode.IsLetter(prev) || unicode.IsDigit(prev) || prev == '_' {
				return true
			}
		}
	}
	return false
}

func knownFuncNames() map[string]bool {
	known := map[string]bool{}
	for name := range PDFFuncs(PDFFuncOptions{}) {
		known[name] = true
	}
	for _, name := range []string{"and", "or", "not", "len", "index", "slice", "print", "printf", "println",
		"html", "js", "urlquery", "call", "eq", "ne", "lt", "le", "gt", "ge"} {
		known[name] = true
	}
	return known
}

// jinjaHelperFuncs are the runtime helpers converted templates call.
func jinjaHelperFuncs() map[string]any {
	return map[string]any{
		"jlist":    func() []any { return []any{} },
		"jmklist":  func(items ...any) []any { return items },
		"jappend":  func(list []any, v any) []any { return append(list, v) },
		"jlen":     jinjaLen,
		"jin":      jinjaIn,
		"jnone":    func(v any) bool { return v == nil },
		"jdefined": func(v any) bool { return v != nil },
		"jadd":     jinjaAdd,
		"jsub":     func(a, b any) any { return jinjaArith(a, b, '-') },
		"jmul":     func(a, b any) any { return jinjaArith(a, b, '*') },
		"jconcat":  func(a, b any) string { return toText(a) + toText(b) },
		"jeq":      jinjaEq,
		"jne":      func(a, b any) bool { return !jinjaEq(a, b) },
		"jlt":      func(a, b any) bool { c, ok := jinjaCmp(a, b); return ok && c < 0 },
		"jgt":      func(a, b any) bool { c, ok := jinjaCmp(a, b); return ok && c > 0 },
		"jle":      func(a, b any) bool { c, ok := jinjaCmp(a, b); return ok && c <= 0 },
		"jge":      func(a, b any) bool { c, ok := jinjaCmp(a, b); return ok && c >= 0 },
		"jif": func(cond, a, b any) any {
			if truthy(cond) {
				return a
			}
			return b
		},
		"jslice": jinjaSlice,
		"format": func(f string, args ...any) string { return fmt.Sprintf(f, args...) },
	}
}

// jinjaSlice is x[lo:hi] for strings (by character) and lists. A nil bound is
// omitted and negative bounds count from the end, as in Jinja.
func jinjaSlice(x, lo, hi any) any {
	bound := func(v any, n, def int) int {
		if v == nil {
			return def
		}
		f, ok := asFloat(v)
		if !ok {
			return def
		}
		i := int(f)
		if i < 0 {
			i += n
		}
		return max(0, min(i, n))
	}
	switch t := x.(type) {
	case string:
		runes := []rune(t)
		a, b := bound(lo, len(runes), 0), bound(hi, len(runes), len(runes))
		if a > b {
			return ""
		}
		return string(runes[a:b])
	case []any:
		a, b := bound(lo, len(t), 0), bound(hi, len(t), len(t))
		if a > b {
			return []any{}
		}
		return t[a:b]
	}
	return x
}

func jinjaLen(v any) int {
	switch t := v.(type) {
	case nil:
		return 0
	case string:
		return len([]rune(t))
	case []any:
		return len(t)
	case map[string]any:
		return len(t)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Map, reflect.Array:
		return rv.Len()
	}
	return 0
}

func asFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case int:
		return float64(t), true
	case int32:
		return float64(t), true
	case int64:
		return float64(t), true
	case float64:
		return t, true
	}
	return 0, false
}

func jinjaCmp(a, b any) (int, bool) {
	if fa, ok := asFloat(a); ok {
		if fb, ok := asFloat(b); ok {
			switch {
			case fa < fb:
				return -1, true
			case fa > fb:
				return 1, true
			}
			return 0, true
		}
	}
	if sa, ok := a.(string); ok {
		if sb, ok := b.(string); ok {
			return strings.Compare(sa, sb), true
		}
	}
	return 0, false
}

func jinjaEq(a, b any) bool {
	if c, ok := jinjaCmp(a, b); ok {
		return c == 0
	}
	return reflect.DeepEqual(a, b)
}

func jinjaIn(x, container any) bool {
	switch t := container.(type) {
	case []any:
		for _, item := range t {
			if jinjaEq(x, item) {
				return true
			}
		}
	case map[string]any:
		_, ok := t[toText(x)]
		return ok
	case string:
		return strings.Contains(t, toText(x))
	}
	return false
}

func jinjaAdd(a, b any) any {
	_, aStr := a.(string)
	_, bStr := b.(string)
	if aStr || bStr {
		return toText(a) + toText(b)
	}
	return jinjaArith(a, b, '+')
}

func jinjaArith(a, b any, op byte) any {
	ia, aInt := a.(int64)
	ib, bInt := b.(int64)
	if ai, ok := a.(int); ok {
		ia, aInt = int64(ai), true
	}
	if bi, ok := b.(int); ok {
		ib, bInt = int64(bi), true
	}
	if aInt && bInt {
		switch op {
		case '+':
			return ia + ib
		case '-':
			return ia - ib
		default:
			return ia * ib
		}
	}
	fa, _ := asFloat(a)
	fb, _ := asFloat(b)
	switch op {
	case '+':
		return fa + fb
	case '-':
		return fa - fb
	default:
		return fa * fb
	}
}
