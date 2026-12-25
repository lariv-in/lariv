// Package lib implements the lariv.finance_invoices_script_env plugin, which
// registers invoice search, detail, and unposted create bindings in lariv.script_env
// and HITL-gated invoice mutation bindings in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	finance_invoices.services.search_invoices        financeinvoices.SearchInvoicesFunc      (from lariv.finance_invoices)
//	finance_invoices.services.get_invoice            financeinvoices.GetInvoiceFunc          (from lariv.finance_invoices)
//	finance_invoices.services.create_quotation       financeinvoices.CreateQuotationFunc     (from lariv.finance_invoices)
//	finance_invoices.services.create_draft           financeinvoices.CreateDraftInvoiceFunc  (from lariv.finance_invoices)
//	finance_invoices.services.delete_quotation       financeinvoices.DeleteQuotationFunc     (from lariv.finance_invoices)
//	finance_invoices.services.delete_draft           financeinvoices.DeleteDraftInvoiceFunc  (from lariv.finance_invoices)
//	finance_invoices.services.post_draft             financeinvoices.PostDraftInvoiceFunc    (from lariv.finance_invoices)
//	finance_invoices.services.reset_posted_to_draft  financeinvoices.ResetPostedInvoiceFunc  (from lariv.finance_invoices)
//
// Timestamp formatting also resolves the user's timezone via usersLib.Location.
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	financeinvoiceslib "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs finance invoice script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.finance_invoices_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("4b5a5e4a-5a71-4003-b604-1bb8e3ca6825"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_invoices_script_env",
	}
)

// GetPlugin returns the lariv.finance_invoices_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.finance_invoices_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("cfc7c9a7-d3e6-4edc-8754-6e8939e39451"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_invoices_script_env",
		Dependencies: []core.PluginMeta{
			{Name: "lariv.html_template", Version: "v0.0.1", Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"), Url: "https://github.com/lariv-in/lariv/plugins/html_template"},
			{Name: "lariv.finance_invoices", Version: "v0.0.1", Fingerprint: uuid.MustParse("0c5955d2-1cdc-471b-a94a-8f8c704d72c6"), Url: "https://github.com/lariv-in/lariv/plugins/finance_invoices"},
			{Name: "lariv.script_env", Version: "v0.0.1", Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"), Url: "https://github.com/lariv-in/lariv/plugins/script_env"},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					financeinvoiceslib.ProvidePhaseMeta,
					financeinvoiceslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
