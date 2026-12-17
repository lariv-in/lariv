package core

import (
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/ds"
)

type PluginMeta struct {
	Name            string
	Version         string
	CompilerVersion string

	// Fingerprint is a hardcoded UUID v4 that identifies the plugin, similar to
	// a Zig package fingerprint. It must be set once and never change. Dependencies
	// must specify it too, and are matched on it.
	Fingerprint uuid.UUID

	// Can't use net/url here becuase pointers break go comparison
	Url string
}

type PhaseEvent struct {
	Plugin          string `json:"plugin"`
	Phase           string `json:"phase"`
	Stage           string `json:"stage"`
	Status          string `json:"status"`
	TotalPhases     int    `json:"total_phases"`
	PhasesCompleted int    `json:"phases_completed"`
	PhasesRemaining int    `json:"phases_remaining"`
}

// PhaseHook is invoked before and after each phase's Begin and End methods.
type PhaseHook func(app App, event PhaseEvent)

type Plugin struct {
	PluginMeta
	Dependencies []PluginMeta
	Provide      []Phase
	Register     []Phase
	Run          []Phase
	PhaseHooks   []PhaseHook
}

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

func FindPluginFromMeta(meta PluginMeta, plugins ...Plugin) *Plugin {
	for i := range plugins {
		if meta == plugins[i].PluginMeta {
			return &plugins[i]
		}
	}
	return nil
}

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
