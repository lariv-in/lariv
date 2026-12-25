package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	addresses "github.com/lariv-in/lariv/plugins/addresses/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

// Install registers address CRUD bindings (delete_address is HITL-gated) and
// read-only pin code lookup bindings in script_env. Missing registrar services
// are silently skipped; a nil app returns an error.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	if err := installHITLBindings(app); err != nil {
		return err
	}
	return nil
}

// installScriptBindings registers create_address, update_address, get_address,
// list_addresses, get_pin_code, and list_pin_codes when
// script_env.services.register_contextual is present.
func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("create_address", `create_address({ label, line_1, line_2?, landmark?, city?, pincode }) -> int  // new address id. label, line_1, and pincode are required; pincode must exist in addresses.pin_codes.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("create_address", args)
			if err != nil {
				return nil, err
			}
			input, err := parseAddressWrite(obj)
			if err != nil {
				return nil, err
			}
			createFn, ok := c.App.GetItem[addresses.CreateAddressFunc]("addresses", "services", "create_address")
			if !ok || createFn == nil {
				return nil, errors.New("addresses.services.create_address not available")
			}
			saved, err := createFn(c.Context, input)
			if err != nil {
				return nil, err
			}
			return saved.ID, nil
		})
	})

	regCtx("update_address", `update_address({ id, label, line_1, line_2?, landmark?, city?, pincode }) -> int  // updated address id (full replace). label, line_1, and pincode are required; pincode must exist in addresses.pin_codes.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("update_address", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("update_address requires a positive address id")
			}
			input, err := parseAddressWrite(obj)
			if err != nil {
				return nil, err
			}
			updateFn, ok := c.App.GetItem[addresses.UpdateAddressFunc]("addresses", "services", "update_address")
			if !ok || updateFn == nil {
				return nil, errors.New("addresses.services.update_address not available")
			}
			saved, err := updateFn(c.Context, id, input)
			if err != nil {
				return nil, err
			}
			return saved.ID, nil
		})
	})

	regCtx("get_address", `get_address({ id }) -> { id, label, line_1, line_2, landmark, city, pincode, office_name, district, state_name }`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_address", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("get_address requires a positive address id")
			}
			getFn, ok := c.App.GetItem[addresses.GetAddressFunc]("addresses", "services", "get_address")
			if !ok || getFn == nil {
				return nil, errors.New("addresses.services.get_address not available")
			}
			row, err := getFn(c.Context, id)
			if err != nil {
				return nil, err
			}
			return addressMap(row), nil
		})
	})

	regCtx("list_addresses", `list_addresses({ query?, sort?, page?, page_size? }) -> { results: [{ id, label, line_1, line_2, landmark, city, pincode, office_name, district, state_name }], total, page, page_size }  // Lucene query e.g. pincode:504273 or pin_code.district:mumbai; sort: Label, City, "Pin Code", District, State (prefix "-" for DESC).`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, sort, page, pageSize, err := parseListArgs("list_addresses", args)
			if err != nil {
				return nil, err
			}
			listFn, ok := c.App.GetItem[addresses.ListAddressesFunc]("addresses", "services", "list_addresses")
			if !ok || listFn == nil {
				return nil, errors.New("addresses.services.list_addresses not available")
			}
			rows, total, err := listFn(c.Context, query, sort, page, pageSize)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				results = append(results, addressMap(r))
			}
			return map[string]any{
				"results":   results,
				"total":     total,
				"page":      page,
				"page_size": pageSize,
			}, nil
		})
	})

	regCtx("get_pin_code", `get_pin_code({ pincode }) -> { id, pincode, office_name, office_type, delivery, district, state_name, circle_name, region_name, division_name, latitude, longitude }  // read-only lookup.`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			obj, err := requireObjectArg("get_pin_code", args)
			if err != nil {
				return nil, err
			}
			pin, _ := obj["pincode"].(string)
			pin = strings.TrimSpace(pin)
			if pin == "" {
				return nil, errors.New("get_pin_code requires a pincode")
			}
			getFn, ok := c.App.GetItem[addresses.GetPinCodeFunc]("addresses", "services", "get_pin_code")
			if !ok || getFn == nil {
				return nil, errors.New("addresses.services.get_pin_code not available")
			}
			row, err := getFn(c.Context, pin)
			if err != nil {
				return nil, err
			}
			return pinCodeMap(row), nil
		})
	})

	regCtx("list_pin_codes", `list_pin_codes({ query?, sort?, page?, page_size? }) -> { results: [{ id, pincode, office_name, office_type, delivery, district, state_name, circle_name, region_name, division_name, latitude, longitude }], total, page, page_size }  // read-only search; Lucene query e.g. pincode:504273, district:mumbai, state_name:maharashtra; sort: "Pin Code", Office, District, State (prefix "-" for DESC).`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			query, sort, page, pageSize, err := parseListArgs("list_pin_codes", args)
			if err != nil {
				return nil, err
			}
			listFn, ok := c.App.GetItem[addresses.ListPinCodesFunc]("addresses", "services", "list_pin_codes")
			if !ok || listFn == nil {
				return nil, errors.New("addresses.services.list_pin_codes not available")
			}
			rows, total, err := listFn(c.Context, query, sort, page, pageSize)
			if err != nil {
				return nil, err
			}
			results := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				results = append(results, pinCodeMap(r))
			}
			return map[string]any{
				"results":   results,
				"total":     total,
				"page":      page,
				"page_size": pageSize,
			}, nil
		})
	})
}

