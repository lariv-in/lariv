package lib

import (
	"time"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func holidaySearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr_holidays", Table: "hr_holidays", DefaultSearchField: "title", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[string]{Column: "title", Required: true},
		&pgdb.Field[string]{Column: "description", Required: true},
		&pgdb.Field[time.Time]{Column: "date", Required: true},
		&pgdb.Field[string]{Column: "kind", Required: true},
	}}
}
