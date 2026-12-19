package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	partyenv "github.com/lariv-in/lariv/plugins/transacting_party_script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	companyID := int64(4)
	app.SetItem(party.CreateTransactingPartyFunc(func(_ context.Context, input party.TransactingPartyWrite) (int64, error) {
		return 11, nil
	}), "transacting_party", "services", "create_transacting_party")
	app.SetItem(party.GetTransactingPartyFunc(func(_ context.Context, id int64) (party.TransactingPartyRecord, error) {
		return party.TransactingPartyRecord{ID: id, Name: "Acme", IsIndividual: false, CompanyID: &companyID}, nil
	}), "transacting_party", "services", "get_transacting_party")
	app.SetItem(party.SearchTransactingPartiesFunc(func(_ context.Context, query string, limit int) ([]party.TransactingPartyRecord, error) {
		return []party.TransactingPartyRecord{{ID: 11, Name: "Acme"}}, nil
	}), "transacting_party", "services", "search_transacting_parties")
	app.SetItem(party.DeleteTransactingPartyFunc(func(_ context.Context, id int64) error {
		return nil
	}), "transacting_party", "services", "delete_transacting_party")

	_ = partyenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local id = lariv.create_transacting_party({ company_id = 4 })
		 local p = lariv.get_transacting_party({ id = id })
		 local s = lariv.search_transacting_parties({ query = "Acme", limit = 10 })
		 return p.name .. ":" .. p.company_id .. ":" .. tostring(p.is_individual) .. ":" .. #s.results`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("party:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "delete_transacting_party" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(11)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// party: Acme:4:false:1 err: <nil>
	// hitl: map[deleted:true id:11] err: <nil>
}
