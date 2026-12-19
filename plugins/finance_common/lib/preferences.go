package lib

import (
	"fmt"
	"strconv"
	"strings"
)

// PrefOptString reads an optional string field from a structured preferences map.
// If key is missing, present is false. Nil converts to empty string.
func PrefOptString(values map[string]any, key string) (present bool, val string, err error) {
	raw, ok := values[key]
	if !ok {
		return false, "", nil
	}
	if raw == nil {
		return true, "", nil
	}
	s, ok := raw.(string)
	if !ok {
		return true, "", fmt.Errorf("%s must be a string", key)
	}
	return true, s, nil
}

// PrefOptPositiveInt64 reads an optional nullable positive int64 field from a
// structured preferences map. Missing returns present=false; nil, 0, or blank
// string returns present=true with val=nil (clearing the field).
func PrefOptPositiveInt64(values map[string]any, key string) (present bool, val *int64, err error) {
	raw, ok := values[key]
	if !ok {
		return false, nil, nil
	}
	if raw == nil {
		return true, nil, nil
	}
	var n int64
	switch v := raw.(type) {
	case int64:
		n = v
	case int:
		n = int64(v)
	case float64:
		n = int64(v)
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return true, nil, nil
		}
		parsed, parseErr := strconv.ParseInt(s, 10, 64)
		if parseErr != nil {
			return true, nil, fmt.Errorf("%s must be a positive integer or null", key)
		}
		n = parsed
	default:
		return true, nil, fmt.Errorf("%s must be a positive integer or null", key)
	}
	if n == 0 {
		return true, nil, nil
	}
	if n < 0 {
		return true, nil, fmt.Errorf("%s must be a positive integer or null", key)
	}
	return true, &n, nil
}

// PrefParseReferences accepts nil, a JSON string, [][2]string, or a Lua/JSON
// slice of 2-element arrays or {key, value} maps.
func PrefParseReferences(raw any) ([][2]string, error) {
	switch v := raw.(type) {
	case nil:
		return [][2]string{}, nil
	case string:
		return ParseReferencesJSON(v)
	case [][2]string:
		return NormalizeReferences(v), nil
	case []any:
		pairs := make([][2]string, 0, len(v))
		for i, item := range v {
			switch p := item.(type) {
			case [2]string:
				pairs = append(pairs, p)
			case []any:
				if len(p) != 2 {
					return nil, fmt.Errorf("default_references[%d]: expected [key, value]", i)
				}
				k, okK := p[0].(string)
				val, okV := p[1].(string)
				if !okK || !okV {
					return nil, fmt.Errorf("default_references[%d]: key and value must be strings", i)
				}
				pairs = append(pairs, [2]string{k, val})
			case map[string]any:
				k, _ := p["key"].(string)
				val, _ := p["value"].(string)
				pairs = append(pairs, [2]string{k, val})
			default:
				return nil, fmt.Errorf("default_references[%d]: expected [key, value] pair", i)
			}
		}
		return NormalizeReferences(pairs), nil
	default:
		return nil, fmt.Errorf("default_references must be an array of [key, value] pairs")
	}
}

// PrefReferencesToAny converts [][2]string into a JSON/Lua-friendly slice.
func PrefReferencesToAny(refs [][2]string) []any {
	norm := NormalizeReferences(refs)
	out := make([]any, 0, len(norm))
	for _, pair := range norm {
		out = append(out, []any{pair[0], pair[1]})
	}
	return out
}

// PrefParseTemplateLines accepts nil, a JSON string, []TemplateLineSpec, or a
// Lua/JSON slice of {account_id, formula} objects.
func PrefParseTemplateLines(raw any) ([]TemplateLineSpec, error) {
	switch v := raw.(type) {
	case nil:
		return nil, nil
	case string:
		return ParseTemplateLines(v)
	case []TemplateLineSpec:
		out := make([]TemplateLineSpec, len(v))
		copy(out, v)
		for i := range out {
			out[i].Formula = strings.TrimSpace(out[i].Formula)
			if out[i].AccountID <= 0 {
				return nil, fmt.Errorf("line %d: account_id is required", i+1)
			}
			if out[i].Formula == "" {
				return nil, fmt.Errorf("line %d: formula is required", i+1)
			}
		}
		return out, nil
	case []any:
		if len(v) == 0 {
			return nil, nil
		}
		out := make([]TemplateLineSpec, 0, len(v))
		for i, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("line %d: expected { account_id, formula }", i+1)
			}
			_, acctPtr, err := PrefOptPositiveInt64(m, "account_id")
			if err != nil || acctPtr == nil {
				return nil, fmt.Errorf("line %d: account_id must be a positive integer", i+1)
			}
			formulaStr, ok := m["formula"].(string)
			formulaStr = strings.TrimSpace(formulaStr)
			if !ok || formulaStr == "" {
				return nil, fmt.Errorf("line %d: formula is required", i+1)
			}
			out = append(out, TemplateLineSpec{
				AccountID: *acctPtr,
				Formula:   formulaStr,
			})
		}
		return out, nil
	default:
		return nil, fmt.Errorf("template lines must be an array of { account_id, formula }")
	}
}

// PrefTemplateLinesToAny converts template lines into a JSON/Lua-friendly slice.
func PrefTemplateLinesToAny(lines []TemplateLineSpec) []any {
	out := make([]any, 0, len(lines))
	for _, l := range lines {
		out = append(out, map[string]any{
			"account_id": l.AccountID,
			"formula":    l.Formula,
		})
	}
	return out
}
