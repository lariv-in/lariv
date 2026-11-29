package main

import (
	"html/template"
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func init() {
	// A blank import is dead-code eliminated in a plugin, so text/template's
	// keyword map is never built. The next plugin that parses a template
	// (net/rpc's debug page uses {{range}}) then panics. Parsing here keeps
	// the map linked and populated for every plugin loaded after this one.
	template.Must(template.New("keywords").Parse("{{range .}}{{end}}"))
}

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.html_template",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
		Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
	}
}
