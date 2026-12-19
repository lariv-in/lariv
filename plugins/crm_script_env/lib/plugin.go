// Package lib implements the lariv.crm_script_env plugin, which registers lead,
// lead-update, and lead-tag bindings and HITL-gated delete
// bindings in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	crm.services.create_lead         crm.CreateLeadFunc         (from lariv.crm)
//	crm.services.update_lead         crm.UpdateLeadFunc         (from lariv.crm)
//	crm.services.get_lead            crm.GetLeadFunc            (from lariv.crm)
//	crm.services.search_leads        crm.SearchLeadsFunc        (from lariv.crm)
//	crm.services.convert_lead        crm.ConvertLeadFunc        (from lariv.crm)
//	crm.services.fail_lead           crm.FailLeadFunc           (from lariv.crm)
//	crm.services.reactivate_lead     crm.ReactivateLeadFunc     (from lariv.crm)
//	crm.services.delete_lead         crm.DeleteLeadFunc         (from lariv.crm)
//	crm.services.create_lead_update  crm.CreateLeadUpdateFunc   (from lariv.crm)
//	crm.services.update_lead_update  crm.UpdateLeadUpdateFunc   (from lariv.crm)
//	crm.services.get_lead_update     crm.GetLeadUpdateFunc      (from lariv.crm)
//	crm.services.search_lead_updates crm.SearchLeadUpdatesFunc  (from lariv.crm)
//	crm.services.delete_lead_update  crm.DeleteLeadUpdateFunc   (from lariv.crm)
//	crm.services.create_lead_tag     crm.CreateLeadTagFunc      (from lariv.crm)
//	crm.services.update_lead_tag     crm.UpdateLeadTagFunc      (from lariv.crm)
//	crm.services.get_lead_tag        crm.GetLeadTagFunc         (from lariv.crm)
//	crm.services.search_lead_tags    crm.SearchLeadTagsFunc     (from lariv.crm)
//	crm.services.delete_lead_tag     crm.DeleteLeadTagFunc      (from lariv.crm)
//	users.current_user               func(context.Context) (int64, string, bool, bool)  (optional fallback for created_by_id)
//
// Timestamp formatting also resolves the user's timezone via usersLib.Location.
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	crmlib "github.com/lariv-in/lariv/plugins/crm/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs CRM script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.crm_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("cb396397-91ff-4e7b-ab22-1427d880efa6"),
		Url:         "https://github.com/lariv-in/lariv/plugins/crm_script_env",
	}
)

// GetPlugin returns the lariv.crm_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.crm_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8de47201-7ac1-4fb8-9568-d2f8ff9b9a42"),
		Url:         "https://github.com/lariv-in/lariv/plugins/crm_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.crm",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("55507b4a-b9a6-4f14-a091-a3b994408113"),
				Url:         "https://github.com/lariv-in/lariv/plugins/crm",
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
					crmlib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
