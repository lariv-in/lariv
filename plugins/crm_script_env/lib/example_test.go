package lib_test

import (
	"context"
	"fmt"
	"time"

	"github.com/lariv-in/lariv/core"
	crm "github.com/lariv-in/lariv/plugins/crm/lib"
	crmenv "github.com/lariv-in/lariv/plugins/crm_script_env/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	app.SetItem(crm.CreateLeadFunc(func(_ context.Context, input crm.LeadWrite) (int64, error) {
		return 42, nil
	}), "crm", "services", "create_lead")
	app.SetItem(crm.SearchLeadsFunc(func(_ context.Context, query, status string, limit int) ([]crm.LeadListRow, error) {
		return []crm.LeadListRow{
			{LeadID: 42, TransactingPartyID: 7, Name: "Acme", Status: "Active", Source: "referral"},
		}, nil
	}), "crm", "services", "search_leads")
	app.SetItem(crm.CreateLeadUpdateFunc(func(_ context.Context, input crm.LeadUpdateWrite) (crm.LeadUpdate, error) {
		return crm.LeadUpdate{ID: 5, LeadID: input.LeadID, CreatedByID: input.CreatedByID, Datetime: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), Description: input.Description}, nil
	}), "crm", "services", "create_lead_update")
	app.SetItem(crm.DeleteLeadFunc(func(_ context.Context, id int64) error {
		return nil
	}), "crm", "services", "delete_lead")
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 3, "alice", true, true
	}, "users", "current_user")

	_ = crmenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local id = lariv.create_lead({ transacting_party_id = 7, source = "referral" })
		 local s = lariv.search_active_leads({ query = "Acme" })
		 local uid = lariv.create_lead_update({ lead_id = id, description = "Called", datetime = "2026-12-01T09:00:00Z" })
		 return id .. ":" .. s.results[1].status .. ":" .. uid`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("crm:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "delete_lead" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(42)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// crm: 42:active:5 err: <nil>
	// hitl: map[deleted:true id:42] err: <nil>
}
