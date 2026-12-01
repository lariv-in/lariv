package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

type BalanceType string

const (
	BalanceDebit  BalanceType = "Debit"
	BalanceCredit BalanceType = "Credit"
)

type Account struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Name        string
	Code        int32
	IsGroup     bool
	BalanceType BalanceType
	ParentID    *int64
}

type Currency struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	Code      int32
	Name      string
	Symbol    string
	MinorUnit int32
}

type Journal struct {
	ID         int64
	CreatedAt  *time.Time
	UpdatedAt  *time.Time
	Name       string
	IsActive   bool
	IsMutable  bool
	CurrencyID int64
}

type SourceDoc struct {
	ID            int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	SourceDocType string
	SourceDocID   int64
}

type JournalEntry struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Datetime    time.Time
	SourceDocID int64
	JournalID   int64
}

type JournalEntryItem struct {
	ID             int64
	CreatedAt      *time.Time
	UpdatedAt      *time.Time
	Datetime       time.Time
	AccountID      int64
	Amount         formula.Decimal
	JournalEntryID int64
}

type AccountingPreferences struct {
	ID                int64
	CreatedAt         *time.Time
	UpdatedAt         *time.Time
	DefaultCurrencyID *int64
}

type CustomSourceDoc struct {
	ID              int64
	CreatedAt       *time.Time
	UpdatedAt       *time.Time
	Title           string
	Content         string
	CreatedByID     int64
	JournalEntryID  int64
	AttachedVNodeID *int64
}

type CustomSourceDocTemplate struct {
	ID              int64
	CreatedAt       *time.Time
	UpdatedAt       *time.Time
	Name            string
	Remarks         *string
	Variables       string
	AttachedVNodeID *int64
}

type CustomSourceDocJournalItemTemplate struct {
	ID                        int64
	CreatedAt                 *time.Time
	UpdatedAt                 *time.Time
	CustomSourceDocTemplateID int64
	AccountID                 int64
	Formula                   string
}

func installModels(app *core.App) {
	app.SetItem(&pgdb.Model{
		Schema:             "finance_accounts",
		Table:              "accounts",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[int32]{Column: "code", Required: true},
			&pgdb.Field[bool]{Column: "is_group", Required: true},
			&pgdb.Field[string]{Column: "balance_type", Required: true, Expression: "balance_type::text"},
			&pgdb.Field[*int64]{Column: "parent_id"},
		},
	}, "models", busNamespace, "account")

	app.SetItem(&pgdb.Model{
		Schema:             "finance_accounts",
		Table:              "currencies",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[int32]{Column: "code", Required: true},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[string]{Column: "symbol", Required: true},
			&pgdb.Field[int32]{Column: "minor_unit", Required: true},
		},
	}, "models", busNamespace, "currency")

	app.SetItem(&pgdb.Model{
		Schema:             "finance_accounts",
		Table:              "journals",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[bool]{Column: "is_active", Required: true},
			&pgdb.Field[bool]{Column: "is_mutable", Required: true},
			&pgdb.Field[int64]{Column: "currency_id", Required: true},
		},
	}, "models", busNamespace, "journal")

	app.SetItem(&pgdb.Model{
		Schema:             "finance_accounts",
		Table:              "journal_entries",
		DefaultSearchField: "id",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[int64]{Column: "source_doc_id", Required: true},
			&pgdb.Field[int64]{Column: "journal_id", Required: true},
		},
	}, "models", busNamespace, "journal_entry")

	app.SetItem(&pgdb.Model{
		Schema:             "finance_accounts",
		Table:              "source_docs",
		DefaultSearchField: "source_doc_type",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "source_doc_type", Required: true},
			&pgdb.Field[int64]{Column: "source_doc_id", Required: true},
		},
	}, "models", busNamespace, "source_doc")

	app.SetItem(&pgdb.Model{
		Schema:             "finance_accounts",
		Table:              "custom_source_docs",
		DefaultSearchField: "title",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "title", Required: true},
			&pgdb.Field[string]{Column: "content", Required: true},
			&pgdb.Field[int64]{Column: "created_by_id", Required: true},
			&pgdb.Field[int64]{Column: "journal_entry_id", Required: true},
			&pgdb.Field[*int64]{Column: "attached_vnode_id"},
		},
	}, "models", busNamespace, "custom_source_doc")

	app.SetItem(&pgdb.Model{
		Schema:             "finance_accounts",
		Table:              "custom_source_doc_templates",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[*string]{Column: "remarks"},
			&pgdb.Field[string]{Column: "variables", Required: true},
			&pgdb.Field[*int64]{Column: "attached_vnode_id"},
		},
	}, "models", busNamespace, "custom_source_doc_template")
}
