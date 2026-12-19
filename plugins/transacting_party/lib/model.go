package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// TransactingParty is one row of transacting_party.transacting_parties.
// Exactly one of CompanyID or IndividualID is non-nil, matching IsIndividual.
type TransactingParty struct {
	ID           int64
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	IsIndividual bool
	CompanyID    *int64
	IndividualID *int64
}

// TransactingPartyRecord pairs a TransactingParty with its resolved party display name, kind ("Company" or "Contact"), and detail URL (companies.detail or contacts.detail).
type TransactingPartyRecord struct {
	TransactingParty
	Name string
	Kind string
	Href string
}

// TransactingPartyWrite carries party IDs for creating or updating a transacting party.
// Exactly one of CompanyID or IndividualID must be positive.
type TransactingPartyWrite struct {
	CompanyID    int64
	IndividualID int64
}

// Model returns the pgdb.Model registered at models.lariv.transacting_party.
func Model(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "transacting_party")
	if !ok || model == nil {
		return nil, errors.New("transacting party model not found")
	}
	return model, nil
}

func installModel(app *core.App) {
	id := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	createdAt := &pgdb.Field[*time.Time]{Column: "created_at"}
	updatedAt := &pgdb.Field[*time.Time]{Column: "updated_at"}
	isIndividual := &pgdb.Field[bool]{Column: "is_individual", Required: true}
	companyID := &pgdb.Field[*int64]{Column: "company_id"}
	individualID := &pgdb.Field[*int64]{Column: "individual_id"}

	// Lucene queries traverse these relations: company.name:acme, individual.email:x.
	attachRelation(app, companyID, "company", "company")
	attachRelation(app, individualID, "individual", "contact")

	app.SetItem(&pgdb.Model{
		Schema:             "transacting_party",
		Table:              "transacting_parties",
		DefaultSearchField: "id",
		Fields: []pgdb.ModelField{
			id,
			createdAt,
			updatedAt,
			isIndividual,
			companyID,
			individualID,
		},
	}, "models", "lariv", "transacting_party")
}

// attachRelation declares field as a many-to-one relation named name to the id of the model
// registered under remoteKey, when that model is on the bus.
func attachRelation(app *core.App, field *pgdb.Field[*int64], name, remoteKey string) {
	remote, ok := app.GetItem[*pgdb.Model]("models", "lariv", remoteKey)
	if !ok || remote == nil {
		return
	}
	remoteID, ok := remote.Field("id")
	if !ok || remoteID == nil {
		return
	}
	field.WithConstraints(pgdb.ManyToOne{
		ConstraintName: name,
		Remote:         remote,
		RemoteField:    remoteID,
	})
}
