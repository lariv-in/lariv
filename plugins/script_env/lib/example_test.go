package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	regStatic, _ := app.GetItem[scriptenv.RegisterStaticFunc]("script_env", "services", "register_static")
	regCtx, _ := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	runFn, _ := app.GetItem[scriptenv.RunFunc]("script_env", "services", "run")

	_ = regStatic("tax_rate", "tax_rate: float", 0.18)
	regCtx("total", "total(subtotal) -> float", func(ctx scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(_ scriptenv.Ctx, args ...any) (any, error) {
			sub := args[0].(int64)
			return float64(sub) * 1.18, nil
		})
	})

	out, err := runFn(context.Background(), app, nil, `return { tax = lariv.tax_rate, total = lariv.total(100) }`)
	m := out.(map[string]any)
	fmt.Println(m["tax"], m["total"], err)

	// Output:
	// 0.18 118 <nil>
}

func ExampleRegistry() {
	reg := scriptenv.NewRegistry()
	_ = reg.RegisterStatic("site", "site: {name: string}", map[string]any{"name": "Lariv"})
	reg.RegisterContextual("session", "session() -> int|nil", func(c scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(_ scriptenv.Ctx, _ ...any) (any, error) {
			if c.SessionID == nil {
				return nil, nil
			}
			return *c.SessionID, nil
		})
	})

	sid := int64(42)
	ctx := scriptenv.Ctx{Context: context.Background(), App: &core.App{}, SessionID: &sid}
	out, _ := scriptenv.Run(ctx, reg, `return lariv.site.name .. "#" .. lariv.session()`, scriptenv.DefaultLimits)
	fmt.Println("out:", out)
	fmt.Println("names:", reg.AllNames())

	// Output:
	// out: Lariv#42
	// names: [site session]
}

func ExampleNormalize() {
	out, err := scriptenv.Normalize(map[string]any{
		"count": uint64(7),
		"tags":  []string(nil),
	})
	m := out.(map[string]any)
	fmt.Printf("count=%T(%v) tags=%v err=%v\n", m["count"], m["count"], m["tags"], err)

	// Output:
	// count=int64(7) tags=[] err=<nil>
}

func ExampleRun_sandboxLimits() {
	reg := scriptenv.NewRegistry()
	ctx := scriptenv.Ctx{Context: context.Background(), App: &core.App{}}

	lim := scriptenv.DefaultLimits
	lim.MaxInstructions = 10_000
	_, err := scriptenv.Run(ctx, reg, `while true do pcall(function() while true do end end) end`, lim)
	fmt.Println("loop:", err)

	_, err = scriptenv.Run(ctx, reg, "\x1bLua\x52\x00", scriptenv.DefaultLimits)
	fmt.Println("bytecode:", err)

	// Output:
	// loop: script:1: instruction limit exceeded
	// stack traceback:
	// 	[G]: in function 'pcall'
	// 	script:1: in main chunk
	// 	[G]: ?
	// bytecode: precompiled chunks are not allowed
}

func ExampleHITLHub_RequestApproval() {
	hub := scriptenv.NewHITLHub()
	events := make(chan scriptenv.HITLEvent, 2)
	hub.SetHooks(scriptenv.HITLHooks{
		OnEvent: func(ev scriptenv.HITLEvent) { events <- ev },
	})

	done := make(chan bool, 1)
	go func() {
		approved, err := hub.RequestApproval(context.Background(), 42, 1, "send_email", "<div>Send email</div>", []any{"ops@example.com"})
		if err != nil {
			done <- false
			return
		}
		done <- approved
	}()

	req := <-events
	resolved := hub.ResolveApproval(req.ID, true)
	outcome := <-events

	fmt.Println("event:", req.Type)
	fmt.Println("binding:", req.BindingName)
	fmt.Println("resolved:", resolved)
	fmt.Println("approved:", <-done)
	fmt.Println("outcome:", outcome.Type, outcome.BindingName)

	// Output:
	// event: hitl_request
	// binding: send_email
	// resolved: true
	// approved: true
	// outcome: hitl_resolved send_email
}
