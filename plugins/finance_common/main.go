package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_common",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_common",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.formula",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("77541b17-aa69-46ac-9b37-58c00ad6857b"),
				Url:             "https://github.com/lariv-in/lariv/plugins/lariv_formula",
			},
		},
	}
}
