package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// ListSearch is the resolved search box of an HR list. Plain text keeps each list's own substring
// match; field syntax such as reason:sick is evaluated against the list's base-table model.
type ListSearch struct {
	// Query is the trimmed text from the search box.
	Query string
	// Schema is the autocomplete schema JSON for the search box.
	Schema string
	// Error is a message to show when the query is not valid; the list then has no rows.
	Error string

	model   *pgdb.Model
	subSQL  string
	subArgs []any
}

// NewListSearch resolves query against model. A query the user must fix sets Error instead of
// failing; any other failure is returned.
func NewListSearch(ctx context.Context, q pgdb.DBTX, model *pgdb.Model, query string) (ListSearch, error) {
	s := ListSearch{Query: query, Schema: pgdb.LuceneSchemaJSON(model), model: model}
	if query == "" || !pgdb.IsLuceneQuery(query) {
		return s, nil
	}
	sub, args, err := pgdb.LuceneIDSubquery(ctx, q, model, query)
	if se, ok := errors.AsType[pgdb.SearchError](err); ok {
		s.Error = se.Message
		return s, nil
	} else if err != nil {
		return s, err
	}
	s.subSQL, s.subArgs = sub, args
	return s, nil
}

// Condition returns the WHERE condition for the search ("" when there is none) and args extended with
// what it needs. alias qualifies the list's base table. For plain text the condition is true when the
// pattern matches a text column of the model, or the extra predicate joined builds from the pattern's
// placeholder number (for example a joined user name).
func (s ListSearch) Condition(alias string, args []any, joined func(n int) string) (string, []any) {
	switch {
	case s.Error != "":
		return "FALSE", args
	case s.Query == "":
		return "", args
	case s.subSQL != "":
		id := "id"
		if alias != "" {
			id = alias + ".id"
		}
		cond := fmt.Sprintf("%s IN (%s)", id, pgdb.ShiftPlaceholders(s.subSQL, len(args)))
		return cond, append(args, s.subArgs...)
	default:
		args = append(args, pgdb.LikePattern(s.Query))
		n := len(args)
		parts := []string{s.model.PlainTextMatch(alias, n)}
		if joined != nil {
			if extra := joined(n); extra != "" {
				parts = append([]string{extra}, parts...)
			}
		}
		return "(" + strings.Join(parts, " OR ") + ")", args
	}
}

// HolidaySearchModel is the base-table model behind the holidays list search.
func HolidaySearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr", Table: "hr_holidays", DefaultSearchField: "title", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[string]{Column: "title", Required: true},
		&pgdb.Field[string]{Column: "description", Required: true},
		&pgdb.Field[time.Time]{Column: "date", Required: true},
	}}
}

// AttendanceSearchModel is the base-table model behind the attendance list search.
func AttendanceSearchModel() *pgdb.Model {
	// started_position and ended_position are geography columns, which text and field queries skip.
	return &pgdb.Model{Schema: "hr", Table: "hr_attendances", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[int64]{Column: "user_id", Required: true},
		&pgdb.Field[time.Time]{Column: "started_at", Required: true},
		&pgdb.Field[*time.Time]{Column: "ended_at"},
	}}
}

// LeaveSearchModel is the base-table model behind the leave applications lists search.
func LeaveSearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr", Table: "hr_leave_applications", DefaultSearchField: "reason", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[int64]{Column: "applied_by_id", Required: true},
		&pgdb.Field[time.Time]{Column: "date", Required: true},
		&pgdb.Field[string]{Column: "reason", Required: true},
		&pgdb.Field[string]{Column: "leave_type", Required: true},
	}}
}

// OvertimeSearchModel is the base-table model behind the overtime applications lists search.
func OvertimeSearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr", Table: "hr_overtime_applications", DefaultSearchField: "reason", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[*time.Time]{Column: "updated_at"},
		&pgdb.Field[int64]{Column: "user_id", Required: true},
		&pgdb.Field[time.Time]{Column: "start_time", Required: true},
		&pgdb.Field[time.Time]{Column: "end_time", Required: true},
		&pgdb.Field[*string]{Column: "reason"},
	}}
}

// ApprovedOvertimeSearchModel is the base-table model behind the approved overtime list search.
func ApprovedOvertimeSearchModel() *pgdb.Model {
	return &pgdb.Model{Schema: "hr", Table: "hr_approved_overtimes", Fields: []pgdb.ModelField{
		&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
		&pgdb.Field[*time.Time]{Column: "created_at"},
		&pgdb.Field[int64]{Column: "user_id", Required: true},
		&pgdb.Field[time.Time]{Column: "start_time", Required: true},
		&pgdb.Field[time.Time]{Column: "end_time", Required: true},
		&pgdb.Field[int64]{Column: "approved_by_id", Required: true},
		&pgdb.Field[time.Time]{Column: "approved_at", Required: true},
		&pgdb.Field[*int64]{Column: "overtime_application_id"},
	}}
}
