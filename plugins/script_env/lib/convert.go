package lib

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"

	lua "github.com/Shopify/go-lua"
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

// ToLua pushes v (already in or convertible to the JSON subset) onto the Lua stack.
// Lua 5.2 has a single number type, so integers become floats.
func ToLua(l *lua.State, v any) error {
	nv, err := Normalize(v)
	if err != nil {
		return err
	}
	pushNormalized(l, nv)
	return nil
}

func pushNormalized(l *lua.State, v any) {
	switch x := v.(type) {
	case nil:
		l.PushNil()
	case bool:
		l.PushBoolean(x)
	case int64:
		l.PushNumber(float64(x))
	case float64:
		l.PushNumber(x)
	case string:
		l.PushString(x)
	case []any:
		l.CreateTable(len(x), 0)
		for i, e := range x {
			pushNormalized(l, e)
			l.RawSetInt(-2, i+1)
		}
	case map[string]any:
		l.CreateTable(0, len(x))
		for k, e := range x {
			pushNormalized(l, e)
			l.SetField(-2, k)
		}
	}
}

// converter converts Lua values to Go under a size budget.
type converter struct {
	l      *lua.State
	budget int
}

// FromLua converts the Lua value at idx to the JSON subset. maxBytes bounds the
// approximate size of the result. Functions, userdata and threads are rejected, as are
// tables nested deeper than 64 levels (which also catches cycles).
func FromLua(l *lua.State, idx int, maxBytes int) (any, error) {
	c := &converter{l: l, budget: maxBytes}
	return c.convert(l.AbsIndex(idx), "$", 0)
}

func (c *converter) spend(n int, path string) error {
	c.budget -= n
	if c.budget < 0 {
		return fmt.Errorf("result too large at %s", path)
	}
	return nil
}

func (c *converter) convert(idx int, path string, depth int) (any, error) {
	l := c.l
	if depth > maxDepth {
		return nil, fmt.Errorf("value nested too deeply (or cyclic) at %s", path)
	}
	if err := c.spend(16, path); err != nil {
		return nil, err
	}
	switch l.TypeOf(idx) {
	case lua.TypeNil, lua.TypeNone:
		return nil, nil
	case lua.TypeBoolean:
		return l.ToBoolean(idx), nil
	case lua.TypeNumber:
		f, _ := l.ToNumber(idx)
		if f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			return int64(f), nil
		}
		return f, nil
	case lua.TypeString:
		s, _ := l.ToString(idx)
		if err := c.spend(len(s), path); err != nil {
			return nil, err
		}
		return s, nil
	case lua.TypeTable:
		return c.table(idx, path, depth)
	}
	return nil, fmt.Errorf("unsupported Lua type %s at %s", l.TypeOf(idx), path)
}

func (c *converter) table(idx int, path string, depth int) (any, error) {
	l := c.l
	if !l.CheckStack(4) {
		return nil, fmt.Errorf("value too complex at %s", path)
	}
	type kv struct {
		key string
		num int
		val any
	}
	var entries []kv
	intKeys, strKeys := 0, 0
	l.PushNil()
	for l.Next(idx) {
		var k kv
		switch l.TypeOf(-2) {
		case lua.TypeNumber:
			f, _ := l.ToNumber(-2)
			if f != math.Trunc(f) || f < 1 {
				l.Pop(2)
				return nil, fmt.Errorf("unsupported table key %v at %s", f, path)
			}
			k.num = int(f)
			k.key = strconv.Itoa(k.num)
			intKeys++
		case lua.TypeString:
			k.key, _ = l.ToString(-2)
			strKeys++
		default:
			l.Pop(2)
			return nil, fmt.Errorf("unsupported table key type %s at %s", l.TypeOf(-2), path)
		}
		v, err := c.convert(l.AbsIndex(-1), path+"."+k.key, depth+1)
		if err != nil {
			l.Pop(2)
			return nil, err
		}
		k.val = v
		entries = append(entries, k)
		l.Pop(1)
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
