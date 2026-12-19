package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	financetaxesenv "github.com/lariv-in/lariv/plugins/finance_taxes_script_env/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)
	app.SetItem(financetaxes.LoadAllTaxesFunc(func(_ context.Context) ([]financetaxes.Tax, error) {
		return []financetaxes.Tax{
			{ID: 1, Name: "GST 18%", Percentage: formula.DecimalFromInt(18), TaxType: "levied"},
		}, nil
	}), "finance_taxes", "services", "load_all_taxes")

	_ = financetaxesenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local t = lariv.list_taxes().results[1]
		 return t.name .. " " .. t.percentage .. "% (" .. t.tax_type .. ")"`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("tax:", res, "err:", err)
	// Output:
	// tax: GST 18% 18% (levied) err: <nil>
}
