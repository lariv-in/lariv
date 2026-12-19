// Package lib implements the lariv.contacts_script_env plugin, which registers
// contact CRUD and search bindings in lariv.script_env and the HITL-gated
// delete_contact binding in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	contacts.services.create_contact   contacts.CreateContactFunc   (from lariv.contacts)
//	contacts.services.update_contact   contacts.UpdateContactFunc   (from lariv.contacts)
//	contacts.services.get_contact      contacts.GetContactFunc      (from lariv.contacts)
//	contacts.services.search_contacts  contacts.SearchContactsFunc  (from lariv.contacts)
//	contacts.services.delete_contact   contacts.DeleteContactFunc   (from lariv.contacts)
//
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	contactslib "github.com/lariv-in/lariv/plugins/contacts/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs contact script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.contacts_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("38cfc340-7d17-48fc-8f97-330bfd872a5c"),
		Url:         "https://github.com/lariv-in/lariv/plugins/contacts_script_env",
	}
)

// GetPlugin returns the lariv.contacts_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.contacts_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c0cbb086-2583-4952-a19a-c2acc7a267be"),
		Url:         "https://github.com/lariv-in/lariv/plugins/contacts_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.contacts",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("d5be0c53-600e-45c9-9299-646209a8d13e"),
				Url:         "https://github.com/lariv-in/lariv/plugins/contacts",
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
					contactslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
