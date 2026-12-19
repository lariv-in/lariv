package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	financeproductsenv "github.com/lariv-in/lariv/plugins/finance_products_script_env/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)
	app.SetItem(financeproducts.GetProductFunc(func(_ context.Context, id int64) (financeproducts.Product, error) {
		return financeproducts.Product{
			ID:                id,
			Name:              "Consulting",
			ProductKind:       "service",
			SalesPriceFormula: "rate * qty",
		}, nil
	}), "finance_products", "services", "get_product")

	_ = financeproductsenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local p = lariv.get_product({ id = 3 })
		 return p.name .. " (" .. p.product_kind .. "): " .. p.sales_price_formula`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("product:", res, "err:", err)
	// Output:
	// product: Consulting (service): rate * qty err: <nil>
}
