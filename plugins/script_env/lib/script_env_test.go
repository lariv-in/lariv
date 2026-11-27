package lib

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
)

func tctx() Ctx { return Ctx{Context: context.Background(), App: &core.App{}} }

func run(t *testing.T, reg *Registry, src string) (any, error) {
	t.Helper()
	return Run(tctx(), reg, src, DefaultLimits)
}

func TestRegisterStaticAndNames(t *testing.T) {
	r := NewRegistry()
	if err := r.RegisterStatic("pi", "pi: float", 3.14); err != nil {
		t.Fatal(err)
	}
	r.RegisterStatic("pi", "pi: float (updated)", 3.14159)
	if got := r.AllNames(); !reflect.DeepEqual(got, []string{"pi"}) {
		t.Fatalf("names %v", got)
	}
	if got := r.BindingDocs(); !reflect.DeepEqual(got, []string{"pi: float (updated)"}) {
		t.Fatalf("docs %v", got)
	}
	info, ok := r.Lookup("pi")
	if !ok || info.Kind != KindStatic || info.Schema != "pi: float (updated)" {
		t.Fatalf("info %+v", info)
	}
	if _, ok := r.Lookup("missing"); ok {
		t.Fatal("missing found")
	}
}

func TestOrderAndEmptyDocs(t *testing.T) {
	r := NewRegistry()
	r.RegisterStatic("a", "", 1)
	r.RegisterContextual("b", "b()", func(Ctx) Binding { return Value(2) })
	r.RegisterStatic("c", "c", 3)
	r.RegisterStatic("a", "", 9) // upsert keeps position
	if got := r.AllNames(); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("names %v", got)
	}
	if got := r.BindingDocs(); !reflect.DeepEqual(got, []string{"b()", "c"}) {
		t.Fatalf("docs %v", got)
	}
	if info, _ := r.Lookup("b"); info.Kind != KindFunction {
		t.Fatalf("kind %v", info.Kind)
	}
}

func TestRegisterStaticRejectsUnsupported(t *testing.T) {
	r := NewRegistry()
	err := r.RegisterStatic("x", "", map[string]any{"a": []any{1, make(chan int)}})
	if err == nil || !strings.Contains(err.Error(), "$.a[1]") {
		t.Fatalf("err %v", err)
	}
}

func TestNormalizeRoundTripShape(t *testing.T) {
	src := map[string]any{
		"site":            map[string]any{"id": 1, "name": "Aayush Developer"},
		"purchase_orders": []map[string]any{{"id": 8, "number": "P26RIN100294"}},
		"u":               uint64(7),
	}
	got, err := Normalize(src)
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if m["u"] != int64(7) {
		t.Fatalf("u %v", m["u"])
	}
	if _, ok := m["site"].(map[string]any); !ok {
		t.Fatal("site not object")
	}
	if _, ok := m["purchase_orders"].([]any); !ok {
		t.Fatal("po not array")
	}
}

func TestRunStaticsAndTransforms(t *testing.T) {
	r := NewRegistry()
	r.RegisterStatic("site", "", map[string]any{"id": 1, "name": "Aayush"})
	r.RegisterStatic("items", "", []any{"a", "b", "c"})
	out, err := run(t, r, `
		local up = {}
		for i, v in ipairs(lariv.items) do up[i] = string.upper(v) end
		return { name = lariv.site.name, id = lariv.site.id, items = up, n = #up, back = lariv.json_decode(lariv.json_encode({x = 1})) }`)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["name"] != "Aayush" || m["id"] != int64(1) || m["n"] != int64(3) {
		t.Fatalf("%v", m)
	}
	if !reflect.DeepEqual(m["items"], []any{"A", "B", "C"}) {
		t.Fatalf("%v", m["items"])
	}
	if !reflect.DeepEqual(m["back"], map[string]any{"x": int64(1)}) {
		t.Fatalf("%v", m["back"])
	}
}

func TestContextualFunctionAndSession(t *testing.T) {
	r := NewRegistry()
	r.RegisterContextual("session", "session() -> int", func(c Ctx) Binding {
		return Func(func(_ Ctx, args ...any) (any, error) {
			if c.SessionID == nil {
				return nil, nil
			}
			return *c.SessionID, nil
		})
	})
	r.RegisterContextual("add", "add(a, b)", func(Ctx) Binding {
		return Func(func(_ Ctx, args ...any) (any, error) {
			return args[0].(int64) + args[1].(int64), nil
		})
	})
	r.RegisterContextual("fail", "", func(Ctx) Binding {
		return Func(func(Ctx, ...any) (any, error) { return nil, errors.New("boom") })
	})
	id := int64(42)
	c := tctx()
	c.SessionID = &id
	out, err := Run(c, r, `return { s = lariv.session(), sum = lariv.add(2, 3) }`, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["s"] != int64(42) || m["sum"] != int64(5) {
		t.Fatalf("%v", m)
	}
	_, err = Run(c, r, `return lariv.fail()`, DefaultLimits)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err %v", err)
	}
	out, _ = Run(c, r, `local ok, e = pcall(lariv.fail); return tostring(ok)`, DefaultLimits)
	if out != "false" {
		t.Fatalf("%v", out)
	}
}

