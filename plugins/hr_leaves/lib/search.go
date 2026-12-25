package lib

import (
	"time"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func leaveSearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr_leaves", Table: "hr_leave_applications", DefaultSearchField: "reason", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[int64]{Column: "applied_by_id", Required: true},
		&pgdb.Field[string]{Column: "leave_type", Required: true},
		&pgdb.Field[time.Time]{Column: "start_date", Required: true},
		&pgdb.Field[time.Time]{Column: "end_date", Required: true},
		&pgdb.Field[string]{Column: "day_part", Required: true},
		&pgdb.Field[string]{Column: "reason", Required: true},
		&pgdb.Field[string]{Column: "status", Required: true},
	}}
}
