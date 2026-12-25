package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Address is one row of addresses.addresses. District, StateName, and OfficeName are read-only
// values joined from addresses.pin_codes through PinCode.
type Address struct {
	ID         int64
	CreatedAt  *time.Time
	UpdatedAt  *time.Time
	Label      string
	Line1      string
	Line2      string
	Landmark   string
	City       string
	PinCode    string
	OfficeName string
	District   string
	StateName  string
}

// AddressWrite carries fields for creating or updating an address.
type AddressWrite struct {
	Label    string
	Line1    string
	Line2    string
	Landmark string
	City     string
	PinCode  string
}

// PinCode is one row of addresses.pin_codes: a unique postal code entry imported from CSV.
type PinCode struct {
	ID           int64
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
	PinCode      string
	OfficeName   *string
	OfficeType   *string
	Delivery     *string
	District     *string
	StateName    *string
	CircleName   *string
	RegionName   *string
	DivisionName *string
	Latitude     *float64
	Longitude    *float64
}

// DisplayLabel is the label shown in pin-code pickers: "PIN — District, State".
func (p PinCode) DisplayLabel() string {
	return pinCodeLabel(p.PinCode, derefStr(p.District), derefStr(p.StateName))
}

// PinCodeImportResult summarizes one CSV import run.
type PinCodeImportResult struct {
	TotalRows     int
	ImportedCount int
	SkippedRows   int
}

// AddressModel returns the pgdb.Model registered at models.lariv.address.
func AddressModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "address")
	if !ok || model == nil {
		return nil, errors.New("address model not found")
	}
	return model, nil
}

// PinCodeModel returns the pgdb.Model registered at models.lariv.pin_code.
func PinCodeModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "pin_code")
	if !ok || model == nil {
		return nil, errors.New("pin_code model not found")
	}
	return model, nil
}

func installModels(app *core.App) {
	// Pin code is a code, so search by case-insensitive substring (ILIKE), not trigram similarity.
	pin := &pgdb.Field[string]{Column: "pincode", Required: true, SubstringSearch: true}
	app.SetItem(&pgdb.Model{
		Schema:             "addresses",
		Table:              "pin_codes",
		DefaultSearchField: "pincode",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			pin,
			&pgdb.Field[*string]{Column: "office_name"},
			&pgdb.Field[*string]{Column: "office_type"},
			&pgdb.Field[*string]{Column: "delivery"},
			&pgdb.Field[*string]{Column: "district"},
			&pgdb.Field[*string]{Column: "state_name"},
			&pgdb.Field[*string]{Column: "circle_name"},
			&pgdb.Field[*string]{Column: "region_name"},
			&pgdb.Field[*string]{Column: "division_name"},
		},
	}, "models", "lariv", "pin_code")

	pinModel, _ := PinCodeModel(app)
	addrPin := &pgdb.Field[string]{Column: "pincode", Required: true, SubstringSearch: true}
	if pinModel != nil {
		// Lucene queries traverse the pin code relation: pin_code.district:mumbai.
		addrPin.WithConstraints(pgdb.ManyToOne{
			ConstraintName: "pin_code",
			Remote:         pinModel,
			RemoteField:    pin,
		})
	}
	app.SetItem(&pgdb.Model{
		Schema:             "addresses",
		Table:              "addresses",
		DefaultSearchField: "label",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "label", Required: true},
			&pgdb.Field[string]{Column: "line_1", Required: true},
			&pgdb.Field[*string]{Column: "line_2"},
			&pgdb.Field[*string]{Column: "landmark"},
			&pgdb.Field[*string]{Column: "city"},
			addrPin,
		},
	}, "models", "lariv", "address")
}
