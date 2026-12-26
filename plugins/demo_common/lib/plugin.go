// Package lib implements the lariv.demo_common plugin, which holds shared
// behavior applied across all Lariv demos.
//
// Bus keys read or mutated by this plugin during Register:
//
//	html_frags                             registers "lariv.demo_common.login_prefill"
//	                                       and "lariv.demo_common.login_query_head".
//	head_nodes                             adds "demo_common.login_query" so clicks on
//	                                       login links from other pages preserve URL query
//	                                       parameters.
//	users.login_links                      adds "lariv.demo_common.login_prefill" so the
//	                                       login form prefills email and password from URL
//	                                       query parameters.
//	commands["serve"]                      wraps RunE (when present) to wrap mounted routes
//	                                       so redirects to the login page preserve URL query
//	                                       parameters.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// RegisterPhaseMeta identifies the lariv.demo_common Register phase.
var RegisterPhaseMeta = core.PhaseMeta{
	Name:        "lariv.demo_common.register",
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("6647b380-61c5-4677-bfd6-d766265e3d6d"),
	Url:         "https://github.com/lariv-in/lariv/plugins/demo_common",
}

// RegisterPhase installs shared demo fragments and hooks during Register.
type RegisterPhase struct{}

// Begin delegates to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op because lariv.demo_common owns no external resources.
func (RegisterPhase) End(app *core.App) error {
	return nil
}

// GetPlugin returns the lariv.demo_common plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		PluginMeta: core.PluginMeta{
			Name:        "lariv.demo_common",
			Version:     "v0.0.1",
			Fingerprint: uuid.MustParse("185a69ca-52e3-42c4-8d77-4f6fd70bf680"),
			Url:         "https://github.com/lariv-in/lariv/plugins/demo_common",
		},
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.http_server",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
			},
			{
				Name:        "lariv.web_components",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
			},
			{
				Name:        "lariv.users",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"),
				Url:         "https://github.com/lariv-in/lariv/plugins/users",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					httpserverlib.RegisterServeCommandPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					userslib.RegisterPhaseMeta,
				},
			},
		},
	}
}
