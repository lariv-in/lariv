package lib

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"

	lua "github.com/yuin/gopher-lua"
)

const maxDepth = 64

// Normalize converts v to the JSON subset: nil, bool, int64, float64, string,
// []any and map[string]any. Unsupported types fail with a $.path error.
func Normalize(v any) (any, error) { return normalize(reflect.ValueOf(v), "$", 0) }

func normalize(rv reflect.Value, path string, depth int) (any, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("value nested too deeply at %s", path)
	}
	if !rv.IsValid() {
		return nil, nil
	}
	switch rv.Kind() {
	case reflect.Interface, reflect.Pointer:
		if rv.IsNil() {
			return nil, nil
		}
		return normalize(rv.Elem(), path, depth+1)
	case reflect.Bool:
		return rv.Bool(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u := rv.Uint()
		if u <= math.MaxInt64 {
			return int64(u), nil
		}
		return float64(u), nil
	case reflect.Float32, reflect.Float64:
		return rv.Float(), nil
	case reflect.String:
		return rv.String(), nil
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return []any{}, nil
		}
		out := make([]any, rv.Len())
		for i := range out {
			x, err := normalize(rv.Index(i), fmt.Sprintf("%s[%d]", path, i), depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = x
		}
		return out, nil
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return nil, fmt.Errorf("unsupported map key type %s at %s", rv.Type().Key(), path)
		}
		out := make(map[string]any, rv.Len())
		for _, k := range rv.MapKeys() {
			x, err := normalize(rv.MapIndex(k), path+"."+k.String(), depth+1)
			if err != nil {
				return nil, err
			}
			out[k.String()] = x
		}
		return out, nil
	}
	return nil, fmt.Errorf("unsupported type %s at %s", rv.Type(), path)
}

// ToLua converts v (already in or convertible to the JSON subset) to a Lua value.
// Lua 5.1 has a single number type, so integers become floats.
func ToLua(l *lua.LState, v any) (lua.LValue, error) {
	nv, err := Normalize(v)
	if err != nil {
		return nil, err
	}
	return toLuaValue(l, nv), nil
}

func toLuaValue(l *lua.LState, v any) lua.LValue {
	switch x := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(x)
	case int64:
		return lua.LNumber(float64(x))
	case float64:
		return lua.LNumber(x)
	case string:
		return lua.LString(x)
	case []any:
		tbl := l.CreateTable(len(x), 0)
		for i, e := range x {
			tbl.RawSetInt(i+1, toLuaValue(l, e))
		}
		return tbl
	case map[string]any:
		tbl := l.CreateTable(0, len(x))
		for k, e := range x {
			tbl.RawSetString(k, toLuaValue(l, e))
		}
		return tbl
	}
	return lua.LNil
}

// converter converts Lua values to Go under a size budget.
type converter struct {
	l      *lua.LState
	budget int
}

// FromLua converts the Lua value at idx to the JSON subset. maxBytes bounds the
// approximate size of the result (16 bytes per value plus string lengths).
// Functions, userdata, and threads are rejected, as are tables nested deeper
// than 64 levels (which also catches cycles). Dense 1-indexed integer-keyed
// tables and empty tables become []any; all other tables become map[string]any.
func FromLua(l *lua.LState, idx int, maxBytes int) (any, error) {
	c := &converter{l: l, budget: maxBytes}
	return c.convert(l.Get(idx), "$", 0)
}

func (c *converter) spend(n int, path string) error {
	c.budget -= n
	if c.budget < 0 {
		return fmt.Errorf("result too large at %s", path)
	}
	return nil
}

func (c *converter) convert(lv lua.LValue, path string, depth int) (any, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("value nested too deeply (or cyclic) at %s", path)
	}
	if err := c.spend(16, path); err != nil {
		return nil, err
	}
	switch lv.Type() {
	case lua.LTNil:
		return nil, nil
	case lua.LTBool:
		return bool(lv.(lua.LBool)), nil
	case lua.LTNumber:
		f := float64(lv.(lua.LNumber))
		if f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			return int64(f), nil
		}
		return f, nil
	case lua.LTString:
		s := string(lv.(lua.LString))
		if err := c.spend(len(s), path); err != nil {
			return nil, err
		}
		return s, nil
	case lua.LTTable:
		return c.table(lv.(*lua.LTable), path, depth)
	}
	return nil, fmt.Errorf("unsupported Lua type %s at %s", lv.Type().String(), path)
}

func (c *converter) table(tbl *lua.LTable, path string, depth int) (any, error) {
	type kv struct {
		key string
		num int
		val any
	}
	var entries []kv
	intKeys, strKeys := 0, 0
	for k, lv := c.l.Next(tbl, lua.LNil); k != lua.LNil; k, lv = c.l.Next(tbl, k) {
		var entry kv
		switch k.Type() {
		case lua.LTNumber:
			f := float64(k.(lua.LNumber))
			if f != math.Trunc(f) || f < 1 {
				return nil, fmt.Errorf("unsupported table key %v at %s", f, path)
			}
			entry.num = int(f)
			entry.key = strconv.Itoa(entry.num)
			intKeys++
		case lua.LTString:
			entry.key = string(k.(lua.LString))
			strKeys++
		default:
			return nil, fmt.Errorf("unsupported table key type %s at %s", k.Type().String(), path)
		}
		v, err := c.convert(lv, path+"."+entry.key, depth+1)
		if err != nil {
			return nil, err
		}
		entry.val = v
		entries = append(entries, entry)
	}
	if strKeys == 0 {
		arr := make([]any, len(entries))
		sort.Slice(entries, func(i, j int) bool { return entries[i].num < entries[j].num })
		dense := true
		for i, e := range entries {
			if e.num != i+1 {
				dense = false
				break
			}
			arr[i] = e.val
		}
		if dense {
			return arr, nil
		}
	}
	out := make(map[string]any, len(entries))
	for _, e := range entries {
		out[e.key] = e.val
	}
	return out, nil
}
