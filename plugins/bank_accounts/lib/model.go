package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// BankAccount is one row of bank_accounts.bank_accounts.
type BankAccount struct {
	ID            int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	Name          string
	AccountNumber string
	Bank          *string
}

// BankAccountWrite carries validated fields for creating or updating a bank account.
type BankAccountWrite struct {
	Name          string
	AccountNumber string
	Bank          *string
}

// BankAccountModel returns the pgdb.Model registered at models.lariv.bank_account.
func BankAccountModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "bank_account")
	if !ok || model == nil {
		return nil, errors.New("bank_account model not found")
	}
	return model, nil
}

func installModels(app *core.App) {
	app.SetItem(&pgdb.Model{
		Schema:             "bank_accounts",
		Table:              "bank_accounts",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[string]{Column: "account_number", Required: true},
			&pgdb.Field[*string]{Column: "bank"},
		},
	}, "models", "lariv", "bank_account")
}
