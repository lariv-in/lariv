package lib

import (
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

type ProductKind string

const (
	ProductKindGoods    ProductKind = "Goods"
	ProductKindServices ProductKind = "Services"
)

func ParseProductKind(raw string) (ProductKind, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "goods":
		return ProductKindGoods, nil
	case "services":
		return ProductKindServices, nil
	default:
		return "", fmt.Errorf("invalid product kind %q", raw)
	}
}

type Product struct {
	ID                int64
	CreatedAt         *time.Time
	UpdatedAt         *time.Time
	ProductKind       ProductKind
	Remarks           *string
	Name              string
	HSNCode           *int64
	Variables         string
	SalesPriceFormula string
}

func installModels(app *core.App) {
	app.SetItem(&pgdb.Model{
		Schema:             "finance_products",
		Table:              "products",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "product_kind", Required: true, Expression: "product_kind::text"},
			&pgdb.Field[*string]{Column: "remarks"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[*int64]{Column: "hsn_code"},
			&pgdb.Field[string]{Column: "variables", Required: true},
			&pgdb.Field[string]{Column: "sales_price_formula", Required: true},
		},
	}, "models", busNamespace, "product")
}