// installHITLBindings registers delete_address when script_env.services.register_hitl is present.
func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}
	return regHITL(scriptenv.HITLBinding{
		Name:   "delete_address",
		Doc:    "delete_address({ id }) -> { deleted, id }  // requires human approval",
		Format: formatDeleteAddressHITL,
		Run: func(ctx context.Context, app *core.App, _ *int64, args []any) (any, error) {
			obj, err := requireObjectArg("delete_address", args)
			if err != nil {
				return nil, err
			}
			id, ok := asInt64(obj["id"])
			if !ok || id <= 0 {
				return nil, errors.New("delete_address requires a positive address id")
			}
			delFn, ok := app.GetItem[addresses.DeleteAddressFunc]("addresses", "services", "delete_address")
			if !ok || delFn == nil {
				return nil, errors.New("addresses.services.delete_address not available")
			}
			if err := delFn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	})
}

func parseAddressWrite(obj map[string]any) (addresses.AddressWrite, error) {
	label := trimStr(obj["label"])
	if label == "" {
		return addresses.AddressWrite{}, errors.New("label is required")
	}
	line1 := trimStr(obj["line_1"])
	if line1 == "" {
		return addresses.AddressWrite{}, errors.New("line_1 is required")
	}
	pincode := trimStr(obj["pincode"])
	if pincode == "" {
		return addresses.AddressWrite{}, errors.New("pincode is required")
	}
	return addresses.AddressWrite{
		Label:    label,
		Line1:    line1,
		Line2:    trimStr(obj["line_2"]),
		Landmark: trimStr(obj["landmark"]),
		City:     trimStr(obj["city"]),
		PinCode:  pincode,
	}, nil
}

func parseListArgs(name string, args []any) (query, sort string, page, pageSize int, err error) {
	page = 1
	pageSize = 25
	if len(args) == 0 || args[0] == nil {
		return query, sort, page, pageSize, nil
	}
	obj, err := requireObjectArg(name, args)
	if err != nil {
		return "", "", 0, 0, err
	}
	query, _ = obj["query"].(string)
	sort, _ = obj["sort"].(string)
	if v, exists := obj["page"]; exists && v != nil {
		if p, ok := asInt64(v); ok && p > 0 {
			page = int(p)
		}
	}
	if v, exists := obj["page_size"]; exists && v != nil {
		if ps, ok := asInt64(v); ok && ps > 0 {
			if ps > 100 {
				ps = 100
			}
			pageSize = int(ps)
		}
	}
	return query, sort, page, pageSize, nil
}

func addressMap(a addresses.Address) map[string]any {
	return map[string]any{
		"id":          a.ID,
		"label":       a.Label,
		"line_1":      a.Line1,
		"line_2":      a.Line2,
		"landmark":    a.Landmark,
		"city":        a.City,
		"pincode":     a.PinCode,
		"office_name": a.OfficeName,
		"district":    a.District,
		"state_name":  a.StateName,
	}
}

func pinCodeMap(p addresses.PinCode) map[string]any {
	return map[string]any{
		"id":            p.ID,
		"pincode":       p.PinCode,
		"office_name":   derefStr(p.OfficeName),
		"office_type":   derefStr(p.OfficeType),
		"delivery":      derefStr(p.Delivery),
		"district":      derefStr(p.District),
		"state_name":    derefStr(p.StateName),
		"circle_name":   derefStr(p.CircleName),
		"region_name":   derefStr(p.RegionName),
		"division_name": derefStr(p.DivisionName),
		"latitude":      derefFloat64(p.Latitude),
		"longitude":     derefFloat64(p.Longitude),
	}
}

func trimStr(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func derefStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func derefFloat64(f *float64) any {
	if f == nil {
		return nil
	}
	return *f
}

func requireObjectArg(name string, args []any) (map[string]any, error) {
	if len(args) < 1 || args[0] == nil {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	m, ok := args[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s requires an object argument", name)
	}
	return m, nil
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
