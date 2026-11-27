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

// Contact is one row of contacts.contacts.
type Contact struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	CompanyID *int64
	Name      string
	Email     *string
	Phone     *string
	IsPrimary bool
}

// ContactWithCompany pairs a Contact with its joined company display name.
type ContactWithCompany struct {
	Contact
	CompanyName string
}

// ContactWrite carries validated fields for creating or updating a contact.
type ContactWrite struct {
	CompanyID *int64
	Name      string
	Email     *string
	Phone     *string
	IsPrimary bool
}

// Model returns the pgdb.Model registered at models.lariv.contact.
func Model(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "contact")
	if !ok || model == nil {
		return nil, errors.New("contact model not found")
	}
	return model, nil
}

func installModel(app *core.App) {
	id := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	createdAt := &pgdb.Field[*time.Time]{Column: "created_at"}
	updatedAt := &pgdb.Field[*time.Time]{Column: "updated_at"}
	companyID := &pgdb.Field[*int64]{Column: "company_id"}
	name := &pgdb.Field[string]{Column: "name", Required: true}
	email := &pgdb.Field[*string]{Column: "email"}
	phone := &pgdb.Field[*string]{Column: "phone"}
	isPrimary := &pgdb.Field[bool]{Column: "is_primary", HasDef: true}

	app.SetItem(&pgdb.Model{
		Schema:             "contacts",
		Table:              "contacts",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			id,
			createdAt,
			updatedAt,
			companyID,
			name,
			email,
			phone,
			isPrimary,
		},
	}, "models", "lariv", "contact")
}
