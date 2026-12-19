package core_test

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

type printPhase struct {
	name string
	run  func(app *core.App) error
}

func (p printPhase) Begin(app *core.App) error {
	fmt.Println("begin:", p.name)
	if p.run != nil {
		return p.run(app)
	}
	return nil
}

func (p printPhase) End(app *core.App) error {
	fmt.Println("end:", p.name)
	return nil
}

func ExampleApp() {
	app := &core.App{}

	app.SetItem(":8080", "config", "addr")

	addr, ok := app.GetItem[string]("config", "addr")
	fmt.Println("get:", addr, ok)

	getter := app.Getter[string]("config", "addr")
	val, err := getter(app)
	fmt.Println("getter:", val, err)

	_, ok = app.PopItem[string]("missing", "nested")
	fmt.Println("pop missing:", ok, "has missing key:", (*app)["missing"] != nil)

	popped, ok := app.PopItem[string]("config", "addr")
	fmt.Println("pop:", popped, ok)

	_, ok = app.GetItem[string]("config", "addr")
	fmt.Println("get after pop:", ok)

	// Output:
	// get: :8080 true
	// getter: :8080 <nil>
	// pop missing: false has missing key: false
	// pop: :8080 true
	// get after pop: false
}

func ExampleRun() {
	configMeta := core.PluginMeta{
		Name:        "config",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("11111111-1111-4111-8111-111111111111"),
		Url:         "https://example.com/config",
	}
	provideConfigMeta := core.PhaseMeta{
		Name:        "config.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("22222222-2222-4222-8222-222222222222"),
		Url:         "https://example.com/config",
	}
	optionalMigrationsMeta := core.PhaseMeta{
		Name:        "migration.run",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("33333333-3333-4333-8333-333333333333"),
		Url:         "https://example.com/migration",
	}

	configPlugin := core.Plugin{
		PluginMeta: configMeta,
		Provide: []core.Phase{
			{
				PhaseMeta: provideConfigMeta,
				PhaseInterface: printPhase{
					name: "config.provide",
					run: func(app *core.App) error {
						app.SetItem(":8080", "config", "addr")
						return nil
					},
				},
			},
		},
	}

	appPlugin := core.Plugin{
		PluginMeta: core.PluginMeta{
			Name:        "app",
			Version:     "v0.0.1",
			Fingerprint: uuid.MustParse("44444444-4444-4444-8444-444444444444"),
			Url:         "https://example.com/app",
		},
		Dependencies: []core.PluginMeta{configMeta},
		Run: []core.Phase{
			{
				PhaseMeta: core.PhaseMeta{
					Name:        "app.run",
					Version:     "v0.0.1",
					Fingerprint: uuid.MustParse("55555555-5555-4555-8555-555555555555"),
					Url:         "https://example.com/app",
				},
				Dependencies: []core.PhaseMeta{provideConfigMeta},
				// Not installed here; ignored without error.
				After: []core.PhaseMeta{optionalMigrationsMeta},
				PhaseInterface: printPhase{
					name: "app.run",
					run: func(app *core.App) error {
						addr, _ := app.GetItem[string]("config", "addr")
						fmt.Println("serving on", addr)
						return nil
					},
				},
			},
		},
	}

	// Input order is reversed; Core sorts plugins and phases before running.
	if err := core.Run(appPlugin, configPlugin); err != nil {
		fmt.Println("err:", err)
	}

	// Output:
	// begin: config.provide
	// begin: app.run
	// serving on :8080
	// end: app.run
	// end: config.provide
}

func ExamplePhaseHook() {
	plugin := core.Plugin{
		PluginMeta: core.PluginMeta{
			Name:        "worker",
			Version:     "v0.0.1",
			Fingerprint: uuid.MustParse("66666666-6666-4666-8666-666666666666"),
		},
		Run: []core.Phase{
			{
				PhaseMeta: core.PhaseMeta{
					Name:        "worker.run",
					Version:     "v0.0.1",
					Fingerprint: uuid.MustParse("77777777-7777-4777-8777-777777777777"),
				},
				PhaseInterface: printPhase{name: "worker.run"},
			},
		},
		PhaseHooks: []core.PhaseHook{
			func(_ core.App, ev core.PhaseEvent) {
				fmt.Printf("%s %s/%s (%d/%d)\n", ev.Phase, ev.Stage, ev.Status, ev.PhasesCompleted, ev.TotalPhases)
			},
		},
	}

	_ = core.Run(plugin)

	// Output:
	// worker.run begin/running (0/1)
	// begin: worker.run
	// worker.run begin/completed (1/1)
	// worker.run end/running (1/1)
	// end: worker.run
	// worker.run end/completed (1/1)
}

func ExampleCompleteRunningPhase() {
	plugin := core.Plugin{
		PluginMeta: core.PluginMeta{
			Name:        "http",
			Version:     "v0.0.1",
			Fingerprint: uuid.MustParse("88888888-8888-4888-8888-888888888888"),
		},
		Run: []core.Phase{
			{
				PhaseMeta: core.PhaseMeta{
					Name:        "http.serve",
					Version:     "v0.0.1",
					Fingerprint: uuid.MustParse("99999999-9999-4999-8999-999999999999"),
				},
				PhaseInterface: printPhase{
					name: "http.serve",
					run: func(app *core.App) error {
						// Signal readiness before Begin returns (e.g. right after net.Listen).
						core.CompleteRunningPhase(app)
						core.CompleteRunningPhase(app) // safe no-op
						fmt.Println("accepting requests")
						return nil
					},
				},
			},
		},
		PhaseHooks: []core.PhaseHook{
			func(_ core.App, ev core.PhaseEvent) {
				fmt.Printf("%s %s/%s\n", ev.Phase, ev.Stage, ev.Status)
			},
		},
	}

	_ = core.Run(plugin)

	// Output:
	// http.serve begin/running
	// begin: http.serve
	// http.serve begin/completed
	// accepting requests
	// http.serve end/running
	// end: http.serve
	// http.serve end/completed
}

func ExampleTopoSortPhases_after() {
	aMeta := core.PhaseMeta{Name: "a", Version: "v0.0.1", Fingerprint: uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")}
	bMeta := core.PhaseMeta{Name: "b", Version: "v0.0.1", Fingerprint: uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")}

	// When "a" is installed, "b" runs after it even though "b" is listed first.
	withA, _ := core.TopoSortPhases(
		core.Phase{PhaseMeta: bMeta, PhaseInterface: printPhase{name: "b"}, After: []core.PhaseMeta{aMeta}},
		core.Phase{PhaseMeta: aMeta, PhaseInterface: printPhase{name: "a"}},
	)
	fmt.Println("with a:", withA[0].Name, withA[1].Name)

	// When "a" is not installed, no error is returned.
	withoutA, err := core.TopoSortPhases(
		core.Phase{PhaseMeta: bMeta, PhaseInterface: printPhase{name: "b"}, After: []core.PhaseMeta{aMeta}},
	)
	fmt.Println("without a:", withoutA[0].Name, err)

	// Output:
	// with a: a b
	// without a: b <nil>
}
