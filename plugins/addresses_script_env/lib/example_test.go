package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	addresses "github.com/lariv-in/lariv/plugins/addresses/lib"
	addressesenv "github.com/lariv-in/lariv/plugins/addresses_script_env/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	district := "MUMBAI"
	state := "MAHARASHTRA"
	app.SetItem(addresses.CreateAddressFunc(func(_ context.Context, input addresses.AddressWrite) (addresses.Address, error) {
		return addresses.Address{ID: 5, Label: input.Label, Line1: input.Line1, PinCode: input.PinCode, District: district, StateName: state}, nil
	}), "addresses", "services", "create_address")
	app.SetItem(addresses.GetAddressFunc(func(_ context.Context, id int64) (addresses.Address, error) {
		return addresses.Address{ID: id, Label: "HQ", Line1: "1 Main St", PinCode: "400053", District: district, StateName: state}, nil
	}), "addresses", "services", "get_address")
	app.SetItem(addresses.GetPinCodeFunc(func(_ context.Context, pin string) (addresses.PinCode, error) {
		return addresses.PinCode{ID: 1, PinCode: pin, District: &district, StateName: &state}, nil
	}), "addresses", "services", "get_pin_code")
	app.SetItem(addresses.DeleteAddressFunc(func(_ context.Context, id int64) error {
		return nil
	}), "addresses", "services", "delete_address")

	_ = addressesenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local pc = lariv.get_pin_code({ pincode = "400053" })
		 local id = lariv.create_address({ label = "HQ", line_1 = "1 Main St", pincode = pc.pincode })
		 local a = lariv.get_address({ id = id })
		 return a.label .. ":" .. a.pincode .. ":" .. pc.district`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("address:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "delete_address" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(5)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// address: HQ:400053:MUMBAI err: <nil>
	// hitl: map[deleted:true id:5] err: <nil>
}
