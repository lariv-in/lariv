package core

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

type noopPhase struct{}

func (noopPhase) Begin(*App) error { return nil }
func (noopPhase) End(*App) error   { return nil }

func TestTopoSortPhasesAndValidatePhases(t *testing.T) {
	aMeta := PhaseMeta{Name: "a", Version: "v0.0.1", Fingerprint: uuid.New(), Url: "https://example.com/a"}
	bMeta := PhaseMeta{Name: "b", Version: "v0.0.1", Fingerprint: uuid.New(), Url: "https://example.com/b"}
	cMeta := PhaseMeta{Name: "c", Version: "v0.0.1", Fingerprint: uuid.New(), Url: "https://example.com/c"}

	// Input is reversed (c, b, a) where c -> b -> a
	phases := []Phase{
		{PhaseInterface: noopPhase{}, PhaseMeta: cMeta, Dependencies: []PhaseMeta{bMeta}},
		{PhaseInterface: noopPhase{}, PhaseMeta: bMeta, Dependencies: []PhaseMeta{aMeta}},
		{PhaseInterface: noopPhase{}, PhaseMeta: aMeta},
	}

	sorted, err := TopoSortPhases(phases...)
	if err != nil {
		t.Fatalf("TopoSortPhases failed: %v", err)
	}
	if len(sorted) != 3 {
		t.Fatalf("expected 3 sorted phases, got %d", len(sorted))
	}
	if sorted[0].PhaseMeta != aMeta || sorted[1].PhaseMeta != bMeta || sorted[2].PhaseMeta != cMeta {
		t.Fatalf("unexpected order: %v, %v, %v", sorted[0].Name, sorted[1].Name, sorted[2].Name)
	}

	if err := ValidatePhaseFingerprints(sorted...); err != nil {
		t.Fatalf("ValidatePhaseFingerprints failed: %v", err)
	}
	if err := ValidatePhases(sorted...); err != nil {
		t.Fatalf("ValidatePhases failed: %v", err)
	}
}

func TestValidatePhasesDetectsOutOfOrderDependency(t *testing.T) {
	aMeta := PhaseMeta{Name: "a", Version: "v0.0.1", Fingerprint: uuid.New()}
	bMeta := PhaseMeta{Name: "b", Version: "v0.0.1", Fingerprint: uuid.New()}

	err := ValidatePhases(
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: bMeta, Dependencies: []PhaseMeta{aMeta}},
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: aMeta},
	)
	if err == nil {
		t.Fatal("expected PhaseValidationError, got nil")
	}
	if !strings.Contains(err.Error(), "Missing Phase Name: a") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTopoSortPhasesErrors(t *testing.T) {
	aMeta := PhaseMeta{Name: "a", Version: "v0.0.1", Fingerprint: uuid.New()}
	bMeta := PhaseMeta{Name: "b", Version: "v0.0.1", Fingerprint: uuid.New()}

	if _, err := TopoSortPhases(
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: aMeta},
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: aMeta},
	); err == nil || !strings.Contains(err.Error(), "duplicate phase") {
		t.Fatalf("expected duplicate phase error, got %v", err)
	}

	if _, err := TopoSortPhases(
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: aMeta, Dependencies: []PhaseMeta{bMeta}},
	); err == nil || !strings.Contains(err.Error(), "missing dependency") {
		t.Fatalf("expected missing dependency error, got %v", err)
	}

	if _, err := TopoSortPhases(
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: aMeta, Dependencies: []PhaseMeta{bMeta}},
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: bMeta, Dependencies: []PhaseMeta{aMeta}},
	); err == nil || !strings.Contains(err.Error(), "cyclic dependency") {
		t.Fatalf("expected cyclic dependency error, got %v", err)
	}
}

func TestTopoSortPhasesAfterIsOptional(t *testing.T) {
	aMeta := PhaseMeta{Name: "a", Version: "v0.0.1", Fingerprint: uuid.New(), Url: "https://example.com/a"}
	bMeta := PhaseMeta{Name: "b", Version: "v0.0.1", Fingerprint: uuid.New(), Url: "https://example.com/b"}

	// b runs after a when a is installed, even though b is listed first.
	sorted, err := TopoSortPhases(
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: bMeta, After: []PhaseMeta{aMeta}},
		Phase{PhaseInterface: noopPhase{}, PhaseMeta: aMeta},
	)
	if err != nil {
		t.Fatal(err)
	}
	if sorted[0].PhaseMeta != aMeta || sorted[1].PhaseMeta != bMeta {
		t.Fatalf("unexpected order: %v, %v", sorted[0].Name, sorted[1].Name)
	}

	// A missing After phase is not an error.
	sorted, err = TopoSortPhases(Phase{PhaseInterface: noopPhase{}, PhaseMeta: bMeta, After: []PhaseMeta{aMeta}})
	if err != nil || len(sorted) != 1 {
		t.Fatalf("sorted = %d, err = %v", len(sorted), err)
	}
	if err := ValidatePhases(sorted...); err != nil {
		t.Fatalf("ValidatePhases: %v", err)
	}
}

type readyNotifyPhase struct {
	onReady func(app *App)
}

func (p readyNotifyPhase) Begin(app *App) error {
	CompleteRunningPhase(app)
	CompleteRunningPhase(app) // idempotent
	if p.onReady != nil {
		p.onReady(app)
	}
	return nil
}

func (readyNotifyPhase) End(*App) error { return nil }

func TestCompleteRunningPhase(t *testing.T) {
	CompleteRunningPhase(nil)
	CompleteRunningPhase(&App{})

	var events []PhaseEvent
	var eventsWhileInsideBegin int

	plugin := Plugin{
		PluginMeta: PluginMeta{
			Name:        "test.plugin",
			Version:     "v0.0.1",
			Fingerprint: uuid.New(),
		},
		Run: []Phase{
			{
				PhaseInterface: readyNotifyPhase{
					onReady: func(*App) {
						eventsWhileInsideBegin = len(events)
					},
				},
				PhaseMeta: PhaseMeta{
					Name:        "test.plugin.run",
					Version:     "v0.0.1",
					Fingerprint: uuid.New(),
				},
			},
		},
		PhaseHooks: []PhaseHook{
			func(_ App, ev PhaseEvent) {
				events = append(events, ev)
			},
		},
	}

	if err := Run(plugin); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if eventsWhileInsideBegin != 2 {
		t.Fatalf("expected 2 events before Begin returned (running + completed), got %d: %+v", eventsWhileInsideBegin, events)
	}
	if len(events) != 4 {
		t.Fatalf("expected 4 total events (begin running/completed, end running/completed), got %d: %+v", len(events), events)
	}
	if events[1].Stage != "begin" || events[1].Status != "completed" || events[1].PhasesCompleted != 1 || events[1].PhasesRemaining != 0 {
		t.Fatalf("unexpected begin/completed event: %+v", events[1])
	}
}
