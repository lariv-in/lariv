package lib

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

type luaLimits struct {
	MaxSourceBytes  int
	MaxInstructions int
	MaxResultBytes  int
	Timeout         time.Duration
}

var defaultLuaLimits = luaLimits{
	MaxSourceBytes:  64 << 10,
	MaxInstructions: 1_000_000,
	MaxResultBytes:  4 << 20,
	Timeout:         2 * time.Second,
}

const luaMaxDepth = 64

var allowedLuaGlobals = []string{
	"_G", "_VERSION", "assert", "error", "ipairs", "next", "pairs", "pcall", "select",
	"tonumber", "tostring", "type", "unpack", "xpcall", "string", "table", "math",
}

type compiledLuaEntry struct {
	proto     *lua.FunctionProto
	createdAt time.Time
	lastUsed  time.Time
}

type luaCompileCache struct {
	mu      sync.Mutex
	entries map[string]compiledLuaEntry
	now     func() time.Time
}

func newLuaCache() *luaCompileCache {
	return &luaCompileCache{
		entries: make(map[string]compiledLuaEntry),
		now:     time.Now,
	}
}

var defaultLuaCache = newLuaCache()

func (c *luaCompileCache) getOrCompile(src string, ttl time.Duration, maxEntries int) (*lua.FunctionProto, error) {
	if ttl <= 0 {
		ttl = defaultLuaCacheTTL
	}
	if maxEntries <= 0 {
		maxEntries = defaultLuaCacheMaxEntries
	}

	now := c.now()
	c.mu.Lock()
	c.evictExpiredLocked(now, ttl)
	if entry, ok := c.entries[src]; ok {
		entry.lastUsed = now
		c.entries[src] = entry
		c.mu.Unlock()
		return entry.proto, nil
	}
	c.mu.Unlock()

	proto, err := compileLuaSource(src)
	if err != nil {
		return nil, err
	}

	now = c.now()
	c.mu.Lock()
	c.evictExpiredLocked(now, ttl)
	if _, exists := c.entries[src]; !exists {
		for len(c.entries) >= maxEntries {
			c.evictOldestLocked()
		}
		c.entries[src] = compiledLuaEntry{
			proto:     proto,
			createdAt: now,
			lastUsed:  now,
		}
	}
	c.mu.Unlock()
	return proto, nil
}

func (c *luaCompileCache) evictExpiredLocked(now time.Time, ttl time.Duration) {
	for k, entry := range c.entries {
		if now.Sub(entry.createdAt) >= ttl {
			delete(c.entries, k)
		}
	}
}

func (c *luaCompileCache) evictOldestLocked() {
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, entry := range c.entries {
		if first || entry.lastUsed.Before(oldestTime) {
			oldestKey = k
			oldestTime = entry.lastUsed
			first = false
		}
	}
	if !first {
		delete(c.entries, oldestKey)
	}
}

func compileLuaSource(src string) (*lua.FunctionProto, error) {
	chunk, err := parse.Parse(strings.NewReader(src), "document_script")
	if err != nil {
		return nil, fmt.Errorf("compile lua script: %w", err)
	}
	proto, err := lua.Compile(chunk, "document_script")
	if err != nil {
		return nil, fmt.Errorf("compile lua script: %w", err)
	}
	return proto, nil
}

type luaInstructionLimitContext struct {
	context.Context
	remaining atomic.Int64
	limitHit  atomic.Bool
	once      sync.Once
	done      chan struct{}
}

func newLuaInstructionLimitContext(ctx context.Context, maxInstructions int) *luaInstructionLimitContext {
	c := &luaInstructionLimitContext{
		Context: ctx,
		done:    make(chan struct{}),
	}
	c.remaining.Store(int64(maxInstructions))
	return c
}

func (c *luaInstructionLimitContext) Done() <-chan struct{} {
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

func (c *luaInstructionLimitContext) Err() error {
	if c.limitHit.Load() {
		return errors.New("lua instruction limit exceeded")
	}
	if err := c.Context.Err(); err != nil {
		return fmt.Errorf("lua script cancelled: %w", err)
	}
	return nil
}

func newDocumentLuaSandbox(ctx context.Context, lim luaLimits) *lua.LState {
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

	allowed := make(map[string]bool, len(allowedLuaGlobals))
	for _, n := range allowedLuaGlobals {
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

	limitCtx := newLuaInstructionLimitContext(ctx, lim.MaxInstructions)
	l.SetContext(limitCtx)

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

func evalDocumentLua(ctx context.Context, cache *luaCompileCache, ttl time.Duration, maxEntries int, src string) (any, error) {
	if strings.TrimSpace(src) == "" {
		return map[string]any{}, nil
	}
	lim := defaultLuaLimits
	if len(src) > lim.MaxSourceBytes {
		return nil, fmt.Errorf("lua script too large: %d bytes (max %d)", len(src), lim.MaxSourceBytes)
	}
	if strings.HasPrefix(src, "\x1bLua") {
		return nil, errors.New("precompiled lua chunks are not allowed")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline && lim.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, lim.Timeout)
		defer cancel()
	}
	if cache == nil {
		cache = defaultLuaCache
	}

	proto, err := cache.getOrCompile(src, ttl, maxEntries)
	if err != nil {
		return nil, err
	}

	l := newDocumentLuaSandbox(ctx, lim)
	defer l.Close()
	l.Push(l.NewFunctionFromProto(proto))
	if err := l.PCall(0, 1, nil); err != nil {
		return nil, fmt.Errorf("execute lua script: %w", err)
	}
	ret := l.Get(-1)
	if ret.Type() != lua.LTTable {
		return nil, fmt.Errorf("lua script must return a table, got %s", ret.Type().String())
	}
	val, err := luaValueToGo(l, ret, lim.MaxResultBytes, true)
	if err != nil {
		return nil, err
	}
	return val, nil
}

type luaConverter struct {
	l      *lua.LState
	budget int
}

func luaValueToGo(l *lua.LState, lv lua.LValue, maxBytes int, root bool) (any, error) {
	c := &luaConverter{l: l, budget: maxBytes}
	return c.convert(lv, "$", 0, root)
}

func (c *luaConverter) spend(n int, path string) error {
	c.budget -= n
	if c.budget < 0 {
		return fmt.Errorf("lua result too large at %s", path)
	}
	return nil
}

func (c *luaConverter) convert(lv lua.LValue, path string, depth int, root bool) (any, error) {
	if depth > luaMaxDepth {
		return nil, fmt.Errorf("lua value nested too deeply (or cyclic) at %s", path)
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
		return c.table(lv.(*lua.LTable), path, depth, root)
	}
	return nil, fmt.Errorf("unsupported lua type %s at %s", lv.Type().String(), path)
}

func (c *luaConverter) table(tbl *lua.LTable, path string, depth int, root bool) (any, error) {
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
				return nil, fmt.Errorf("unsupported lua table key %v at %s", f, path)
			}
			entry.num = int(f)
			entry.key = strconv.Itoa(entry.num)
			intKeys++
		case lua.LTString:
			entry.key = string(k.(lua.LString))
			strKeys++
		default:
			return nil, fmt.Errorf("unsupported lua table key type %s at %s", k.Type().String(), path)
		}
		v, err := c.convert(lv, path+"."+entry.key, depth+1, false)
		if err != nil {
			return nil, err
		}
		entry.val = v
		entries = append(entries, entry)
	}
	if len(entries) == 0 && root {
		return map[string]any{}, nil
	}
	if strKeys == 0 && intKeys > 0 {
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
