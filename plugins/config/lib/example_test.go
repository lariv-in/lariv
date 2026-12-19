package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
)

type sampleConfig struct {
	Addr string `toml:"addr"`
}

func ExampleProvideConfigPhase() {
	app := &core.App{}
	phase := configlib.ProvideConfigPhase{}
	_ = phase.Begin(app)

	cfg := &sampleConfig{Addr: ":8080"}
	app.SetItem(cfg, "config", "http")

	got, ok := app.GetItem[*sampleConfig]("config", "http")
	fmt.Println(ok, got.Addr)

	_ = phase.End(app)
	_, ok = app.GetItem[*map[string]any]("config")
	fmt.Println("after end:", ok)

	// Output:
	// true :8080
	// after end: false
}
