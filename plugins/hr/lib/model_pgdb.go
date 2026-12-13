package lib

import (
	"time"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func optStr(col string) *pgdb.Field[*string] { return &pgdb.Field[*string]{Column: col} }

// employeeModel is the full hr.hr_employees pgdb.Model in scan order.
func employeeModel() *pgdb.Model {
	f := []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[int64]{Column: "user_id", Required: true},
		&pgdb.Field[string]{Column: "employee_code", HasDef: true},
		&pgdb.Field[*int64]{Column: "manager_id"},
		&pgdb.Field[string]{Column: "name", Expression: "u.name"},
		&pgdb.Field[pgdb.PhoneNumber]{Column: "mobile", Expression: "u.phone"},
		&pgdb.Field[*string]{Column: "email", Expression: "u.email"},
		&pgdb.Field[bool]{Column: "verified", HasDef: true},
		optStr("fathers_name"),
		&pgdb.Field[*time.Time]{Column: "date_of_birth"},
		optStr("gender"), optStr("marital_status"), optStr("nationality"),
		&pgdb.Field[*bool]{Column: "is_disabled"},
		optStr("disability_type"),
		&pgdb.Field[*int64]{Column: "photograph_vnode_id"},
		&pgdb.Field[*string]{Column: "blood_group", Expression: "blood_group::text"},
		optStr("identification_mark"), optStr("present_address"), optStr("present_pin_code"),
		optStr("permanent_address"), optStr("permanent_pin_code"),
		optStr("emergency_contact_name"), optStr("emergency_contact_relation"), &pgdb.Field[*pgdb.PhoneNumber]{Column: "emergency_contact_mobile"},
		optStr("pf_number"), optStr("aadhar_number"), optStr("pan_number"),
		&pgdb.Field[*int64]{Column: "aadhar_vnode_id"},
		&pgdb.Field[*int64]{Column: "pan_vnode_id"},
		&pgdb.Field[*int64]{Column: "passport_vnode_id"},
		&pgdb.Field[*int64]{Column: "resume_vnode_id"},
		optStr("account_holder_name"), optStr("account_number"), optStr("account_ifsc_code"), optStr("account_type"),
		optStr("qualifications"),
		&pgdb.Field[*time.Time]{Column: "date_of_joining"},
		&pgdb.Field[*time.Time]{Column: "probation_end_date"},
		&pgdb.Field[*int64]{Column: "schedule_id"},
		&pgdb.Field[*string]{Column: "base_salary", Expression: "base_salary::text"},
		&pgdb.Field[*string]{Column: "hourly_wage", Expression: "hourly_wage::text"},
	}
	return &pgdb.Model{Schema: "hr", Table: "hr_employees", DefaultSearchField: "name", Fields: f}
}

func newModel(schema, table, search string) *pgdb.Model {
	return &pgdb.Model{Schema: schema, Table: table, DefaultSearchField: search, Fields: []pgdb.ModelField{}}
}

func exEmployeeModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr", Table: "hr_ex_employees", DefaultSearchField: "name", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[int64]{Column: "user_id", Required: true},
		&pgdb.Field[string]{Column: "name", Required: true},
		&pgdb.Field[pgdb.PhoneNumber]{Column: "mobile", Required: true},
		&pgdb.Field[string]{Column: "email", Required: true},
		&pgdb.Field[time.Time]{Column: "terminated_at", Required: true},
	}}
}
