package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// ErrNotFound is returned when a requested audit log row does not exist.
var ErrNotFound = errors.New("log entry not found")

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

// ValidationError is returned for invalid user input such as malformed Lucene search syntax.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}

func validationf(format string, args ...any) error {
	return ValidationError{Message: fmt.Sprintf(format, args...)}
}

// ListFilter controls querying, sorting, and pagination of audit logs.
type ListFilter struct {
	Query          string
	Sort           string
	Page           int
	PageSize       int
	Extra          []pgdb.Expr
	EnabledColumns map[string]bool
}

// ListResult is one page of audit logs plus pagination metadata.
type ListResult struct {
	Logs  []Log
	Total int64
	Page  int
	Pages int
	Sort  string
}

// NormalizeSort maps an incoming sort parameter to one of the supported canonical sort specs.
func NormalizeSort(raw string) string {
	switch strings.TrimSpace(raw) {
	case "CreatedAt ASC":
		return "CreatedAt ASC"
	case "SchemaName DESC":
		return "SchemaName DESC"
	case "SchemaName ASC", "SchemaName":
		return "SchemaName ASC"
	case "TableName DESC":
		return "TableName DESC"
	case "TableName ASC", "TableName":
		return "TableName ASC"
	case "LogKind DESC":
		return "LogKind DESC"
	case "LogKind ASC", "LogKind":
		return "LogKind ASC"
	default:
		return "CreatedAt DESC"
	}
}

func sortColumnAndDir(sort string) (string, pgdb.Direction) {
	switch NormalizeSort(sort) {
	case "CreatedAt ASC":
		return "created_at", pgdb.Asc
	case "SchemaName DESC":
		return "schema_name", pgdb.Desc
	case "SchemaName ASC":
		return "schema_name", pgdb.Asc
	case "TableName DESC":
		return "table_name", pgdb.Desc
	case "TableName ASC":
		return "table_name", pgdb.Asc
	case "LogKind DESC":
		return "log_kind", pgdb.Desc
	case "LogKind ASC":
		return "log_kind", pgdb.Asc
	default:
		return "created_at", pgdb.Desc
	}
}

func logColumns(model *pgdb.Model) ([]pgdb.ModelField, error) {
	names := []string{"id", "created_at", "schema_name", "table_name", "row_id", "log_kind", "user_id", "company_id", "description"}
	cols := make([]pgdb.ModelField, len(names))
	for i, name := range names {
		f, ok := model.Field(name)
		if !ok || f == nil {
			return nil, fmt.Errorf("logging model missing field %q", name)
		}
		cols[i] = f
	}
	return cols, nil
}

func filteredLogQuery(model *pgdb.Model, filter ListFilter, cols []pgdb.ModelField) (*pgdb.Query, error) {
	q := model.Select(cols...)
	if query := strings.TrimSpace(filter.Query); query != "" {
		pred, err := model.EvaluateLucene(query)
		if err != nil {
			return nil, validationf("invalid search: %v", err)
		}
		q = q.Where(pred)
	}
	for _, extra := range filter.Extra {
		if extra != nil {
			q = q.Where(extra)
		}
	}
	return q, nil
}

