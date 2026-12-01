package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// BankAccount is one row of bank_accounts.bank_accounts. BankName and BranchName are read-only
// values joined from bank_accounts.banks through IfscCode.
type BankAccount struct {
	ID            int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	Name          string
	AccountNumber string
	IfscCode      string
	BankName      string
	BranchName    string
}

// BankAccountWrite carries validated fields for creating or updating a bank account.
type BankAccountWrite struct {
	Name          string
	AccountNumber string
	IfscCode      string
}

// Bank is one row of bank_accounts.banks: a single bank branch identified by its IFSC.
type Bank struct {
	ID         int64
	CreatedAt  *time.Time
	UpdatedAt  *time.Time
	BankName   *string
	BankCode   string
	IFSC       string
	BranchName *string
	Center     *string
	District   *string
	State      *string
	Address    *string
	Contact    *string
	IMPS       bool
	RTGS       bool
	City       *string
	ISO3166    *string
	NEFT       bool
	MICR       *string
	UPI        bool
	Swift      *string
	ACHCredit  bool
	ACHDebit   bool
	APBS       bool
	NACHDebit  bool
	BankType   *string
}

// DisplayLabel is the label shown in IFSC pickers: "IFSC — Bank / Branch".
func (b Bank) DisplayLabel() string {
	return bankLabel(b.IFSC, derefStr(b.BankName), derefStr(b.BranchName))
}

// BankAccountModel returns the pgdb.Model registered at models.lariv.bank_account.
func BankAccountModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "bank_account")
	if !ok || model == nil {
		return nil, errors.New("bank_account model not found")
	}
	return model, nil
}

// BankModel returns the pgdb.Model registered at models.lariv.bank.
func BankModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "bank")
	if !ok || model == nil {
		return nil, errors.New("bank model not found")
	}
	return model, nil
}

func installModels(app *core.App) {
	// IFSC is a code, so it searches by case-insensitive substring (ILIKE), not trigram similarity.
	ifsc := &pgdb.Field[string]{Column: "ifsc", Required: true, SubstringSearch: true}
	app.SetItem(&pgdb.Model{
		Schema:             "bank_accounts",
		Table:              "banks",
		DefaultSearchField: "ifsc",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[*string]{Column: "bank_name"},
			&pgdb.Field[string]{Column: "bank_code", Required: true},
			ifsc,
			&pgdb.Field[*string]{Column: "branch_name"},
			&pgdb.Field[*string]{Column: "center"},
			&pgdb.Field[*string]{Column: "district"},
			&pgdb.Field[*string]{Column: "state"},
			&pgdb.Field[*string]{Column: "city"},
			&pgdb.Field[*string]{Column: "micr"},
			&pgdb.Field[*string]{Column: "swift"},
			&pgdb.Field[*string]{Column: "bank_type"},
			&pgdb.Field[bool]{Column: "imps"},
			&pgdb.Field[bool]{Column: "rtgs"},
			&pgdb.Field[bool]{Column: "neft"},
			&pgdb.Field[bool]{Column: "upi"},
		},
	}, "models", "lariv", "bank")

	bank, _ := BankModel(app)
	ifscCode := &pgdb.Field[*string]{Column: "ifsc_code", SubstringSearch: true}
	if bank != nil {
		// Lucene queries traverse the bank: bank.bank_name:hdfc.
		ifscCode.WithConstraints(pgdb.ManyToOne{
			ConstraintName: "bank",
			Remote:         bank,
			RemoteField:    ifsc,
		})
	}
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
			ifscCode,
		},
	}, "models", "lariv", "bank_account")
}
