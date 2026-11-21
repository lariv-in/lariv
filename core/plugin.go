package core

import (
	"errors"
	"slices"

	"github.com/lariv-in/lariv/ds"
)

type App map[string]any

type PluginMeta struct {
	Name            string
	Version         string
	CompilerVersion string

	// Can't use net/url here becuase pointers break go comparison
	Url string
}

type Plugin struct {
	PluginMeta
	Dependencies []PluginMeta
	Provide      []Phase
	Register     []Phase
	Run          []Phase
}

func Run(plugins ...Plugin) (err error) {
	plugins, err = TopoSortPlugins(plugins...)
	if err != nil {
		return err
	}
	err = ValidatePlugins(plugins...)
	if err != nil {
		return err
	}

	phases := FlattenPhases(plugins...)

	app := &App{}

	for _, phase := range phases {
		err = phase.Begin(app)
		if err != nil {
			return err
		}

		defer func(p Phase) {
			endErr := p.End(app)
			if endErr != nil {
				err = errors.Join(err, endErr)
			}
		}(phase)

	}

	return err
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
