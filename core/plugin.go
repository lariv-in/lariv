// Package core provides the plugin and phase execution runtime for Lariv.
//
// Plugins declare metadata and dependencies at two levels:
//   - Plugin.Dependencies forms a preliminary plugin-level dependency graph
//     across all Provide, Register, and Run phases.
//   - Phase.Dependencies and Phase.After provide granular phase-to-phase
//     ordering within the flattened execution sequence.
//
// Run validates and topologically sorts plugins and phases, then executes each
// phase's Begin method against a shared *App bus and defers End in LIFO order.
package core

import (
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/ds"
)

// PluginMeta uniquely identifies a plugin and is used as a map key and equality
// target during dependency resolution.
type PluginMeta struct {
	Name    string
	Version string

	// Fingerprint is a hardcoded UUID v4 that identifies the plugin. It must be
	// set once and never change. Dependencies must specify it too, and are
	// matched on it.
	Fingerprint uuid.UUID

	// Url is stored as a string instead of *url.URL because pointer fields break
	// Go struct equality and map-key comparisons.
	Url string
}

// PhaseEvent describes a lifecycle transition emitted to PhaseHook callbacks
// during Run.
type PhaseEvent struct {
	Plugin          string `json:"plugin"`
	Phase           string `json:"phase"`
	Stage           string `json:"stage"`  // "begin" or "end"
	Status          string `json:"status"` // "running", "completed", or "failed"
	TotalPhases     int    `json:"total_phases"`
	PhasesCompleted int    `json:"phases_completed"`
	PhasesRemaining int    `json:"phases_remaining"`
}

// PhaseHook is invoked before and after each phase's Begin and End methods.
//
// Note that app is passed as a shallow value copy of the root map header; the
// underlying map storage and nested *map[string]any pointers remain shared.
type PhaseHook func(app App, event PhaseEvent)

// Plugin groups a plugin's identity, plugin-level dependencies, lifecycle
// phases, and optional phase hooks.
//
// Plugin.Dependencies expresses the preliminary dependency graph across all
// Provide, Register, and Run phases. For finer-grained ordering between
// specific phases, use Phase.Dependencies and Phase.After.
type Plugin struct {
	PluginMeta
	Dependencies []PluginMeta
	Provide      []Phase
	Register     []Phase
	Run          []Phase
	PhaseHooks   []PhaseHook
}

