// Package lib implements the lariv.companies_script_env plugin, which registers
// company CRUD and search bindings in lariv.script_env and the HITL-gated
// delete_company binding in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	companies.services.create_company    companies.CreateCompanyFunc    (from lariv.companies)
//	companies.services.update_company    companies.UpdateCompanyFunc    (from lariv.companies)
//	companies.services.get_company       companies.GetCompanyFunc       (from lariv.companies)
//	companies.services.search_companies  companies.SearchCompaniesFunc  (from lariv.companies)
//	companies.services.delete_company    companies.DeleteCompanyFunc    (from lariv.companies)
//
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	companieslib "github.com/lariv-in/lariv/plugins/companies/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs company script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.companies_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("184d3c06-566d-4069-92eb-866b4e3ab878"),
		Url:         "https://github.com/lariv-in/lariv/plugins/companies_script_env",
	}
)

// GetPlugin returns the lariv.companies_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.companies_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ebaaf0b5-1a07-40a8-b0b6-1ca4bd516e33"),
		Url:         "https://github.com/lariv-in/lariv/plugins/companies_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.companies",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("332f61c9-30eb-4840-919e-6ed77db50542"),
				Url:         "https://github.com/lariv-in/lariv/plugins/companies",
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
					companieslib.ProvideCompaniesPhaseMeta,
					companieslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
