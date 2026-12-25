// Package lib implements the lariv.addresses_script_env plugin, which registers
// address CRUD bindings (with HITL-gated delete_address) and read-only pin code
// lookup bindings in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	addresses.services.create_address  addresses.CreateAddressFunc  (from lariv.addresses)
//	addresses.services.update_address  addresses.UpdateAddressFunc  (from lariv.addresses)
//	addresses.services.get_address     addresses.GetAddressFunc     (from lariv.addresses)
//	addresses.services.list_addresses  addresses.ListAddressesFunc  (from lariv.addresses)
//	addresses.services.delete_address  addresses.DeleteAddressFunc  (from lariv.addresses)
//	addresses.services.get_pin_code    addresses.GetPinCodeFunc     (from lariv.addresses)
//	addresses.services.list_pin_codes  addresses.ListPinCodesFunc   (from lariv.addresses)
//
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	addresseslib "github.com/lariv-in/lariv/plugins/addresses/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs address and pin code script bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.addresses_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("bee69f28-485a-4f02-bc86-8b078a052acf"),
		Url:         "https://github.com/lariv-in/lariv/plugins/addresses_script_env",
	}
)

// GetPlugin returns the lariv.addresses_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.addresses_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("69c9ee77-a796-4869-961d-b4c8900c39aa"),
		Url:         "https://github.com/lariv-in/lariv/plugins/addresses_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.addresses",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("6ee92015-919a-43ec-92c1-ece02aa1bb78"),
				Url:         "https://github.com/lariv-in/lariv/plugins/addresses",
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
					addresseslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
