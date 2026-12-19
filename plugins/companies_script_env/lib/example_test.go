package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	companiesenv "github.com/lariv-in/lariv/plugins/companies_script_env/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	city := "Pune"
	app.SetItem(companies.CreateCompanyFunc(func(_ context.Context, input companies.CompanyWrite) (companies.Company, error) {
		fmt.Println("state:", *input.State)
		return companies.Company{ID: 7, Name: input.Name, State: input.State, City: input.City}, nil
	}), "companies", "services", "create_company")
	app.SetItem(companies.GetCompanyFunc(func(_ context.Context, id int64) (companies.Company, error) {
		state := "27"
		return companies.Company{ID: id, Name: "Acme", State: &state, City: &city}, nil
	}), "companies", "services", "get_company")
	app.SetItem(companies.SearchCompaniesFunc(func(_ context.Context, query string, limit int) ([]companies.Company, error) {
		return []companies.Company{{ID: 7, Name: query, City: &city}}, nil
	}), "companies", "services", "search_companies")
	app.SetItem(companies.DeleteCompanyFunc(func(_ context.Context, id int64) error {
		return nil
	}), "companies", "services", "delete_company")

	_ = companiesenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local id = lariv.create_company({ name = "Acme", state = "Maharashtra", city = "Pune" })
		 local c = lariv.get_company({ id = id })
		 local s = lariv.search_companies({ query = "Acme", limit = 10 })
		 return c.name .. ":" .. c.state .. ":" .. #s.results`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("company:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "delete_company" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(7)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// state: 27
	// company: Acme:27:1 err: <nil>
	// hitl: map[deleted:true id:7] err: <nil>
}
