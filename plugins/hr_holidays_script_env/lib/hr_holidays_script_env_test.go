package lib

import (
	"context"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	hrhol "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestHRHolidaysScriptEnv(t *testing.T) {
	app := &core.App{}
	_ = scriptenv.Install(app)
	app.SetItem(hrhol.CreateHolidayFunc(func(_ context.Context, in hrhol.HolidayWrite) (hrhol.Holiday, error) {
		return hrhol.Holiday{ID: 3, Title: in.Title, Date: in.Date, Kind: "public_holiday"}, nil
	}), "hr_holidays", "services", "create_holiday")
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg, `local h = lariv.create_holiday({ title = "Diwali", date = "2026-11-08" }); return h.title .. ":" .. h.date`, scriptenv.DefaultLimits)
	if err != nil || res != "Diwali:2026-11-08" {
		t.Fatalf("create_holiday = (%#v, %v)", res, err)
	}
	_ = time.UTC
	hitls := scriptenv.ListHITLBindings(app)
	if len(hitls) != 3 {
		t.Fatalf("expected 3 HITL delete bindings, got %d", len(hitls))
	}
}
