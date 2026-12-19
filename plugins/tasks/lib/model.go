package lib

import (
	"errors"
	"fmt"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const (
	modelTaskStatus           = "task_status"
	modelTask                 = "task"
	modelTaskAttachment       = "task_attachment"
	modelTaskLog              = "task_log"
	modelTaskUpdate           = "task_update"
	modelPeriodicTask         = "periodic_task"
	modelPeriodicTaskInstance = "periodic_task_instance"
)

// ValidationError is a form error rendered with HTTP 422.
type ValidationError struct{ Message string }

// Error returns the validation failure message.
func (e ValidationError) Error() string { return e.Message }

// NotFoundError is a missing row.
type NotFoundError struct{ Message string }

// Error returns the missing-row message.
func (e NotFoundError) Error() string { return e.Message }

func modelFromBus(app *core.App, key string) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", key)
	if !ok || model == nil {
		return nil, fmt.Errorf("tasks model %q not found", key)
	}
	return model, nil
}

// installModels registers the seven pgdb.Model catalogs under models.lariv.*.
// Note that periodic_task and periodic_task_instance declare created_by_id,
// which is not yet present in SQL migrations v1–v4.
func installModels(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	app.SetItem(&pgdb.Model{
		Schema:             "tasks",
		Table:              "task_statuses",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[int32]{Column: "color", Required: true},
		},
	}, "models", "lariv", modelTaskStatus)

	app.SetItem(&pgdb.Model{
		Schema:             "tasks",
		Table:              "tasks",
		DefaultSearchField: "title",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "title", Required: true},
			&pgdb.Field[string]{Column: "description", Required: true},
			&pgdb.Field[*int64]{Column: "created_by_id"},
			&pgdb.Field[int64]{Column: "assigned_to_id", Required: true},
			&pgdb.Field[int64]{Column: "status_id", Required: true},
			&pgdb.Field[int32]{Column: "priority", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "due_datetime", Required: true},
			&pgdb.Field[string]{Column: "path", Expression: "path::text", Required: true},
		},
	}, "models", "lariv", modelTask)

	app.SetItem(&pgdb.Model{
		Schema: "tasks",
		Table:  "task_attachments",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "task_id", Required: true},
			&pgdb.Field[int64]{Column: "v_node_id", Required: true},
		},
	}, "models", "lariv", modelTaskAttachment)

	app.SetItem(&pgdb.Model{
		Schema:             "tasks",
		Table:              "task_logs",
		DefaultSearchField: "description",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[*int64]{Column: "task_id"},
			&pgdb.Field[*int64]{Column: "periodic_task_instance_id"},
			&pgdb.Field[string]{Column: "description", Required: true},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
		},
	}, "models", "lariv", modelTaskLog)

	app.SetItem(&pgdb.Model{
		Schema:             "tasks",
		Table:              "task_updates",
		DefaultSearchField: "description",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "task_id", Required: true},
			&pgdb.Field[int64]{Column: "created_by_id", Required: true},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[string]{Column: "description", Required: true},
		},
	}, "models", "lariv", modelTaskUpdate)

	app.SetItem(&pgdb.Model{
		Schema:             "tasks",
		Table:              "periodic_tasks",
		DefaultSearchField: "title",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "title", Required: true},
			&pgdb.Field[string]{Column: "description", Required: true},
			&pgdb.Field[*int64]{Column: "created_by_id"},
			&pgdb.Field[int64]{Column: "assigned_to_id", Required: true},
			&pgdb.Field[int64]{Column: "status_id", Required: true},
			&pgdb.Field[*int64]{Column: "parent_id"},
			&pgdb.Field[int32]{Column: "priority", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "due_datetime", Required: true},
			&pgdb.Field[int64]{Column: "frequency", Required: true},
			&pgdb.Field[time.Time]{Column: "last_added_at", Required: true},
		},
	}, "models", "lariv", modelPeriodicTask)

	app.SetItem(&pgdb.Model{
		Schema:             "tasks",
		Table:              "periodic_task_instances",
		DefaultSearchField: "title",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "periodic_task_id", Required: true},
			&pgdb.Field[string]{Column: "title", Required: true},
			&pgdb.Field[string]{Column: "description", Required: true},
			&pgdb.Field[*int64]{Column: "created_by_id"},
			&pgdb.Field[int64]{Column: "assigned_to_id", Required: true},
			&pgdb.Field[int64]{Column: "status_id", Required: true},
			&pgdb.Field[*int64]{Column: "parent_id"},
			&pgdb.Field[int32]{Column: "priority", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "due_datetime", Required: true},
		},
	}, "models", "lariv", modelPeriodicTaskInstance)
	return nil
}

func luceneSchema(app *core.App, key string) string {
	model, err := modelFromBus(app, key)
	if err != nil {
		return ""
	}
	schema, err := model.LuceneSchema()
	if err != nil {
		return ""
	}
	return schema
}
