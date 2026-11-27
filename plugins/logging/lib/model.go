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
	KindCreate LogKind = "Create"
	KindUpdate LogKind = "Update"
	KindDelete LogKind = "Delete"
)

// Log is one row of logging.logs.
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

// installModel registers the Log model on app.
func installModel(app *core.App) {
	id := &pgdb.Field[int64]{Column: "id", HasDef: true}
	createdAt := &pgdb.Field[time.Time]{Column: "created_at", HasDef: true}
	schemaName := &pgdb.Field[string]{Column: "schema_name", Required: true}
	tableName := &pgdb.Field[string]{Column: "table_name", Required: true}
	rowID := &pgdb.Field[int64]{Column: "row_id", Required: true}
	logKind := &pgdb.Field[string]{Column: "log_kind", Required: true}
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
