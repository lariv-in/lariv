package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// ValidationError reports invalid user input and maps to HTTP 422.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }

// NotFoundError reports a missing document and maps to HTTP 404.
type NotFoundError struct {
	Message string
}

func (e NotFoundError) Error() string { return e.Message }

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func createDocument(ctx context.Context, pool *pgxpool.Pool, docNumber string, issuedDate *time.Time, content string) (Document, error) {
	now := time.Now().UTC()
	var doc Document
	err := pool.QueryRow(ctx, `
		INSERT INTO documents.documents (created_at, updated_at, document_number, issued_date, content)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, updated_at, document_number, issued_date, content`,
		now, now, docNumber, issuedDate, content,
	).Scan(&doc.ID, &doc.CreatedAt, &doc.UpdatedAt, &doc.DocumentNumber, &doc.IssuedDate, &doc.Content)
	if isUniqueViolation(err) {
		return Document{}, ValidationError{Message: "A document with this document number already exists."}
	}
	return doc, err
}

func getDocument(ctx context.Context, pool *pgxpool.Pool, id int64) (Document, error) {
	var doc Document
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, document_number, issued_date, content
		FROM documents.documents
		WHERE id = $1`, id,
	).Scan(&doc.ID, &doc.CreatedAt, &doc.UpdatedAt, &doc.DocumentNumber, &doc.IssuedDate, &doc.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, NotFoundError{Message: "document not found"}
	}
	return doc, err
}

func updateDocument(ctx context.Context, pool *pgxpool.Pool, id int64, docNumber string, issuedDate *time.Time, content string) error {
	now := time.Now().UTC()
	tag, err := pool.Exec(ctx, `
		UPDATE documents.documents
		SET document_number = $1, issued_date = $2, content = $3, updated_at = $4
		WHERE id = $5`, docNumber, issuedDate, content, now, id)
	if isUniqueViolation(err) {
		return ValidationError{Message: "A document with this document number already exists."}
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "document not found"}
	}
	return nil
}

func deleteDocument(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM documents.documents WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "document not found"}
	}
	return nil
}

func listDocuments(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int, enabled map[string]bool) ([]Document, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 12
	}
	var whereParts []string
	var args []any
	nextArg := 1

	if q := strings.TrimSpace(luceneQuery); q != "" {
		pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		idField, ok := model.Field("id")
		if !ok {
			return nil, 0, errors.New("document model missing id field")
		}
		subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		shifted := shiftPlaceholders(subSQL, nextArg-1)
		whereParts = append(whereParts, "d.id IN ("+shifted+")")
		args = append(args, subArgs...)
		nextArg += len(subArgs)
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents.documents d`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	cols := []string{"d.id"}
	type colScan struct {
		key  string
		sql  string
		dest func(*Document) any
	}
	optional := []colScan{
		{"document_number", "d.document_number", func(d *Document) any { return &d.DocumentNumber }},
		{"issued_date", "d.issued_date", func(d *Document) any { return &d.IssuedDate }},
		{"content", "d.content", func(d *Document) any { return &d.Content }},
		{"created_at", "d.created_at", func(d *Document) any { return &d.CreatedAt }},
		{"updated_at", "d.updated_at", func(d *Document) any { return &d.UpdatedAt }},
	}
	var active []colScan
	for _, col := range optional {
		if enabled == nil || enabled[col.key] {
			cols = append(cols, col.sql)
			active = append(active, col)
		}
	}

	listSQL := fmt.Sprintf(`
		SELECT %s
		FROM documents.documents d%s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, strings.Join(cols, ", "), whereClause, documentOrder(sort), nextArg, nextArg+1)
	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []Document
	for rows.Next() {
		var row Document
		dests := []any{&row.ID}
		for _, col := range active {
			dests = append(dests, col.dest(&row))
		}
		if err := rows.Scan(dests...); err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func documentOrder(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	switch {
	case strings.EqualFold(key, "DocumentNumber"):
		if desc {
			return "d.document_number DESC, d.id DESC"
		}
		return "d.document_number ASC, d.id ASC"
	case strings.EqualFold(key, "IssuedDate"):
		if desc {
			return "d.issued_date DESC NULLS LAST, d.id DESC"
		}
		return "d.issued_date ASC NULLS LAST, d.id ASC"
	case strings.EqualFold(key, "Created"):
		if desc {
			return "d.created_at DESC NULLS LAST, d.id DESC"
		}
		return "d.created_at ASC NULLS LAST, d.id ASC"
	case strings.EqualFold(key, "Updated"):
		if desc {
			return "d.updated_at DESC NULLS LAST, d.id DESC"
		}
		return "d.updated_at ASC NULLS LAST, d.id ASC"
	case strings.EqualFold(key, "ID"):
		if desc {
			return "d.id DESC"
		}
		return "d.id ASC"
	default:
		return "d.id DESC"
	}
}

func shiftPlaceholders(sql string, offset int) string {
	if offset <= 0 {
		return sql
	}
	var b strings.Builder
	b.Grow(len(sql))
	for i := 0; i < len(sql); i++ {
		if sql[i] == '$' && i+1 < len(sql) && sql[i+1] >= '0' && sql[i+1] <= '9' {
			j := i + 1
			n := 0
			for j < len(sql) && sql[j] >= '0' && sql[j] <= '9' {
				n = n*10 + int(sql[j]-'0')
				j++
			}
			fmt.Fprintf(&b, "$%d", n+offset)
			i = j - 1
			continue
		}
		b.WriteByte(sql[i])
	}
	return b.String()
}
