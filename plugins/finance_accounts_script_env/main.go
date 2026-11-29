package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.finance_accounts_script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("6915cc53-7be5-4674-b189-73ae292a3116"),
		Url:             "https://github.com/lariv-in/lariv/plugins/finance_accounts_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.finance_accounts", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("aead75db-d96a-4b23-aa6b-258a52e758b9"), Url: "https://github.com/lariv-in/lariv/plugins/finance_accounts"},
			{Name: "lariv.script_env", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
			{Name: "lariv.llm_assistant", Version: "v0.0.1", CompilerVersion: runtime.Version(), Fingerprint: uuid.MustParse("3240a284-125c-4873-8112-cbf265b98a59"), Url: "https://github.com/lariv-in/lariv/plugins/llm_assistant"},
		},
		Register: []core.Phase{RegisterPhase{}},
	}
}
