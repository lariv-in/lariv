package lib

import (
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// TestPartyModelRelatesToCompanyAndContact checks that searches can traverse from a party to its
// company or individual when those models are registered, and still install when they are not.
func TestPartyModelRelatesToCompanyAndContact(t *testing.T) {
	app := &core.App{}
	installModel(app)
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	if schema, _ := m.LuceneSchema(); strings.Contains(schema, "company.") {
		t.Fatalf("no company model registered, yet schema has relation paths: %s", schema)
	}

	app = &core.App{}
	for key, table := range map[string]string{"company": "companies", "contact": "contacts"} {
		app.SetItem(&pgdb.Model{Schema: table, Table: table, DefaultSearchField: "name", Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[string]{Column: "name"},
		}}, "models", "lariv", key)
	}
	installModel(app)
	m, err = Model(app)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := m.LuceneSchema()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"company.name", "individual.name"} {
		if !strings.Contains(schema, `"`+path+`"`) {
			t.Errorf("schema lacks %s: %s", path, schema)
		}
	}
}
