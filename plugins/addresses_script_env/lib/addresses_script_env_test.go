package lib

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	addresses "github.com/lariv-in/lariv/plugins/addresses/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestAddressesScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}

	district := "MUMBAI"
	state := "MAHARASHTRA"
	lat := 19.1197
	lon := 72.8464

	var created, updated, deleted bool
	app.SetItem(addresses.CreateAddressFunc(func(_ context.Context, input addresses.AddressWrite) (addresses.Address, error) {
		created = true
		return addresses.Address{ID: 11, Label: input.Label, Line1: input.Line1, PinCode: input.PinCode, District: district, StateName: state}, nil
	}), "addresses", "services", "create_address")
	app.SetItem(addresses.UpdateAddressFunc(func(_ context.Context, id int64, input addresses.AddressWrite) (addresses.Address, error) {
		updated = true
		return addresses.Address{ID: id, Label: input.Label, Line1: input.Line1, PinCode: input.PinCode}, nil
	}), "addresses", "services", "update_address")
	app.SetItem(addresses.GetAddressFunc(func(_ context.Context, id int64) (addresses.Address, error) {
		return addresses.Address{ID: id, Label: "HQ", Line1: "1 Main St", City: "Mumbai", PinCode: "400053", District: district, StateName: state}, nil
	}), "addresses", "services", "get_address")
	app.SetItem(addresses.ListAddressesFunc(func(_ context.Context, query, sort string, page, pageSize int) ([]addresses.Address, int64, error) {
		return []addresses.Address{{ID: 11, Label: "HQ", Line1: "1 Main St", PinCode: "400053"}}, 1, nil
	}), "addresses", "services", "list_addresses")
	app.SetItem(addresses.DeleteAddressFunc(func(_ context.Context, id int64) error {
		deleted = true
		return nil
	}), "addresses", "services", "delete_address")
	app.SetItem(addresses.GetPinCodeFunc(func(_ context.Context, pin string) (addresses.PinCode, error) {
		return addresses.PinCode{ID: 3, PinCode: pin, District: &district, StateName: &state, Latitude: &lat, Longitude: &lon}, nil
	}), "addresses", "services", "get_pin_code")
	app.SetItem(addresses.ListPinCodesFunc(func(_ context.Context, query, sort string, page, pageSize int) ([]addresses.PinCode, int64, error) {
		if page != 2 || pageSize != 100 {
			t.Errorf("list_pin_codes pagination = (%d, %d), want (2, 100)", page, pageSize)
		}
		return []addresses.PinCode{{ID: 3, PinCode: "400053", District: &district, StateName: &state}}, 1, nil
	}), "addresses", "services", "list_pin_codes")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{
		"create_address",
		"update_address",
		"get_address",
		"list_addresses",
		"get_pin_code",
		"list_pin_codes",
	} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}
	// Pin codes must remain read-only.
	for _, forbidden := range []string{"create_pin_code", "update_pin_code", "delete_pin_code", "import_pin_codes"} {
		if slices.Contains(names, forbidden) {
			t.Fatalf("pin code mutation binding %s must not be registered", forbidden)
		}
	}

	ctx := scriptenv.Ctx{Context: context.Background(), App: app}

	// Required field validation.
	for _, tc := range []struct {
		script string
		want   string
	}{
		{`return lariv.create_address({ label = "", line_1 = "1 St", pincode = "400053" })`, "label is required"},
		{`return lariv.create_address({ label = "HQ", line_1 = "", pincode = "400053" })`, "line_1 is required"},
		{`return lariv.create_address({ label = "HQ", line_1 = "1 St", pincode = "" })`, "pincode is required"},
		{`return lariv.update_address({ id = 0, label = "HQ", line_1 = "1 St", pincode = "400053" })`, "positive address id"},
		{`return lariv.get_pin_code({ pincode = " " })`, "requires a pincode"},
	} {
		if _, err := scriptenv.Run(ctx, reg, tc.script, scriptenv.DefaultLimits); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want substring %q", tc.script, err, tc.want)
		}
	}

	res, err := scriptenv.Run(ctx, reg, `
		local id = lariv.create_address({ label = "HQ", line_1 = "1 Main St", pincode = "400053" })
		local uid = lariv.update_address({ id = id, label = "HQ 2", line_1 = "2 Main St", pincode = "400053" })
		local a = lariv.get_address({ id = uid })
		local al = lariv.list_addresses({ query = "pincode:400053" })
		local pc = lariv.get_pin_code({ pincode = "400053" })
		local pcl = lariv.list_pin_codes({ query = "district:mumbai", page = 2, page_size = 500 })
		return a.label .. ":" .. #al.results .. ":" .. pc.district .. ":" .. #pcl.results
	`, scriptenv.DefaultLimits)
	if err != nil {
		t.Fatalf("script run failed: %v", err)
	}
	if !created || !updated || res != "HQ:1:MUMBAI:1" {
		t.Fatalf("unexpected result=%#v created=%v updated=%v", res, created, updated)
	}

	hitls := scriptenv.ListHITLBindings(app)
	var delBinding *scriptenv.HITLBinding
	for i := range hitls {
		if hitls[i].Name == "delete_address" {
			delBinding = &hitls[i]
		}
	}
	if delBinding == nil {
		t.Fatal("expected delete_address HITL binding")
	}
	if _, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive address id") {
		t.Errorf("delete_address missing id error = %v, want positive address id", err)
	}
	comp, err := delBinding.Format(context.Background(), app, []any{map[string]any{"id": int64(11)}})
	if err != nil {
		t.Fatalf("delete_address Format error: %v", err)
	}
	var buf bytes.Buffer
	if err := comp.Render(context.Background(), &buf); err != nil {
		t.Fatalf("delete_address Format Render error: %v", err)
	}
	if !strings.Contains(buf.String(), "Delete address #11") || !strings.Contains(buf.String(), "HQ") {
		t.Errorf("unexpected HITL preview HTML: %s", buf.String())
	}
	out, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(11)}})
	if err != nil || !deleted {
		t.Fatalf("delete_address Run = (%#v, %v), deleted=%v", out, err, deleted)
	}
}
