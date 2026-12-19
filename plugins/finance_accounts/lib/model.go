package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// BalanceType indicates an account's normal balance side in the chart of accounts.
type BalanceType string

const (
	// BalanceDebit denotes a debit-normal account.
	BalanceDebit BalanceType = "Debit"
	// BalanceCredit denotes a credit-normal account.
	BalanceCredit BalanceType = "Credit"
)

// Account mirrors a row in finance_accounts.accounts.
type Account struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Name        string
	Code        int32 // Unique numeric account code; used to seed parent-child hierarchy.
	IsGroup     bool  // True for container accounts that cannot receive direct postings.
	BalanceType BalanceType
	ParentID    *int64
}

// Currency mirrors a row in finance_accounts.currencies (seeded with ISO 4217 entries).
type Currency struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	Code      int32 // Unique ISO 4217 numeric code.
	Name      string
	Symbol    string
	MinorUnit int32 // Number of fractional decimal digits (0-6 in forms).
}

// Journal mirrors a row in finance_accounts.journals.
type Journal struct {
	ID         int64
	CreatedAt  *time.Time
	UpdatedAt  *time.Time
	Name       string
	IsActive   bool
	IsMutable  bool // Controls whether manual entry creation and entry deletion are allowed.
	CurrencyID int64
}

// SourceDoc mirrors a row in finance_accounts.source_docs linking a journal entry
// to the originating document type and primary key.
type SourceDoc struct {
	ID            int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	SourceDocType string
	SourceDocID   int64
}

// JournalEntry mirrors a row in finance_accounts.journal_entries.
type JournalEntry struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Datetime    time.Time
	SourceDocID int64
	JournalID   int64
}

// JournalEntryItem mirrors a single signed posting line in finance_accounts.journal_entry_items
// (positive for debit, negative for credit).
type JournalEntryItem struct {
	ID             int64
	CreatedAt      *time.Time
	UpdatedAt      *time.Time
	Datetime       time.Time
	AccountID      int64
	Amount         formula.Decimal
	JournalEntryID int64
}

// AccountingPreferences mirrors the singleton row (id = 1) in finance_accounts.accounting_preferences.
type AccountingPreferences struct {
	ID                int64
	CreatedAt         *time.Time
	UpdatedAt         *time.Time
	DefaultCurrencyID *int64
}

// CustomSourceDoc mirrors a manual transaction row in finance_accounts.custom_source_docs.
type CustomSourceDoc struct {
	ID              int64
	CreatedAt       *time.Time
	UpdatedAt       *time.Time
	Title           string
	Content         string
	CreatedByID     int64
	JournalEntryID  int64 // Unique FK to the paired journal_entries row.
	AttachedVNodeID *int64
}

// CustomSourceDocTemplate mirrors a reusable transaction template in finance_accounts.custom_source_doc_templates.
type CustomSourceDocTemplate struct {
	ID              int64
	CreatedAt       *time.Time
	UpdatedAt       *time.Time
	Name            string
	Remarks         *string
	Variables       string // JSON-encoded formula.VariableSchema object.
	AttachedVNodeID *int64
}

// CustomSourceDocJournalItemTemplate mirrors a formula-based posting line belonging to a transaction template.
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
