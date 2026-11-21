package core

type Phase interface {
	Begin(app *App) error
	End(app *App) error
}

func FlattenPhases(plugins ...Plugin) []Phase {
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
	return phases
}
