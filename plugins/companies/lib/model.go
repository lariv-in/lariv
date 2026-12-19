package lib

import (
	"errors"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Company is one row of companies.companies.
type Company struct {
	ID            int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	Name          string
	AddressLine1  *string
	AddressLine2  *string
	City          *string
	Pincode       *string
	State         *string           // Canonical unpadded GST state code (or legacy free-form text).
	Website       *string
	GSTIN         *string
	CIN           *string
	PAN           *string
	Phone         *pgdb.PhoneNumber // Normalized phone number stored as text.
	Email         *string
	LogoVNodeID   *int64            // Optional FK to filesystem.filesystem_nodes(id).
	BankAccountID *int64            // Optional FK to bank_accounts.bank_accounts(id).
}

// FormattedAddressForTypst joins non-empty address parts with Typst line breaks (` \ `)
// for invoice PDF templates.
func (c Company) FormattedAddressForTypst() string {
	var stateLabel string
	if c.State != nil && strings.TrimSpace(*c.State) != "" {
		stateLabel = StateWithCode(*c.State, "")
	}
	raw := []string{
		derefTrim(c.AddressLine1),
		derefTrim(c.AddressLine2),
		derefTrim(c.City),
		derefTrim(c.Pincode),
		strings.TrimSpace(stateLabel),
	}
	parts := make([]string, 0, len(raw))
	for _, p := range raw {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ` \ `)
}

func derefTrim(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

// CompanyWrite carries validated fields for creating or updating a company.
type CompanyWrite struct {
	Name          string
	AddressLine1  *string
	AddressLine2  *string
	City          *string
	Pincode       *string
	State         *string
	Website       *string
	GSTIN         *string
	CIN           *string
	PAN           *string
	Phone         *pgdb.PhoneNumber
	Email         *string
	LogoVNodeID   *int64
	BankAccountID *int64
}

// Model returns the pgdb.Model registered at models.lariv.company.
func Model(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "company")
	if !ok || model == nil {
		return nil, errors.New("company model not found")
	}
	return model, nil
}

func installModel(app *core.App) {
	id := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	createdAt := &pgdb.Field[*time.Time]{Column: "created_at"}
	updatedAt := &pgdb.Field[*time.Time]{Column: "updated_at"}
	name := &pgdb.Field[string]{Column: "name", Required: true}
	addressLine1 := &pgdb.Field[*string]{Column: "address_line_1"}
	addressLine2 := &pgdb.Field[*string]{Column: "address_line_2"}
	city := &pgdb.Field[*string]{Column: "city"}
	pincode := &pgdb.Field[*string]{Column: "pincode"}
	state := &pgdb.Field[*string]{Column: "state"}
	website := &pgdb.Field[*string]{Column: "website"}
	gstin := &pgdb.Field[*string]{Column: "gstin"}
	cin := &pgdb.Field[*string]{Column: "cin"}
	pan := &pgdb.Field[*string]{Column: "pan"}
	phone := &pgdb.Field[*pgdb.PhoneNumber]{Column: "phone"}
	email := &pgdb.Field[*string]{Column: "email"}
	logoVNodeID := &pgdb.Field[*int64]{Column: "logo_vnode_id"}
	bankAccountID := &pgdb.Field[*int64]{Column: "bank_account_id"}

	app.SetItem(&pgdb.Model{
		Schema:             "companies",
		Table:              "companies",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			id,
			createdAt,
			updatedAt,
			name,
			addressLine1,
			addressLine2,
			city,
			pincode,
			state,
			website,
			gstin,
			cin,
			pan,
			phone,
			email,
			logoVNodeID,
			bankAccountID,
		},
	}, "models", "lariv", "company")
}
