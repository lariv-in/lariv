package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// installModels publishes pgdb column catalogs for stock, movement_in,
// movement_out, and movement_process under models.inventory.*.
// Note: movementFields currently declares "references" twice (for both in/out
// models); kept intact here for documentation-only compatibility.
func installModels(app *core.App) {
	setModel(app, "stock", "inventory_stocks", "name", []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[string]{Column: "name", Required: true},
		&pgdb.Field[string]{Column: "qty_type", Required: true},
		&pgdb.Field[string]{Column: "qty_unit"},
	})
	movementFields := []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[time.Time]{Column: "datetime", Required: true},
		&pgdb.Field[*time.Time]{Column: "vehicle_out_datetime"},
		&pgdb.Field[string]{Column: "number", Required: true},
		&pgdb.Field[[][2]string]{Column: "references", Type: "jsonb", JSONSchema: []string{"[any][0]", "[any][1]"}},
		&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
		&pgdb.Field[*string]{Column: "vehicle_type"},
		&pgdb.Field[*string]{Column: "vehicle_number"},
		&pgdb.Field[[][2]string]{Column: "references", Type: "jsonb", JSONSchema: []string{"[any][0]", "[any][1]"}},
		&pgdb.Field[*int64]{Column: "driver_id"},
		&pgdb.Field[*int64]{Column: "created_by_id"},
	}
	setModel(app, "movement_in", "inventory_stock_movements_in", "number", append(movementFields,
		&pgdb.Field[*int64]{Column: "delivery_challan"},
	))
	setModel(app, "movement_out", "inventory_stock_movements_out", "number", movementFields)
	setModel(app, "movement_process", "inventory_stock_movements_process", "number", []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[time.Time]{Column: "datetime", Required: true},
		&pgdb.Field[string]{Column: "number", Required: true},
		&pgdb.Field[[][2]string]{Column: "references", Type: "jsonb", JSONSchema: []string{"[any][0]", "[any][1]"}},
		&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
		&pgdb.Field[*int64]{Column: "created_by_id"},
	})
}

func setModel(app *core.App, key, table, search string, fields []pgdb.ModelField) {
	app.SetItem(&pgdb.Model{
		Schema:             busNamespace,
		Table:              table,
		DefaultSearchField: search,
		Fields:             fields,
	}, "models", busNamespace, key)
}

func modelByKind(app *core.App, kind string) (*pgdb.Model, bool) {
	key := "movement_" + kind
	if kind == "" {
		key = "stock"
	}
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, key)
	return m, ok && m != nil
}
