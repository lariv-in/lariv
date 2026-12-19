// Package lib implements the lariv.website_script_env plugin, which registers
// website route CRUD/search bindings in lariv.script_env and the HITL-gated
// delete_website_route binding in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	website.services.create_route   websitelib.CreateRouteFunc   (from lariv.website)
//	website.services.update_route   websitelib.UpdateRouteFunc   (from lariv.website)
//	website.services.get_route      websitelib.GetRouteFunc      (from lariv.website)
//	website.services.search_routes  websitelib.SearchRoutesFunc  (from lariv.website)
//	website.services.delete_route   websitelib.DeleteRouteFunc   (from lariv.website)
//
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
	websitelib "github.com/lariv-in/lariv/plugins/website/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs website route script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.website_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ba185194-df2e-43c6-8877-7a0fa5bf2d0b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/website_script_env",
	}
)

// GetPlugin returns the lariv.website_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.website_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b1e41a9c-bf39-4ebf-8f3f-29187ef87e45"),
		Url:         "https://github.com/lariv-in/lariv/plugins/website_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.website",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("e4cf284a-e717-4ae0-8f84-6eff367b317d"),
				Url:         "https://github.com/lariv-in/lariv/plugins/website",
			},
			{
				Name:        "lariv.script_env",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"),
				Url:         "https://github.com/lariv-in/lariv/plugins/script_env",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					websitelib.ProvideWebsitePhaseMeta,
					websitelib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
