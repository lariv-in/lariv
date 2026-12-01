package lib

import (
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// relationTestApp registers stand-ins for the company, transacting party and bank account models.
func relationTestApp() *core.App {
	app := &core.App{}
	companyID := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	company := &pgdb.Model{Schema: "companies", Table: "companies", DefaultSearchField: "name", Fields: []pgdb.ModelField{
		companyID, &pgdb.Field[string]{Column: "name", Required: true},
	}}
	partyCompanyID := &pgdb.Field[*int64]{Column: "company_id"}
	partyCompanyID.WithConstraints(pgdb.ManyToOne{ConstraintName: "company", Remote: company, RemoteField: companyID})
	party := &pgdb.Model{Schema: "transacting_party", Table: "transacting_parties", DefaultSearchField: "id", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}, partyCompanyID,
	}}
	bank := &pgdb.Model{Schema: "bank_accounts", Table: "bank_accounts", DefaultSearchField: "name", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}, &pgdb.Field[string]{Column: "name", Required: true},
	}}
	app.SetItem(party, "models", "lariv", "transacting_party")
	app.SetItem(bank, "models", "lariv", "bank_account")
	return app
}

// TestInvoiceSearchSchemaListsRelationPaths checks that every tab's search box autocompletes the
// paths Lucene traverses, so the editor does not flag them as unknown fields.
func TestInvoiceSearchSchemaListsRelationPaths(t *testing.T) {
	app := relationTestApp()
	for _, tab := range []string{"quotations", "draft", "posted", "cancelled"} {
		schema := invoiceSearchSchema(app, tab)
		for _, path := range []string{"transacting_party.company_id", "transacting_party.company.name", "bank_account.name"} {
			if !strings.Contains(schema, `"`+path+`"`) {
				t.Errorf("%s: schema lacks %s: %s", tab, path, schema)
			}
		}
	}
}

// TestInvoiceSearchWithoutRelationModels checks that missing related models only drop the paths.
func TestInvoiceSearchWithoutRelationModels(t *testing.T) {
	schema := invoiceSearchSchema(&core.App{}, "posted")
	if strings.Contains(schema, "transacting_party.") || !strings.Contains(schema, `"number"`) {
		t.Errorf("unexpected schema: %s", schema)
	}
}