// Run validates, orders, and executes the provided plugins and their phases.
//
// Pipeline:
//  1. ValidatePluginFingerprints
//  2. TopoSortPlugins and ValidatePlugins
//  3. FlattenPhases (Provide, then Register, then Run, then TopoSortPhases)
//  4. ValidatePhaseFingerprints and ValidatePhases
//  5. Create a fresh *App bus and execute each phase's Begin in order,
//     deferring End so teardown runs in LIFO order.
//
// Before running phases, Run stores total phase count at ("core", "total_phases")
// and an internal completion callback at ("core", "complete_phase") for
// CompleteRunningPhase. Errors returned by End are joined with any existing
// error via errors.Join. If a phase's Begin returns an error, Run emits a
// "failed" event, returns immediately, and still runs deferred End calls for
// previously succeeded phases.
func Run(plugins ...Plugin) (err error) {
	err = ValidatePluginFingerprints(plugins...)
	if err != nil {
		return err
	}

	plugins, err = TopoSortPlugins(plugins...)
	if err != nil {
		return err
	}
	err = ValidatePlugins(plugins...)
	if err != nil {
		return err
	}

	phases, err := FlattenPhases(plugins...)
	if err != nil {
		return err
	}
	err = ValidatePhaseFingerprints(phases...)
	if err != nil {
		return err
	}
	err = ValidatePhases(phases...)
	if err != nil {
		return err
	}

	var phaseHooks []PhaseHook
	phaseOwner := make(map[PhaseMeta]PluginMeta, len(phases))
	for _, p := range plugins {
		phaseHooks = append(phaseHooks, p.PhaseHooks...)
		for _, ph := range p.Provide {
			phaseOwner[ph.PhaseMeta] = p.PluginMeta
		}
		for _, ph := range p.Register {
			phaseOwner[ph.PhaseMeta] = p.PluginMeta
		}
		for _, ph := range p.Run {
			phaseOwner[ph.PhaseMeta] = p.PluginMeta
		}
	}

	app := &App{}
	totalPhases := len(phases)
	app.SetItem(totalPhases, "core", "total_phases")

	var currentComplete func()
	app.SetItem(func() {
		if currentComplete != nil {
			currentComplete()
		}
	}, "core", phaseCompleteKey)

	for i, phase := range phases {
		owner := phaseOwner[phase.PhaseMeta]
		completed := i
		remaining := totalPhases - completed
		completedAfter := i + 1
		remainingAfter := totalPhases - completedAfter
		beginCompleted := false

		completeBegin := func() {
			if beginCompleted {
				return
			}
			beginCompleted = true
			emitPhaseEvent(phaseHooks, app, PhaseEvent{
				Plugin:          owner.Name,
				Phase:           phase.Name,
				Stage:           "begin",
				Status:          "completed",
				TotalPhases:     totalPhases,
				PhasesCompleted: completedAfter,
				PhasesRemaining: remainingAfter,
			})
		}
		currentComplete = completeBegin

		emitPhaseEvent(phaseHooks, app, PhaseEvent{
			Plugin:          owner.Name,
			Phase:           phase.Name,
			Stage:           "begin",
			Status:          "running",
			TotalPhases:     totalPhases,
			PhasesCompleted: completed,
			PhasesRemaining: remaining,
		})

		err = phase.Begin(app)
		currentComplete = nil
		if err != nil {
			emitPhaseEvent(phaseHooks, app, PhaseEvent{
				Plugin:          owner.Name,
				Phase:           phase.Name,
				Stage:           "begin",
				Status:          "failed",
				TotalPhases:     totalPhases,
				PhasesCompleted: completed,
				PhasesRemaining: remaining,
			})
			return err
		}

		completeBegin()

		defer func(p Phase, pluginMeta PluginMeta, comp, rem int) {
			emitPhaseEvent(phaseHooks, app, PhaseEvent{
				Plugin:          pluginMeta.Name,
				Phase:           p.Name,
				Stage:           "end",
				Status:          "running",
				TotalPhases:     totalPhases,
				PhasesCompleted: comp,
				PhasesRemaining: rem,
			})
			endErr := p.End(app)
			status := "completed"
			if endErr != nil {
				status = "failed"
				err = errors.Join(err, endErr)
			}
			emitPhaseEvent(phaseHooks, app, PhaseEvent{
				Plugin:          pluginMeta.Name,
				Phase:           p.Name,
				Stage:           "end",
				Status:          status,
				TotalPhases:     totalPhases,
				PhasesCompleted: comp,
				PhasesRemaining: rem,
			})
		}(phase, owner, completedAfter, remainingAfter)

	}

	return err
}

const phaseCompleteKey = "complete_phase"

// CompleteRunningPhase marks the currently executing phase's Begin stage as
// completed and emits its completion event immediately. This is intended for
// long-lived blocking phases (such as an HTTP server command) that are ready
// before Begin returns. Calling it multiple times during the same phase or
// outside core.Run is a no-op.
func CompleteRunningPhase(app *App) {
	if app == nil {
		return
	}
	if fn, ok := app.GetItem[func()]("core", phaseCompleteKey); ok && fn != nil {
		fn()
	}
}

func emitPhaseEvent(hooks []PhaseHook, app *App, event PhaseEvent) {
	if len(hooks) == 0 {
		return
	}
	snapshot := *app
	for _, hook := range hooks {
		if hook != nil {
			hook(snapshot, event)
		}
	}
}

// ValidatePluginFingerprints checks that every plugin and every dependency declares a
// UUID v4 fingerprint, and that no two plugins share one.
func ValidatePluginFingerprints(plugins ...Plugin) error {
	seen := make(map[uuid.UUID]string, len(plugins))

	for _, plugin := range plugins {
		err := validatePluginFingerprint(plugin.PluginMeta)
		if err != nil {
			return err
		}

		if other, exists := seen[plugin.Fingerprint]; exists {
			return fmt.Errorf("plugins %q and %q share fingerprint %s", other, plugin.Name, plugin.Fingerprint)
		}
		seen[plugin.Fingerprint] = plugin.Name

		for _, dep := range plugin.Dependencies {
			err = validatePluginFingerprint(dep)
			if err != nil {
				return fmt.Errorf("plugin %q has invalid dependency: %w", plugin.Name, err)
			}
		}
	}
	return nil
}