// LoadLogs queries one page of audit log rows.
func LoadLogs(ctx context.Context, app *core.App, pool *pgxpool.Pool, filter ListFilter) (ListResult, error) {
	model, err := Model(app)
	if err != nil {
		return ListResult{}, err
	}
	if pool == nil {
		return ListResult{}, errors.New("pg database pool not found; is lariv.pgdb installed?")
	}

	sort := NormalizeSort(filter.Sort)
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	idField, ok := model.Field("id")
	if !ok || idField == nil {
		return ListResult{}, errors.New("logging model missing id field")
	}
	countQuery, err := filteredLogQuery(model, filter, []pgdb.ModelField{idField})
	if err != nil {
		return ListResult{}, err
	}
	countSQL, countArgs, err := countQuery.SQL()
	if err != nil {
		return ListResult{}, err
	}
	var total int64
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM ("+countSQL+") AS matched", countArgs...).Scan(&total); err != nil {
		return ListResult{}, err
	}

	pages := int((total + int64(pageSize) - 1) / int64(pageSize))
	if pages < 1 {
		pages = 1
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}

	type logColBinding struct {
		key   string
		field string
		dest  func(*Log, *string) any
	}
	bindings := []logColBinding{
		{"when", "created_at", func(e *Log, _ *string) any { return &e.CreatedAt }},
		{"schema", "schema_name", func(e *Log, _ *string) any { return &e.SchemaName }},
		{"table", "table_name", func(e *Log, _ *string) any { return &e.TableName }},
		{"row", "row_id", func(e *Log, _ *string) any { return &e.RowID }},
		{"kind", "log_kind", func(_ *Log, k *string) any { return k }},
		{"user", "user_id", func(e *Log, _ *string) any { return &e.UserID }},
		{"description", "description", func(e *Log, _ *string) any { return &e.Description }},
	}

	cols := []pgdb.ModelField{idField}
	var active []logColBinding
	for _, b := range bindings {
		if len(filter.EnabledColumns) == 0 || filter.EnabledColumns[b.key] {
			f, ok := model.Field(b.field)
			if !ok || f == nil {
				return ListResult{}, fmt.Errorf("logging model missing field %q", b.field)
			}
			cols = append(cols, f)
			active = append(active, b)
		}
	}

	selectQuery, err := filteredLogQuery(model, filter, cols)
	if err != nil {
		return ListResult{}, err
	}
	sortColName, sortDir := sortColumnAndDir(sort)
	sortField, ok := model.Field(sortColName)
	if !ok || sortField == nil {
		return ListResult{}, fmt.Errorf("logging model missing sort field %q", sortColName)
	}
	selectQuery = selectQuery.OrderBy(sortField, sortDir)
	if sortColName != "id" {
		selectQuery = selectQuery.OrderBy(idField, pgdb.Desc)
	}
	selectQuery = selectQuery.Limit(pageSize).Offset((page - 1) * pageSize)
	sqlText, args, err := selectQuery.SQL()
	if err != nil {
		return ListResult{}, err
	}

	rows, err := pool.Query(ctx, sqlText, args...)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()

	var logs []Log
	for rows.Next() {
		var entry Log
		var kind string
		dests := make([]any, 0, 1+len(active))
		dests = append(dests, &entry.ID)
		for _, b := range active {
			dests = append(dests, b.dest(&entry, &kind))
		}
		if err := rows.Scan(dests...); err != nil {
			return ListResult{}, err
		}
		entry.LogKind = LogKind(kind)
		logs = append(logs, entry)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Logs:  logs,
		Total: total,
		Page:  page,
		Pages: pages,
		Sort:  sort,
	}, nil
}

// GetLog loads a single audit log row by primary key.
func GetLog(ctx context.Context, app *core.App, pool *pgxpool.Pool, id int64) (Log, error) {
	model, err := Model(app)
	if err != nil {
		return Log{}, err
	}
	if pool == nil {
		return Log{}, errors.New("pg database pool not found; is lariv.pgdb installed?")
	}
	idField, ok := model.Field("id")
	if !ok || idField == nil {
		return Log{}, errors.New("logging model missing id field")
	}
	cols, err := logColumns(model)
	if err != nil {
		return Log{}, err
	}
	sqlText, args, err := model.Select(cols...).Where(pgdb.Eq(idField, id)).Limit(1).SQL()
	if err != nil {
		return Log{}, err
	}

	var entry Log
	var kind string
	err = pool.QueryRow(ctx, sqlText, args...).Scan(
		&entry.ID,
		&entry.CreatedAt,
		&entry.SchemaName,
		&entry.TableName,
		&entry.RowID,
		&kind,
		&entry.UserID,
		&entry.CompanyID,
		&entry.Description,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Log{}, ErrNotFound
	}
	if err != nil {
		return Log{}, err
	}
	entry.LogKind = LogKind(kind)
	return entry, nil
}

// lookupUserNames maps user IDs to display names from users.users.
func lookupUserNames(ctx context.Context, pool *pgxpool.Pool, userIDs []*int64) (map[int64]string, error) {
	seen := make(map[int64]struct{})
	var ids []int64
	for _, uid := range userIDs {
		if uid == nil || *uid <= 0 {
			continue
		}
		if _, ok := seen[*uid]; !ok {
			seen[*uid] = struct{}{}
			ids = append(ids, *uid)
		}
	}
	names := make(map[int64]string, len(ids))
	if len(ids) == 0 || pool == nil {
		return names, nil
	}
	rows, err := pool.Query(ctx, `SELECT id, name FROM users.users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = name
	}
	return names, rows.Err()
}