func TestSandboxStripped(t *testing.T) {
	r := NewRegistry()
	for _, g := range []string{"os", "io", "require", "package", "load", "loadfile", "dofile", "debug", "print", "collectgarbage", "setmetatable", "rawset", "getmetatable", "loadstring", "bit32"} {
		out, err := run(t, r, "return type("+g+")")
		if err != nil || out != "nil" {
			t.Errorf("%s: out=%v err=%v", g, out, err)
		}
	}
	out, _ := run(t, r, `return type(string.dump)`)
	if out != "nil" {
		t.Errorf("string.dump = %v", out)
	}
	for _, g := range []string{"string", "table", "math", "pairs", "pcall", "lariv"} {
		out, _ := run(t, r, "return type("+g+")")
		if out == "nil" {
			t.Errorf("%s missing", g)
		}
	}
}

func TestRejectsBytecodeAndLargeSource(t *testing.T) {
	r := NewRegistry()
	if _, err := run(t, r, "\x1bLua\x52\x00"); err == nil {
		t.Fatal("bytecode accepted")
	}
	lim := DefaultLimits
	lim.MaxSourceBytes = 10
	if _, err := Run(tctx(), r, "return 1 --------------", lim); err == nil {
		t.Fatal("large source accepted")
	}
}

func TestInfiniteLoopAborted(t *testing.T) {
	lim := DefaultLimits
	lim.MaxInstructions = 100_000
	_, err := Run(tctx(), NewRegistry(), `while true do end`, lim)
	if err == nil || !strings.Contains(err.Error(), "instruction limit") {
		t.Fatalf("err %v", err)
	}
	// pcall must not swallow a runaway loop forever either
	_, err = Run(tctx(), NewRegistry(), `while true do pcall(function() while true do end end) end`, lim)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestCancelledContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	c := tctx()
	c.Context = ctx
	lim := DefaultLimits
	lim.MaxInstructions = 1 << 40
	_, err := Run(c, NewRegistry(), `while true do end`, lim)
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("err %v", err)
	}
}

func TestResultAndStringRepLimits(t *testing.T) {
	lim := DefaultLimits
	lim.MaxResultBytes = 1000
	if _, err := Run(tctx(), NewRegistry(), `return string.rep("x", 100000)`, lim); err == nil {
		t.Fatal("rep not bounded")
	}
	if _, err := Run(tctx(), NewRegistry(), `return ("x"):rep(5000)`, lim); err == nil {
		t.Fatal("method rep not bounded")
	}
	if out, err := Run(tctx(), NewRegistry(), `return string.rep("ab", 3, "-")`, lim); err != nil || out != "ab-ab-ab" {
		t.Fatalf("%v %v", out, err)
	}
}

func TestFromLuaRejectsFunctionAndCycles(t *testing.T) {
	r := NewRegistry()
	if _, err := run(t, r, `return { a = { f = function() end } }`); err == nil || !strings.Contains(err.Error(), "$.a.f") {
		t.Fatalf("err %v", err)
	}
	if _, err := run(t, r, `local t = {}; t.self = t; return t`); err == nil {
		t.Fatal("cycle accepted")
	}
}

func TestLuaSyntaxAndRuntimeErrors(t *testing.T) {
	r := NewRegistry()
	if _, err := run(t, r, `return +`); err == nil {
		t.Fatal("syntax error expected")
	}
	if _, err := run(t, r, `error("nope")`); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err %v", err)
	}
}

func TestInstallBusServices(t *testing.T) {
	app := &core.App{}
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	if reg, ok := app.GetItem[*Registry]("script_env", "registry"); !ok || reg == nil {
		t.Fatal("registry missing")
	}
	reg, _ := app.GetItem[RegisterStaticFunc]("script_env", "services", "register_static")
	ctxual, _ := app.GetItem[RegisterContextualFunc]("script_env", "services", "register_contextual")
	runFn, ok := app.GetItem[RunFunc]("script_env", "services", "run")
	if reg == nil || ctxual == nil || !ok {
		t.Fatal("services missing")
	}
	reg("v", "v: int", 1)
	reg("v", "v: int", 5) // overwrite
	ctxual("twice", "twice(n)", func(Ctx) Binding {
		return Func(func(_ Ctx, a ...any) (any, error) { return a[0].(int64) * 2, nil })
	})
	sid := int64(3)
	out, err := runFn(context.Background(), app, &sid, `return lariv.twice(lariv.v)`)
	if err != nil || out != int64(10) {
		t.Fatalf("%v %v", out, err)
	}
	names, _ := app.GetItem[func() []string]("script_env", "services", "names")
	if !reflect.DeepEqual(names(), []string{"v", "twice"}) {
		t.Fatalf("%v", names())
	}
	std, _ := app.GetItem[func() []string]("script_env", "services", "stdlib_names")
	if len(std()) == 0 {
		t.Fatal("no stdlib names")
	}
}

func TestConcurrentRegisterAndRun(t *testing.T) {
	r := NewRegistry()
	r.RegisterStatic("n", "", 1)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			r.RegisterContextual("f", "f", func(Ctx) Binding { return Value(1) })
		}()
		go func() {
			defer wg.Done()
			if out, err := Run(tctx(), r, `return lariv.n`, DefaultLimits); err != nil || out != int64(1) {
				t.Errorf("%v %v", out, err)
			}
		}()
	}
	wg.Wait()
}
