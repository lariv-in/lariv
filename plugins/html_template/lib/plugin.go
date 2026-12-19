// Package lib is the lariv.html_template plugin. It exists solely to keep
// text/template's keyword map linked and populated in the dynamic plugin
// runtime before later plugins (such as net/rpc) parse html/template syntax.
package lib

import (
	"html/template"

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

// GetPlugin returns the lariv.html_template plugin definition.
// It declares no phases or dependencies and relies on core/cmd loading it
// before other plugins so its init function runs first.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.html_template",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
		Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
	}
}
