package lib

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// LogKind records whether the audited statement inserted, updated, or deleted a row.
type LogKind string

const (
	// KindCreate marks an INSERT audit event.
	KindCreate LogKind = "Create"
	// KindUpdate marks an UPDATE audit event.
	KindUpdate LogKind = "Update"
	// KindDelete marks a DELETE audit event.
	KindDelete LogKind = "Delete"
)

// Log is one row of logging.logs joined with its schema and table names from logging.log_tables.
type Log struct {
	ID          int64
	CreatedAt   time.Time
	SchemaName  string
	TableName   string
	RowID       int64
	LogKind     LogKind
	UserID      *int64
	CompanyID   *int64
	Description json.RawMessage
}

// Model returns the Log column catalog stored at models / logging / log.
func Model(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "logging", "log")
	if !ok || model == nil {
		return nil, errors.New("logging log model not found")
	}
	return model, nil
}

// LogTableModel returns the LogTable column catalog stored at models / logging / log_table.
func LogTableModel(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "logging", "log_table")
	if !ok || model == nil {
		return nil, errors.New("logging log_table model not found")
	}
	return model, nil
}

// installModel registers the LogTable and Log models on app.
func installModel(app *core.App) {
	logTableID := &pgdb.Field[int16]{Column: "id", HasDef: true}
	logTableSchema := &pgdb.Field[string]{Column: "schema_name", Required: true}
	logTableName := &pgdb.Field[string]{Column: "table_name", Required: true}
	logTableModel := &pgdb.Model{
		Schema:             "logging",
		Table:              "log_tables",
		DefaultSearchField: "table_name",
		Fields: []pgdb.ModelField{
			logTableID,
			logTableSchema,
			logTableName,
		},
	}
	app.SetItem(logTableModel, "models", "logging", "log_table")

	id := &pgdb.Field[int64]{Column: "id", HasDef: true}
	createdAt := &pgdb.Field[time.Time]{Column: "created_at", HasDef: true}
	tableID := &pgdb.Field[int16]{Column: "table_id", Required: true}
	tableID.WithConstraints(pgdb.ManyToOne{
		ConstraintName: "table",
		Remote:         logTableModel,
		RemoteField:    logTableID,
	})
	schemaName := &pgdb.Field[string]{
		Column:     "schema_name",
		Expression: "SELECT t.schema_name FROM logging.log_tables t WHERE t.id = table_id",
	}
	tableName := &pgdb.Field[string]{
		Column:     "table_name",
		Expression: "SELECT t.table_name FROM logging.log_tables t WHERE t.id = table_id",
	}
	rowID := &pgdb.Field[int64]{Column: "row_id", Required: true}
	logKind := &pgdb.Field[string]{
		Column:     "log_kind",
		Expression: "log_kind::text",
	}
	userID := &pgdb.Field[*int64]{Column: "user_id"}
	companyID := &pgdb.Field[*int64]{Column: "company_id"}
	description := &pgdb.Field[json.RawMessage]{Column: "description", Type: "jsonb", Required: true}
	descriptionText := &pgdb.Field[string]{Column: "description_text", Expression: "description::text"}

	if userModel, ok := app.GetItem[*pgdb.Model]("models", "lariv", "user"); ok && userModel != nil {
		if userIDField, ok := userModel.Field("id"); ok && userIDField != nil {
			userID.WithConstraints(pgdb.ManyToOne{
				ConstraintName: "user",
				Remote:         userModel,
				RemoteField:    userIDField,
			})
		}
	}

	app.SetItem(&pgdb.Model{
		Schema:             "logging",
		Table:              "logs",
		DefaultSearchField: "table_name",
		Fields: []pgdb.ModelField{
			id,
			createdAt,
			tableID,
			schemaName,
			tableName,
			rowID,
			logKind,
			userID,
			companyID,
			description,
			descriptionText,
		},
	}, "models", "logging", "log")
}
