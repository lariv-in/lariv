package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	lua "github.com/Shopify/go-lua"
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

const (
	luaHookStep = 1000
	luaMaxDepth = 64
)

var allowedLuaGlobals = []string{
	"_G", "_VERSION", "assert", "error", "ipairs", "next", "pairs", "pcall", "select",
	"tonumber", "tostring", "type", "unpack", "xpcall", "string", "table", "math",
}

type compiledLuaEntry struct {
	bytecode  []byte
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

func (c *luaCompileCache) getOrCompile(src string, ttl time.Duration, maxEntries int) ([]byte, error) {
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
		return entry.bytecode, nil
	}
	c.mu.Unlock()

	bytecode, err := compileLuaSource(src)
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
			bytecode:  bytecode,
			createdAt: now,
			lastUsed:  now,
		}
	}
	c.mu.Unlock()
	return bytecode, nil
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

func compileLuaSource(src string) ([]byte, error) {
	// go-lua's NewState skips opening any libraries by default (equivalent to SkipOpenLibs).
	l := lua.NewState()
	if err := l.Load(strings.NewReader(src), "document_script", "t"); err != nil {
		return nil, fmt.Errorf("compile lua script: %w", err)
	}
	var buf bytes.Buffer
	if err := l.Dump(&buf); err != nil {
		return nil, fmt.Errorf("dump lua bytecode: %w", err)
	}
	return buf.Bytes(), nil
}

func newDocumentLuaSandbox(ctx context.Context, lim luaLimits) *lua.State {
	// lua.NewState() opens no libraries by default; open only known safe modules.
	l := lua.NewState()
	lua.Require(l, "_G", lua.BaseOpen, true)
	l.Pop(1)
	lua.Require(l, "string", lua.StringOpen, true)
	l.Pop(1)
	lua.Require(l, "table", lua.TableOpen, true)
	l.Pop(1)
	lua.Require(l, "math", lua.MathOpen, true)
	l.Pop(1)

	allowed := make(map[string]bool, len(allowedLuaGlobals))
	for _, n := range allowedLuaGlobals {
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

	limitHit := false
	used := 0
	lua.SetDebugHook(l, func(l *lua.State, _ lua.Debug) {
		used += luaHookStep
		if used > lim.MaxInstructions {
			limitHit = true
			lua.Errorf(l, "lua instruction limit exceeded")
		}
		if err := ctx.Err(); err != nil {
			limitHit = true
			lua.Errorf(l, "lua script cancelled: %s", err.Error())
		}
	}, lua.MaskCount, luaHookStep)

	l.PushGoFunction(func(l *lua.State) int {
		lua.CheckAny(l, 1)
		if err := l.ProtectedCall(l.Top()-1, lua.MultipleReturns, 0); err != nil {
			if limitHit {
				l.Error()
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

func evalDocumentLua(ctx context.Context, cache *luaCompileCache, ttl time.Duration, maxEntries int, src string) (any, error) {
	if strings.TrimSpace(src) == "" {
		return map[string]any{}, nil
	}
	lim := defaultLuaLimits
	if len(src) > lim.MaxSourceBytes {
		return nil, fmt.Errorf("lua script too large: %d bytes (max %d)", len(src), lim.MaxSourceBytes)
	}
	if strings.HasPrefix(src, lua.Signature) {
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

	bytecode, err := cache.getOrCompile(src, ttl, maxEntries)
	if err != nil {
		return nil, err
	}

	l := newDocumentLuaSandbox(ctx, lim)
	if err := l.Load(bytes.NewReader(bytecode), "document_script", "b"); err != nil {
		return nil, fmt.Errorf("load lua bytecode: %w", err)
	}
	if err := l.ProtectedCall(0, 1, 0); err != nil {
		return nil, fmt.Errorf("execute lua script: %w", err)
	}
	if l.TypeOf(-1) != lua.TypeTable {
		return nil, fmt.Errorf("lua script must return a table, got %s", lua.TypeNameOf(l, -1))
	}
	val, err := luaValueToGo(l, -1, lim.MaxResultBytes, true)
	if err != nil {
		return nil, err
	}
	return val, nil
}

type luaConverter struct {
	l      *lua.State
	budget int
}

func luaValueToGo(l *lua.State, idx int, maxBytes int, root bool) (any, error) {
	c := &luaConverter{l: l, budget: maxBytes}
	return c.convert(l.AbsIndex(idx), "$", 0, root)
}

func (c *luaConverter) spend(n int, path string) error {
	c.budget -= n
	if c.budget < 0 {
		return fmt.Errorf("lua result too large at %s", path)
	}
	return nil
}

func (c *luaConverter) convert(idx int, path string, depth int, root bool) (any, error) {
	l := c.l
	if depth > luaMaxDepth {
		return nil, fmt.Errorf("lua value nested too deeply (or cyclic) at %s", path)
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
		return c.table(idx, path, depth, root)
	}
	return nil, fmt.Errorf("unsupported lua type %s at %s", lua.TypeNameOf(l, idx), path)
}

func (c *luaConverter) table(idx int, path string, depth int, root bool) (any, error) {
	l := c.l
	if !l.CheckStack(4) {
		return nil, fmt.Errorf("lua value too complex at %s", path)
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
				return nil, fmt.Errorf("unsupported lua table key %v at %s", f, path)
			}
			k.num = int(f)
			k.key = strconv.Itoa(k.num)
			intKeys++
		case lua.TypeString:
			k.key, _ = l.ToString(-2)
			strKeys++
		default:
			l.Pop(2)
			return nil, fmt.Errorf("unsupported lua table key type %s at %s", lua.TypeNameOf(l, -2), path)
		}
		v, err := c.convert(l.AbsIndex(-1), path+"."+k.key, depth+1, false)
		if err != nil {
			l.Pop(2)
			return nil, err
		}
		k.val = v
		entries = append(entries, k)
		l.Pop(1)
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
