package lib

import (
	"testing"

	"github.com/lariv-in/lariv/core"
	commandslib "github.com/lariv-in/lariv/plugins/commands/lib"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestWebComponentsPhasesRunBeforeCommands(t *testing.T) {
	plugin := GetPlugin()

	sorted, err := core.FlattenPhases(
		configlib.GetPlugin(),
		commandslib.GetPlugin(),
		httpserverlib.GetPlugin(),
		plugin,
	)
	if err != nil {
		t.Fatalf("FlattenPhases failed: %v", err)
	}

	indexOf := func(meta core.PhaseMeta) int {
		for i, ph := range sorted {
			if ph.PhaseMeta == meta {
				return i
			}
		}
		t.Fatalf("phase %q not found in sorted phases", meta.Name)
		return -1
	}

	parseIdx := indexOf(configlib.ParseConfigPhaseMeta)
	registerIdx := indexOf(RegisterWebComponentsRoutePhaseMeta)
	commandsIdx := indexOf(commandslib.RunCommandsPhaseMeta)

	if registerIdx >= commandsIdx {
		t.Fatalf("expected %q (index %d) before %q (index %d)",
			RegisterWebComponentsRoutePhaseMeta.Name, registerIdx,
			commandslib.RunCommandsPhaseMeta.Name, commandsIdx)
	}
	if parseIdx >= commandsIdx {
		t.Fatalf("expected %q (index %d) before %q (index %d)",
			configlib.ParseConfigPhaseMeta.Name, parseIdx,
			commandslib.RunCommandsPhaseMeta.Name, commandsIdx)
	}
}
