package lib

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	hrot "github.com/lariv-in/lariv/plugins/hr_overtime/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestHROvertimeScriptEnv(t *testing.T) {
	app := &core.App{}
	_ = scriptenv.Install(app)
	minOT := 2 * time.Hour
	app.SetItem(hrot.GetOvertimePreferencesFunc(func(_ context.Context) (hrot.OvertimePreferences, error) {
		return hrot.OvertimePreferences{MinimumOvertime: &minOT, AllowHalfCO: true}, nil
	}), "hr_overtime", "services", "get_overtime_preferences")
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	for _, want := range []string{"get_overtime_entry", "search_overtime_entries", "overtime_payout_summaries", "scan_overtime_entries", "get_overtime_preferences"} {
		if !slices.Contains(reg.AllNames(), want) {
			t.Fatalf("missing binding %s", want)
		}
	}
	res, err := scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg, `local p = lariv.get_overtime_preferences(); return p.minimum_overtime .. ":" .. tostring(p.allow_half_co)`, scriptenv.DefaultLimits)
	if err != nil || res != "2h0m0s:true" {
		t.Fatalf("get_overtime_preferences = (%#v, %v)", res, err)
	}
	hitls := scriptenv.ListHITLBindings(app)
	if len(hitls) != 7 {
		t.Fatalf("expected 7 HITL bindings, got %d", len(hitls))
	}
}
