package lib

import (
	"context"
	"slices"
	"testing"

	"github.com/lariv-in/lariv/core"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestHRLeavesScriptEnv(t *testing.T) {
	app := &core.App{}
	_ = scriptenv.Install(app)
	app.SetItem(hrleaves.LeaveBalancesFunc(func(_ context.Context, _ int64) ([]hrleaves.LeaveBalanceSummary, error) {
		return []hrleaves.LeaveBalanceSummary{{Code: "casual", Balance: 3.5}}, nil
	}), "hr_leaves", "services", "leave_balances")
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	for _, want := range []string{"get_leave_application", "search_leave_applications", "leave_journal_balances", "unpaid_leave_days"} {
		if !slices.Contains(reg.AllNames(), want) {
			t.Fatalf("missing binding %s", want)
		}
	}
	res, err := scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg, `return lariv.leave_journal_balances({ user_id = 1 }).casual`, scriptenv.DefaultLimits)
	if err != nil || res != 3.5 {
		t.Fatalf("leave_journal_balances = (%#v, %v)", res, err)
	}
	hitls := scriptenv.ListHITLBindings(app)
	if len(hitls) != 12 {
		t.Fatalf("expected 12 HITL bindings, got %d", len(hitls))
	}
}
