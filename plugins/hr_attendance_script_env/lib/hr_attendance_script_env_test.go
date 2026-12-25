package lib

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestHRAttendanceScriptEnv(t *testing.T) {
	app := &core.App{}
	_ = scriptenv.Install(app)
	app.SetItem(hr.PunchInFunc(func(_ context.Context, userID int64, _ *hr.LocationPoint) (hr.Attendance, error) {
		return hr.Attendance{ID: 11, UserID: userID, StartedAt: time.Unix(1700000000, 0).UTC()}, nil
	}), "hr", "services", "punch_in")
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	for _, want := range []string{"get_attendance", "search_attendances", "punch_in", "punch_out"} {
		if !slices.Contains(reg.AllNames(), want) {
			t.Fatalf("missing binding %s", want)
		}
	}
	res, err := scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg, `return lariv.punch_in({ user_id = 7 }).id`, scriptenv.DefaultLimits)
	if err != nil || (res != int64(11) && res != float64(11)) {
		t.Fatalf("punch_in = (%#v, %v)", res, err)
	}
	hitls := scriptenv.ListHITLBindings(app)
	if len(hitls) != 3 {
		t.Fatalf("expected 3 HITL bindings, got %d", len(hitls))
	}
}
