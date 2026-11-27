package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	lua "github.com/Shopify/go-lua"
)

// Limits bound a single script run.
type Limits struct {
	MaxSourceBytes  int // text source size
	MaxInstructions int // VM instruction budget (checked every hookStep)
	MaxResultBytes  int // approximate size of the converted result and of any single native argument
}

// DefaultLimits are used by the bus run service.
var DefaultLimits = Limits{MaxSourceBytes: 64 << 10, MaxInstructions: 10_000_000, MaxResultBytes: 4 << 20}

const hookStep = 1000

// allowedGlobals is the complete global surface a script sees, besides `lariv`.
var allowedGlobals = []string{
	"_G", "_VERSION", "assert", "error", "ipairs", "next", "pairs", "pcall", "select",
	"tonumber", "tostring", "type", "unpack", "xpcall", "string", "table", "math", "lariv",
}

// StdlibNames lists the Lua libraries and globals available to scripts.
func StdlibNames() []string {
	return append([]string(nil), allowedGlobals...)
}

// newSandbox builds a Lua state with only the base, string, table and math libraries,
// the unsafe base functions removed, and an instruction/cancellation hook installed.
func newSandbox(ctx context.Context, lim Limits) *lua.State {
	l := lua.NewState()
	lua.Require(l, "_G", lua.BaseOpen, true)
	l.Pop(1)
	lua.Require(l, "string", lua.StringOpen, true)
	l.Pop(1)
	lua.Require(l, "table", lua.TableOpen, true)
	l.Pop(1)
	lua.Require(l, "math", lua.MathOpen, true)
	l.Pop(1)

	// Strip everything not on the allowlist from the global table.
	allowed := map[string]bool{}
	for _, n := range allowedGlobals {
		allowed[n] = true
	}
	var remove []string
	l.PushGlobalTable()
	l.PushNil()
	for l.Next(-2) {
		if k, ok := l.ToString(-2); ok && !allowed[k] {
			remove = append(remove, k)
		}
		l.Pop(1)
	}
	l.Pop(1)
	for _, k := range remove {
		l.PushNil()
		l.SetGlobal(k)
	}

	// string.dump is not implemented in go-lua; bound string.rep.
	l.Global("string")
	l.PushGoFunction(func(l *lua.State) int {
		s := lua.CheckString(l, 1)
		n := lua.CheckInteger(l, 2)
		sep := lua.OptString(l, 3, "")
		if n <= 0 {
			l.PushString("")
			return 1
		}
		if (len(s)+len(sep))*n > lim.MaxResultBytes {
			lua.Errorf(l, "string.rep result too large")
			return 0
		}
		parts := make([]string, n)
		for i := range parts {
			parts[i] = s
		}
		l.PushString(strings.Join(parts, sep))
		return 1
	})
	l.SetField(-2, "rep")
	l.Pop(1)

	// go-lua leaves hooks disabled after a hook raises an error, so a script must never
	// be able to catch that error: pcall below rethrows once a limit has been hit.
	limitHit := false
	used := 0
	lua.SetDebugHook(l, func(l *lua.State, _ lua.Debug) {
		used += hookStep
		if used > lim.MaxInstructions {
			limitHit = true
			lua.Errorf(l, "instruction limit exceeded")
		}
		if err := ctx.Err(); err != nil {
			limitHit = true
			lua.Errorf(l, "script cancelled: %s", err.Error())
		}
	}, lua.MaskCount, hookStep)
	l.PushGoFunction(func(l *lua.State) int {
		lua.CheckAny(l, 1)
		if err := l.ProtectedCall(l.Top()-1, lua.MultipleReturns, 0); err != nil {
			if limitHit {
				l.Error() // error value is on top of the stack: rethrow
				return 0
			}
			l.PushBoolean(false)
			l.Insert(-2)
			return 2
		}
		l.PushBoolean(true)
		l.Insert(1)
		return l.Top()
	})
	l.SetGlobal("pcall")
	return l
}

// installAPI builds the `lariv` global: resolved statics, resolved functions and the
// pure data helpers json_encode / json_decode.
func installAPI(l *lua.State, c Ctx, res Resolved, lim Limits) error {
	l.NewTable()
	for _, s := range res.Statics {
		if err := ToLua(l, s.Value); err != nil {
			return fmt.Errorf("binding %q: %w", s.Name, err)
		}
		l.SetField(-2, s.Name)
	}
	for _, f := range res.Functions {
		fn := f.Fn
		name := f.Name
		l.PushGoFunction(func(l *lua.State) int {
			n := l.Top()
			args := make([]any, n)
			for i := 1; i <= n; i++ {
				v, err := FromLua(l, i, lim.MaxResultBytes)
				if err != nil {
					lua.Errorf(l, "%s: argument %d: %s", name, i, err.Error())
					return 0
				}
				args[i-1] = v
			}
			out, err := fn(c, args...)
			if err != nil {
				lua.Errorf(l, "%s: %s", name, err.Error())
				return 0
			}
			if err := ToLua(l, out); err != nil {
				lua.Errorf(l, "%s: result: %s", name, err.Error())
				return 0
			}
			return 1
		})
		l.SetField(-2, name)
	}
	l.PushGoFunction(func(l *lua.State) int {
		v, err := FromLua(l, 1, lim.MaxResultBytes)
		if err != nil {
			lua.Errorf(l, "json_encode: %s", err.Error())
			return 0
		}
		b, err := json.Marshal(v)
		if err != nil {
			lua.Errorf(l, "json_encode: %s", err.Error())
			return 0
		}
		l.PushString(string(b))
		return 1
	})
	l.SetField(-2, "json_encode")
	l.PushGoFunction(func(l *lua.State) int {
		s := lua.CheckString(l, 1)
		if len(s) > lim.MaxResultBytes {
			lua.Errorf(l, "json_decode: input too large")
			return 0
		}
		var v any
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			lua.Errorf(l, "json_decode: %s", err.Error())
			return 0
		}
		if err := ToLua(l, v); err != nil {
			lua.Errorf(l, "json_decode: %s", err.Error())
			return 0
		}
		return 1
	})
	l.SetField(-2, "json_decode")
	l.SetGlobal("lariv")
	return nil
}
