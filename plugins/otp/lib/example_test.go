package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	otplib "github.com/lariv-in/lariv/plugins/otp/lib"
)

func ExampleProvideOTPPhase() {
	app := &core.App{}
	phase := otplib.ProvideOTPPhase{}

	_ = phase.Begin(app)
	cache, ok := app.GetItem[*otplib.MemoryCache]("otp", "cache")
	fmt.Println("seeded:", ok && cache != nil)

	_ = phase.End(app)
	_, ok = app.GetItem[*otplib.MemoryCache]("otp", "cache")
	fmt.Println("after end:", ok)
	// Output:
	// seeded: true
	// after end: false
}

func ExampleSeedBus() {
	app := &core.App{}
	otplib.SeedBus(app)

	_, ok := app.GetItem[*otplib.MemoryCache]("otp", "cache")
	fmt.Println("cache present:", ok)
	// Output:
	// cache present: true
}

func ExampleGetPlugin() {
	p := otplib.GetPlugin()
	fmt.Printf("%s %s (%d deps, %d provide, %d register)\n",
		p.Name, p.Version, len(p.Dependencies), len(p.Provide), len(p.Register))
	// Output:
	// lariv.otp v0.0.1 (7 deps, 1 provide, 1 register)
}
