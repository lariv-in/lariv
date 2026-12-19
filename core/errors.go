package core

import (
	"fmt"
	"strings"
)

// MissingDependency describes a plugin dependency that was not present before
// RequiredBy when ValidatePlugins checked the ordered plugin slice.
type MissingDependency struct {
	PluginMeta
	PositionInstalledAt int
	RequiredBy          PluginMeta
}

// PluginValidationError is returned by ValidatePlugins when one or more plugin
// dependencies are missing or appear after their dependent. (TopoSortPlugins
// returns plain errors instead.)
type PluginValidationError []MissingDependency

func (err PluginValidationError) Error() string {
	var dependencyErrors []string
	for _, missingDependency := range err {
		dependencyErrors = append(dependencyErrors,
			fmt.Sprintf("\tMissing Plugin Name: %s\n\tVersion: %s\n\tFingerprint: %s\n\tUrl: %s\n\tRequiredBy:\n\t\tName: %s\n\t\tVersion: %s\n\t\tFingerprint: %s\n\t\tUrl: %s\n\t\tInstalled Position: %d",
				missingDependency.Name,
				missingDependency.Version,
				missingDependency.Fingerprint,
				missingDependency.Url,
				missingDependency.RequiredBy.Name,
				missingDependency.RequiredBy.Version,
				missingDependency.RequiredBy.Fingerprint,
				missingDependency.RequiredBy.Url,
				missingDependency.PositionInstalledAt,
			),
		)
	}
	return fmt.Sprintf("Plugin Validation Errors:\nMissing Dependencies:\n%s", strings.Join(dependencyErrors, "\n"))
}

// MissingPhaseDependency describes a phase dependency that was not present
// before RequiredBy when ValidatePhases checked the ordered phase slice.
type MissingPhaseDependency struct {
	PhaseMeta
	PositionInstalledAt int
	RequiredBy          PhaseMeta
}

// PhaseValidationError is returned by ValidatePhases when one or more required
// phase dependencies are missing or appear after their dependent.
// (TopoSortPhases returns plain errors instead.)
type PhaseValidationError []MissingPhaseDependency

func (err PhaseValidationError) Error() string {
	var dependencyErrors []string
	for _, missingDependency := range err {
		dependencyErrors = append(dependencyErrors,
			fmt.Sprintf("\tMissing Phase Name: %s\n\tVersion: %s\n\tFingerprint: %s\n\tUrl: %s\n\tRequiredBy:\n\t\tName: %s\n\t\tVersion: %s\n\t\tFingerprint: %s\n\t\tUrl: %s\n\t\tInstalled Position: %d",
				missingDependency.Name,
				missingDependency.Version,
				missingDependency.Fingerprint,
				missingDependency.Url,
				missingDependency.RequiredBy.Name,
				missingDependency.RequiredBy.Version,
				missingDependency.RequiredBy.Fingerprint,
				missingDependency.RequiredBy.Url,
				missingDependency.PositionInstalledAt,
			),
		)
	}
	return fmt.Sprintf("Phase Validation Errors:\nMissing Dependencies:\n%s", strings.Join(dependencyErrors, "\n"))
}
