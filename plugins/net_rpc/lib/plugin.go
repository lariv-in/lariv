// Package lib is the lariv.net_rpc plugin. It links Go's standard net/rpc
// package into the dynamic plugin runtime after lariv.html_template has
// initialized template keyword tables.
package lib

import (
	_ "net/rpc"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

// GetPlugin returns the lariv.net_rpc plugin definition.
// It declares no phases and depends on lariv.html_template so net/rpc's init
// can safely parse its debug HTML template.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.net_rpc",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("faf3d80d-aacd-476f-a7fb-fba8b870069a"),
		Url:         "https://github.com/lariv-in/lariv/plugins/net_rpc",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
		},
	}
}
