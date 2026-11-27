package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Actor identifies the effective signed-in user for a request.
type Actor struct {
	UserID    int64
	Role      string
	Superuser bool
}

// Customer is one row of customer.customers.
// Exactly one of CompanyID or IndividualID is non-nil, matching IsIndividual.
type Customer struct {
	ID           int64
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	IsIndividual bool
	CompanyID    *int64
	IndividualID *int64
}

// CustomerRecord pairs a Customer with its resolved party display name, kind, and detail URL.
type CustomerRecord struct {
	Customer
	Name string
	Kind string
	Href string
}

// CustomerWrite carries party IDs for creating or updating a customer.
// Exactly one of CompanyID or IndividualID must be positive.
type CustomerWrite struct {
	CompanyID    int64
	IndividualID int64
}

// Model returns the pgdb.Model registered at models.lariv.customer.
func Model(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "customer")
	if !ok || model == nil {
		return nil, errors.New("customer model not found")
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

	app.SetItem(&pgdb.Model{
		Schema:             "customer",
		Table:              "customers",
		DefaultSearchField: "id",
		Fields: []pgdb.ModelField{
			id,
			createdAt,
			updatedAt,
			isIndividual,
			companyID,
			individualID,
		},
	}, "models", "lariv", "customer")
}
