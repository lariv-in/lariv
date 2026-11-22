package model_views

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func scanRow(values []any, fields []pgdblib.ModelField) (map[string]any, error) {
	if len(values) != len(fields) {
		return nil, fmt.Errorf("model_views: expected %d columns, got %d", len(fields), len(values))
	}
	out := make(map[string]any, len(fields))
	for i, f := range fields {
		if f == nil {
			return nil, fmt.Errorf("model_views: nil field at index %d", i)
		}
		out[f.Name()] = values[i]
	}
	return out, nil
}

func queryOne(ctx context.Context, q interface {
	Query(context.Context, pgdblib.DBTX) (pgx.Rows, error)
}, db pgdblib.DBTX, fields []pgdblib.ModelField) (map[string]any, error) {
	rows, err := q.Query(ctx, db)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, pgx.ErrNoRows
	}
	vals, err := rows.Values()
	if err != nil {
		return nil, err
	}
	record, err := scanRow(vals, fields)
	if err != nil {
		return nil, err
	}
	if rows.Next() {
		return nil, fmt.Errorf("model_views: expected one row, got more")
	}
	return record, rows.Err()
}

func queryAll(ctx context.Context, q interface {
	Query(context.Context, pgdblib.DBTX) (pgx.Rows, error)
}, db pgdblib.DBTX, fields []pgdblib.ModelField) ([]map[string]any, error) {
	rows, err := q.Query(ctx, db)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []map[string]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		record, err := scanRow(vals, fields)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if records == nil {
		records = []map[string]any{}
	}
	return records, nil
}

func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