func validatePluginFingerprint(meta PluginMeta) error {
	if meta.Fingerprint == uuid.Nil {
		return fmt.Errorf("plugin %q has no fingerprint", meta.Name)
	}
	if meta.Fingerprint.Version() != 4 {
		return fmt.Errorf("plugin %q fingerprint %s is not a UUID v4", meta.Name, meta.Fingerprint)
	}
	return nil
}

// ValidatePlugins verifies that every plugin's Dependencies appear earlier in
// plugins. It returns PluginValidationError listing all missing or out-of-order
// dependencies.
func ValidatePlugins(plugins ...Plugin) error {
	var missingDependencies []MissingDependency
	pluginsMeta := make([]PluginMeta, len(plugins))

	for i, plugin := range plugins {
		pluginsMeta[i] = plugin.PluginMeta
	}

	for i, plugin := range plugins {
		for _, pluginDependency := range plugin.Dependencies {
			if !slices.Contains(pluginsMeta[0:i], pluginDependency) {
				missingDependencies = append(missingDependencies, MissingDependency{PluginMeta: pluginDependency, PositionInstalledAt: i, RequiredBy: plugin.PluginMeta})
			}
		}
	}

	if len(missingDependencies) == 0 {
		return nil
	}

	return PluginValidationError(missingDependencies)
}

// FindPluginFromMeta returns a pointer to the plugin in plugins whose
// PluginMeta equals meta, or nil if none is found.
func FindPluginFromMeta(meta PluginMeta, plugins ...Plugin) *Plugin {
	for i := range plugins {
		if meta == plugins[i].PluginMeta {
			return &plugins[i]
		}
	}
	return nil
}

// TopoSortPlugins orders plugins so every dependency precedes its dependents,
// using Kahn's algorithm with a min-heap keyed by original slice index so
// independent plugins keep their input order. It returns an error on duplicate
// plugins, missing dependencies, or dependency cycles.
func TopoSortPlugins(plugins ...Plugin) ([]Plugin, error) {
	inDegree := make(map[PluginMeta]int, len(plugins))
	dependents := make(map[PluginMeta][]PluginMeta, len(plugins))
	indexMap := make(map[PluginMeta]int, len(plugins))

	for i, plugin := range plugins {
		if _, exists := indexMap[plugin.PluginMeta]; exists {
			return nil, errors.New("duplicate plugin registered: " + plugin.Name)
		}
		indexMap[plugin.PluginMeta] = i
		inDegree[plugin.PluginMeta] = 0
	}

	// Build dependency graph: dependency -> dependent
	for _, plugin := range plugins {
		for _, dep := range plugin.Dependencies {
			if _, exists := indexMap[dep]; !exists {
				return nil, errors.New("missing dependency: " + dep.Name + " required by " + plugin.Name)
			}
			dependents[dep] = append(dependents[dep], plugin.PluginMeta)
			inDegree[plugin.PluginMeta]++
		}
	}

	// Seed heap only with plugins that have 0 dependencies (leaves)
	var leaveItems []ds.MinHeapItem[PluginMeta]
	for i, plugin := range plugins {
		if inDegree[plugin.PluginMeta] == 0 {
			leaveItems = append(leaveItems, ds.MinHeapItem[PluginMeta]{
				Priority: i,
				Value:    plugin.PluginMeta,
			})
		}
	}

	leaves := ds.NewMinHeap(leaveItems...)
	result := make([]Plugin, 0, len(plugins))

	for item := range leaves.PopIter() {
		idx := indexMap[item.Value]
		result = append(result, plugins[idx])

		for _, dependentMeta := range dependents[item.Value] {
			inDegree[dependentMeta]--
			if inDegree[dependentMeta] == 0 {
				leaves.Push(ds.MinHeapItem[PluginMeta]{
					Priority: indexMap[dependentMeta],
					Value:    dependentMeta,
				})
			}
		}
	}

	if len(result) != len(plugins) {
		return nil, errors.New("cyclic dependency detected among plugins")
	}

	return result, nil
}
