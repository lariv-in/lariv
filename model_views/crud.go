package model_views

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/getters"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// CreateOptions configures [Create].
type CreateOptions struct {
	App   *core.App
	Model core.AppGetter[pgdblib.Model]
	Next  core.AppGetter[http.Handler]

	// In is the context key for the input map[string]any (default "$in").
	In any
	// Record is the context key where the inserted row is stored (default "$record").
	Record any
	// ID is the context key where the inserted id is stored (default "$id").
	ID any
}

// Create inserts a row from the configured input map, stores the returned row
// under Record, and sets ID from the returned id column when present.
func Create(opts CreateOptions) http.Handler {
	inKey := contextKeyOr(opts.In, getters.ContextKeyIn)
	recordKey := contextKeyOr(opts.Record, defaultRecordKey)
	idKey := contextKeyOr(opts.ID, defaultIDKey)

	return run(opts.App, opts.Model, opts.Next, func(ctx context.Context, res resolved) (context.Context, error) {
		m := &res.model
		fields := returningFields(m)
		values := fieldValuesFromInput(m, inputMap(ctx, inKey), false)
		q := m.Insert(values...).Returning(fields...)
		record, err := queryOne(ctx, q, res.db, fields)
		if err != nil {
			return ctx, err
		}
		ctx = context.WithValue(ctx, recordKey, record)
		if id, ok := record["id"]; ok {
			ctx = context.WithValue(ctx, idKey, id)
		}
		return ctx, nil
	})
}

// UpdateOptions configures [Update].
type UpdateOptions struct {
	App   *core.App
	Model core.AppGetter[pgdblib.Model]
	Next  core.AppGetter[http.Handler]

	// In is the context key for the input map[string]any (default "$in").
	In any
	// ID is the context key for the target row id (default "$id").
	ID any
	// Record is the context key where the updated row is stored (default "$record").
	Record any
}

// Update applies input field values (except id) to the row identified by ID,
// then stores the returned row under Record.
func Update(opts UpdateOptions) http.Handler {
	inKey := contextKeyOr(opts.In, getters.ContextKeyIn)
	idKey := contextKeyOr(opts.ID, defaultIDKey)
	recordKey := contextKeyOr(opts.Record, defaultRecordKey)

	return run(opts.App, opts.Model, opts.Next, func(ctx context.Context, res resolved) (context.Context, error) {
		m := &res.model
		idCol, err := idField(m)
		if err != nil {
			return ctx, err
		}
		id, err := idFromContext(ctx, idKey)
		if err != nil {
			return ctx, err
		}
		fields := returningFields(m)
		values := fieldValuesFromInput(m, inputMap(ctx, inKey), true)
		q := m.Update(values...).Where(pgdblib.Eq(idCol, id)).Returning(fields...)
		record, err := queryOne(ctx, q, res.db, fields)
		if err != nil {
			if isNoRows(err) {
				return ctx, fmt.Errorf("model_views: record not found")
			}
			return ctx, err
		}
		return context.WithValue(ctx, recordKey, record), nil
	})
}

// DeleteOptions configures [Delete].
type DeleteOptions struct {
	App   *core.App
	Model core.AppGetter[pgdblib.Model]
	Next  core.AppGetter[http.Handler]

	// ID is the context key for the target row id (default "$id").
	ID any
	// Record is the context key where the deleted row is stored (default "$record").
	Record any
}

// Delete removes the row identified by ID and stores the returned row under Record.
func Delete(opts DeleteOptions) http.Handler {
	idKey := contextKeyOr(opts.ID, defaultIDKey)
	recordKey := contextKeyOr(opts.Record, defaultRecordKey)

	return run(opts.App, opts.Model, opts.Next, func(ctx context.Context, res resolved) (context.Context, error) {
		m := &res.model
		idCol, err := idField(m)
		if err != nil {
			return ctx, err
		}
		id, err := idFromContext(ctx, idKey)
		if err != nil {
			return ctx, err
		}
		fields := returningFields(m)
		q := m.Delete().Where(pgdblib.Eq(idCol, id)).Returning(fields...)
		record, err := queryOne(ctx, q, res.db, fields)
		if err != nil {
			if isNoRows(err) {
				return ctx, fmt.Errorf("model_views: record not found")
			}
			return ctx, err
		}
		return context.WithValue(ctx, recordKey, record), nil
	})
}

// ListOptions configures [List].
type ListOptions struct {
	App   *core.App
	Model core.AppGetter[pgdblib.Model]
	Next  core.AppGetter[http.Handler]

	// Records is the context key where the row list is stored (default "$records").
	Records any
}

// List selects every field of the model with no filter, limit, or offset, and
// stores the rows under Records.
func List(opts ListOptions) http.Handler {
	recordsKey := contextKeyOr(opts.Records, defaultRecordsKey)

	return run(opts.App, opts.Model, opts.Next, func(ctx context.Context, res resolved) (context.Context, error) {
		m := &res.model
		fields := returningFields(m)
		q := m.Select()
		records, err := queryAll(ctx, q, res.db, fields)
		if err != nil {
			return ctx, err
		}
		return context.WithValue(ctx, recordsKey, records), nil
	})
}

// GetDetailOptions configures [GetDetail].
type GetDetailOptions struct {
	App   *core.App
	Model core.AppGetter[pgdblib.Model]
	Next  core.AppGetter[http.Handler]

	// ID is the context key for the target row id (default "$id").
	ID any
	// Record is the context key where the loaded row is stored (default "$record").
	Record any
}

// GetDetail loads the row identified by ID and stores it under Record.
func GetDetail(opts GetDetailOptions) http.Handler {
	idKey := contextKeyOr(opts.ID, defaultIDKey)
	recordKey := contextKeyOr(opts.Record, defaultRecordKey)

	return run(opts.App, opts.Model, opts.Next, func(ctx context.Context, res resolved) (context.Context, error) {
		m := &res.model
		idCol, err := idField(m)
		if err != nil {
			return ctx, err
		}
		id, err := idFromContext(ctx, idKey)
		if err != nil {
			return ctx, err
		}
		fields := returningFields(m)
		q := m.Select().Where(pgdblib.Eq(idCol, id))
		record, err := queryOne(ctx, q, res.db, fields)
		if err != nil {
			if isNoRows(err) {
				return ctx, fmt.Errorf("model_views: record not found")
			}
			return ctx, err
		}
		return context.WithValue(ctx, recordKey, record), nil
	})
}
