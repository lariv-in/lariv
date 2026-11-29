package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// Job is one row of job_tracker.jobs.
type Job struct {
	ID                 int64
	CreatedAt          time.Time
	UpdatedAt          *time.Time
	Name               string
	CreatedByID        int64
	Remarks            *string
	TransactingPartyID int64
}

// JobLog is one row of job_tracker.job_logs.
type JobLog struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	JobID       int64
	CreatedByID int64
	Datetime    time.Time
	Description string
}

// JobWrite carries validated fields for creating or updating a job.
type JobWrite struct {
	Name               string
	CreatedByID        int64
	Remarks            string
	TransactingPartyID int64
}

// ValidationError marks user-correctable input failures (HTTP 422).
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }

// NotFoundError marks missing records (HTTP 404).
type NotFoundError struct {
	Message string
}

func (e NotFoundError) Error() string { return e.Message }

func installModels(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	app.SetItem(&pgdb.Model{
		Schema:             "job_tracker",
		Table:              "jobs",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[int64]{Column: "created_by_id", Required: true},
			&pgdb.Field[*string]{Column: "remarks"},
			&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
		},
	}, "models", "lariv", "job")

	app.SetItem(&pgdb.Model{
		Schema:             "job_tracker",
		Table:              "job_logs",
		DefaultSearchField: "description",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "job_id", Required: true},
			&pgdb.Field[int64]{Column: "created_by_id", Required: true},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[string]{Column: "description", Required: true},
		},
	}, "models", "lariv", "job_log")
	return nil
}
