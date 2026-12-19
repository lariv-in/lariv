package core

import (
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/ds"
)

// PhaseMeta uniquely identifies a phase and is used as a map key and equality
// target during dependency resolution.
type PhaseMeta struct {
	Name        string
	Version     string
	Fingerprint uuid.UUID

	// Url is stored as a string instead of *url.URL so PhaseMeta remains
	// comparable in Go maps and equality checks.
	Url string
}

// Phase pairs a PhaseInterface implementation with its identity and ordering
// constraints.
type Phase struct {
	PhaseInterface
	PhaseMeta
	// Dependencies must be installed, and run before this phase.
	Dependencies []PhaseMeta
	// After lists phases that, if installed, run before this phase. Unlike
	// Dependencies, a phase listed here that is not installed is not an error.
	After []PhaseMeta
}

// PhaseInterface is implemented by every plugin lifecycle phase.
// Run calls Begin in topological order and defers End so teardown runs in
// reverse (LIFO) order.
type PhaseInterface interface {
	Begin(app *App) error
	End(app *App) error
}

// FlattenPhases concatenates all plugins' Provide, then Register, then Run
// phases and passes the result to TopoSortPhases. Concatenating by stage first
// gives the min-heap tie-breaker in TopoSortPhases a default Provide -> Register
// -> Run order while still allowing granular cross-plugin phase dependencies.
func FlattenPhases(plugins ...Plugin) ([]Phase, error) {
	var phases []Phase

	for _, plugin := range plugins {
		phases = append(phases, plugin.Provide...)
	}

	for _, plugin := range plugins {
		phases = append(phases, plugin.Register...)
	}

	for _, plugin := range plugins {
		phases = append(phases, plugin.Run...)
	}
	return TopoSortPhases(phases...)
}

// TopoSortPhases orders phases so every installed Dependency and After target
// precedes its dependents, using Kahn's algorithm with a min-heap keyed by
// input slice index to preserve relative order among ready phases.
//
// Missing Dependencies return an error; missing After entries are ignored.
// Duplicate phases and dependency cycles also return an error.
func TopoSortPhases(phases ...Phase) ([]Phase, error) {
	inDegree := make(map[PhaseMeta]int, len(phases))
	dependents := make(map[PhaseMeta][]PhaseMeta, len(phases))
	indexMap := make(map[PhaseMeta]int, len(phases))

	for i, phase := range phases {
		if _, exists := indexMap[phase.PhaseMeta]; exists {
			return nil, errors.New("duplicate phase registered: " + phase.Name)
		}
		indexMap[phase.PhaseMeta] = i
		inDegree[phase.PhaseMeta] = 0
	}

	// Build dependency graph: dependency -> dependent
	for _, phase := range phases {
		for _, dep := range phase.Dependencies {
			if _, exists := indexMap[dep]; !exists {
				return nil, errors.New("missing dependency: " + dep.Name + " required by " + phase.Name)
			}
			dependents[dep] = append(dependents[dep], phase.PhaseMeta)
			inDegree[phase.PhaseMeta]++
		}
	}

	// Ordering-only edges: applied only when the earlier phase is installed.
	for _, phase := range phases {
		for _, dep := range phase.After {
			if _, exists := indexMap[dep]; !exists {
				continue
			}
			dependents[dep] = append(dependents[dep], phase.PhaseMeta)
			inDegree[phase.PhaseMeta]++
		}
	}

	// Seed heap only with phases that have 0 dependencies (leaves)
	var leaveItems []ds.MinHeapItem[PhaseMeta]
	for i, phase := range phases {
		if inDegree[phase.PhaseMeta] == 0 {
			leaveItems = append(leaveItems, ds.MinHeapItem[PhaseMeta]{
				Priority: i,
				Value:    phase.PhaseMeta,
			})
		}
	}

	leaves := ds.NewMinHeap(leaveItems...)
	result := make([]Phase, 0, len(phases))

	for item := range leaves.PopIter() {
		idx := indexMap[item.Value]
		result = append(result, phases[idx])

		for _, dependentMeta := range dependents[item.Value] {
			inDegree[dependentMeta]--
			if inDegree[dependentMeta] == 0 {
				leaves.Push(ds.MinHeapItem[PhaseMeta]{
					Priority: indexMap[dependentMeta],
					Value:    dependentMeta,
				})
			}
		}
	}

	if len(result) != len(phases) {
		return nil, errors.New("cyclic dependency detected among phases")
	}

	return result, nil
}

// ValidatePhaseFingerprints checks that every phase and every required
// dependency declares a UUID v4 fingerprint, and that no two phases share one.
//
// Phase.After entries are intentionally not validated because they represent
// optional ordering targets that may not be installed.
func ValidatePhaseFingerprints(phases ...Phase) error {
	seen := make(map[uuid.UUID]string, len(phases))

	for _, phase := range phases {
		err := validatePhaseFingerprint(phase.PhaseMeta)
		if err != nil {
			return err
		}

		if other, exists := seen[phase.Fingerprint]; exists {
			return fmt.Errorf("phases %q and %q share fingerprint %s", other, phase.Name, phase.Fingerprint)
		}
		seen[phase.Fingerprint] = phase.Name

		for _, dep := range phase.Dependencies {
			err = validatePhaseFingerprint(dep)
			if err != nil {
				return fmt.Errorf("phase %q has invalid dependency: %w", phase.Name, err)
			}
		}
	}

	return nil
}

func validatePhaseFingerprint(meta PhaseMeta) error {
	if meta.Fingerprint == uuid.Nil {
		return fmt.Errorf("phase %q has no fingerprint", meta.Name)
	}
	if meta.Fingerprint.Version() != 4 {
		return fmt.Errorf("phase %q fingerprint %s is not a UUID v4", meta.Name, meta.Fingerprint)
	}
	return nil
}

// ValidatePhases verifies that every phase's Dependencies appear before it in
// phases. It returns PhaseValidationError listing all missing or out-of-order
// dependencies. After entries are not required to be present.
func ValidatePhases(phases ...Phase) error {
	var missingDependencies []MissingPhaseDependency
	phasesMeta := make([]PhaseMeta, len(phases))

	for i, phase := range phases {
		phasesMeta[i] = phase.PhaseMeta
	}

	for i, phase := range phases {
		for _, phaseDependency := range phase.Dependencies {
			if !slices.Contains(phasesMeta[0:i], phaseDependency) {
				missingDependencies = append(missingDependencies, MissingPhaseDependency{
					PhaseMeta:           phaseDependency,
					PositionInstalledAt: i,
					RequiredBy:          phase.PhaseMeta,
				})
			}
		}
	}

	if len(missingDependencies) == 0 {
		return nil
	}

	return PhaseValidationError(missingDependencies)
}
