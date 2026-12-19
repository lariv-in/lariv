package lib

import (
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// creditNoteModel returns the pgdb.Model for finance_creditnotes.credit_notes.
func creditNoteModel() *pgdb.Model {
	return &pgdb.Model{
		Schema:             "finance_creditnotes",
		Table:              "credit_notes",
		DefaultSearchField: "credit_note_number",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[*string]{Column: "reason"},
			&pgdb.Field[string]{Column: "credit_note_number", Required: true},
			&pgdb.Field[*string]{Column: "original_note_number"},
			&pgdb.Field[*time.Time]{Column: "original_note_date", Type: "date"},
			&pgdb.Field[int64]{Column: "journal_entry_id", Required: true},
			&pgdb.Field[int64]{Column: "reversed_journal_entry_id", Required: true},
		},
	}
}

// installModels publishes the credit note model at models.finance_creditnotes.credit_note.
func installModels(app *core.App) {
	app.SetItem(creditNoteModel(), "models", busNamespace, "credit_note")
}

// luceneSchema returns the JSON schema used by the list search box, or "{}" if unavailable.
func luceneSchema(app *core.App) string {
	m, ok := app.GetItem[*pgdb.Model]("models", busNamespace, "credit_note")
	if !ok || m == nil {
		return "{}"
	}
	s, err := m.LuceneSchema()
	if err != nil {
		return "{}"
	}
	return s
}
