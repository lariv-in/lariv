package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	lua "github.com/yuin/gopher-lua"
)

// Limits bound a single script run.
type Limits struct {
	MaxSourceBytes  int // text source size
	MaxInstructions int // VM instruction budget (decremented on each context Done poll)
	MaxResultBytes  int // approximate size of the converted result and of any single native argument
}

// DefaultLimits are used by the bus run service.
var DefaultLimits = Limits{MaxSourceBytes: 64 << 10, MaxInstructions: 10_000_000, MaxResultBytes: 4 << 20}

// allowedGlobals is the complete global surface a script sees, besides `lariv`.
var allowedGlobals = []string{
	"_G", "_VERSION", "assert", "error", "ipairs", "next", "pairs", "pcall", "select",
	"tonumber", "tostring", "type", "unpack", "xpcall", "string", "table", "math", "lariv",
}

// StdlibNames lists the Lua libraries and globals available to scripts.
func StdlibNames() []string {
	return append([]string(nil), allowedGlobals...)
}

// instructionLimitContext wraps a parent context so gopher-lua aborts execution
// once remaining Done polls reach zero or the parent context is cancelled.
type instructionLimitContext struct {
	context.Context
	remaining atomic.Int64
	limitHit  atomic.Bool
	once      sync.Once
	done      chan struct{}
}

func newInstructionLimitContext(ctx context.Context, maxInstructions int) *instructionLimitContext {
	c := &instructionLimitContext{
		Context: ctx,
		done:    make(chan struct{}),
	}
	c.remaining.Store(int64(maxInstructions))
	return c
}

func (c *instructionLimitContext) Done() <-chan struct{} {
	if c.limitHit.Load() {
		return c.done
	}
	if c.Context.Err() != nil {
		return c.Context.Done()
	}
	if c.remaining.Add(-1) < 0 {
		c.once.Do(func() {
			c.limitHit.Store(true)
			close(c.done)
		})
		return c.done
	}
	return nil
}

func (c *instructionLimitContext) Err() error {
	if c.limitHit.Load() {
		return errors.New("instruction limit exceeded")
	}
	if err := c.Context.Err(); err != nil {
		return fmt.Errorf("script cancelled: %w", err)
	}
	return nil
}

// newSandbox builds a Lua state with only the base, string, table and math libraries,
// the unsafe base functions removed, and an instruction/cancellation context installed.
func newSandbox(ctx context.Context, lim Limits) *lua.LState {
	l := lua.NewState(lua.Options{SkipOpenLibs: true})
	for _, lib := range []struct {
		name string
		fn   lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	} {
		l.Push(l.NewFunction(lib.fn))
		l.Push(lua.LString(lib.name))
		l.Call(1, 0)
	}

	// Strip everything not on the allowlist from the global table.
	allowed := map[string]bool{}
	for _, n := range allowedGlobals {
		allowed[n] = true
	}
	globals := l.Get(lua.GlobalsIndex).(*lua.LTable)
	var remove []lua.LValue
	globals.ForEach(func(k, _ lua.LValue) {
		if ks, ok := k.(lua.LString); !ok || !allowed[string(ks)] {
			remove = append(remove, k)
		}
	})
	for _, k := range remove {
		globals.RawSet(k, lua.LNil)
	}

	// Disable string.dump and bound string.rep.
	strTbl := l.GetGlobal("string")
	l.SetField(strTbl, "dump", lua.LNil)
	l.SetField(strTbl, "rep", l.NewFunction(func(l *lua.LState) int {
		s := l.CheckString(1)
		n := l.CheckInt(2)
		sep := l.OptString(3, "")
		if n <= 0 {
			l.Push(lua.LString(""))
			return 1
		}
		unit := len(s) + len(sep)
		if unit == 0 {
			l.Push(lua.LString(""))
			return 1
		}
		if n > lim.MaxResultBytes/unit {
			l.RaiseError("string.rep result too large")
			return 0
		}
		parts := make([]string, n)
		for i := range parts {
			parts[i] = s
		}
		l.Push(lua.LString(strings.Join(parts, sep)))
		return 1
	}))

	limitCtx := newInstructionLimitContext(ctx, lim.MaxInstructions)
	l.SetContext(limitCtx)

	// A script must never be able to catch instruction-limit or cancellation errors.
	for _, name := range []string{"pcall", "xpcall"} {
		if orig, ok := l.GetGlobal(name).(*lua.LFunction); ok {
			l.SetGlobal(name, l.NewFunction(func(l *lua.LState) int {
				n := l.GetTop()
				l.Insert(orig, 1)
				l.Call(n, lua.MultRet)
				if err := limitCtx.Err(); err != nil {
					l.RaiseError("%s", err.Error())
					return 0
				}
				return l.GetTop()
			}))
		}
	}
	return l
}

// installAPI builds the `lariv` global: resolved statics, resolved functions and the
// pure data helpers json_encode / json_decode.
func installAPI(l *lua.LState, c Ctx, res Resolved, lim Limits) error {
	larivTbl := l.NewTable()
	for _, s := range res.Statics {
		val, err := ToLua(l, s.Value)
		if err != nil {
			return fmt.Errorf("binding %q: %w", s.Name, err)
		}
		larivTbl.RawSetString(s.Name, val)
	}
	for _, f := range res.Functions {
		fn := f.Fn
		name := f.Name
		larivTbl.RawSetString(name, l.NewFunction(func(l *lua.LState) int {
			n := l.GetTop()
			args := make([]any, n)
			for i := 1; i <= n; i++ {
				v, err := FromLua(l, i, lim.MaxResultBytes)
				if err != nil {
					l.RaiseError("%s: argument %d: %s", name, i, err.Error())
					return 0
				}
				args[i-1] = v
			}
			out, err := fn(c, args...)
			if err != nil {
				l.RaiseError("%s: %s", name, err.Error())
				return 0
			}
			val, err := ToLua(l, out)
			if err != nil {
				l.RaiseError("%s: result: %s", name, err.Error())
				return 0
			}
			l.Push(val)
			return 1
		}))
	}
	larivTbl.RawSetString("json_encode", l.NewFunction(func(l *lua.LState) int {
		v, err := FromLua(l, 1, lim.MaxResultBytes)
		if err != nil {
			l.RaiseError("json_encode: %s", err.Error())
			return 0
		}
		b, err := json.Marshal(v)
		if err != nil {
			l.RaiseError("json_encode: %s", err.Error())
			return 0
		}
		l.Push(lua.LString(b))
		return 1
	}))
	larivTbl.RawSetString("json_decode", l.NewFunction(func(l *lua.LState) int {
		s := l.CheckString(1)
		if len(s) > lim.MaxResultBytes {
			l.RaiseError("json_decode: input too large")
			return 0
		}
		var v any
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			l.RaiseError("json_decode: %s", err.Error())
			return 0
		}
		val, err := ToLua(l, v)
		if err != nil {
			l.RaiseError("json_decode: %s", err.Error())
			return 0
		}
		l.Push(val)
		return 1
	}))
	l.SetGlobal("lariv", larivTbl)
	return nil
}
