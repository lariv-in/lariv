package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// ValidationError reports bad user input and maps to HTTP 422.
type ValidationError struct {
	Message string
}

// Error returns the validation failure message.
func (e ValidationError) Error() string { return e.Message }

// NotFoundError reports a missing page.
type NotFoundError struct {
	Message string
}

// Error returns the not-found message.
func (e NotFoundError) Error() string { return e.Message }

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

func hubFromBus(app *core.App) (*Hub, error) {
	hub, ok := app.GetItem[*Hub]("todo", "hub")
	if !ok || hub == nil {
		return nil, errors.New("todo hub not found")
	}
	return hub, nil
}

func createPage(ctx context.Context, db DB, userID int64, title string) (Page, error) {
	now := time.Now().UTC()
	var page Page
	err := db.QueryRow(ctx, `
		INSERT INTO todo.todo_pages (created_at, updated_at, title, created_by_id)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at, title, created_by_id`,
		now, now, title, userID,
	).Scan(&page.ID, &page.CreatedAt, &page.UpdatedAt, &page.Title, &page.CreatedByID)
	return page, err
}

func updatePageTitle(ctx context.Context, db DB, userID, pageID int64, title string) error {
	now := time.Now().UTC()
	tag, err := db.Exec(ctx, `
		UPDATE todo.todo_pages SET title = $1, updated_at = $2
		WHERE id = $3 AND created_by_id = $4`, title, now, pageID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "page not found"}
	}
	return nil
}

func deletePage(ctx context.Context, db DB, userID, pageID int64) error {
	tx, err := beginTx(ctx, db)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM todo.todos WHERE todo_page_id = $1`, pageID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM todo.todo_pages WHERE id = $1 AND created_by_id = $2`, pageID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "page not found"}
	}
	return tx.Commit(ctx)
}

// beginTx starts a transaction when db is a *pgxpool.Pool (used by deletePage and ws sync).
func beginTx(ctx context.Context, db DB) (pgx.Tx, error) {
	if pool, ok := db.(*pgxpool.Pool); ok {
		return pool.Begin(ctx)
	}
	return nil, errors.New("delete page needs a database pool")
}

func listPages(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, userID int64, luceneQuery, sort string, page, pageSize int, enabled map[string]bool) ([]Page, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 12
	}
	var whereParts []string
	var args []any
	nextArg := 1
	whereParts = append(whereParts, fmt.Sprintf("p.created_by_id = $%d", nextArg))
	args = append(args, userID)
	nextArg++

	if q := strings.TrimSpace(luceneQuery); q != "" {
		pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		idField, ok := model.Field("id")
		if !ok {
			return nil, 0, errors.New("todo page model missing id field")
		}
		subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		shifted := shiftPlaceholders(subSQL, nextArg-1)
		whereParts = append(whereParts, "p.id IN ("+shifted+")")
		args = append(args, subArgs...)
		nextArg += len(subArgs)
	}

	whereClause := " WHERE " + strings.Join(whereParts, " AND ")
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM todo.todo_pages p`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	cols := []string{"p.id"}
	type colScan struct {
		key  string
		sql  string
		dest func(*Page) any
	}
	optional := []colScan{
		{"title", "p.title", func(p *Page) any { return &p.Title }},
		{"created_at", "p.created_at", func(p *Page) any { return &p.CreatedAt }},
		{"updated_at", "p.updated_at", func(p *Page) any { return &p.UpdatedAt }},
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
		FROM todo.todo_pages p%s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, strings.Join(cols, ", "), whereClause, pageOrder(sort), nextArg, nextArg+1)
	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Page
	for rows.Next() {
		var pageRow Page
		dests := []any{&pageRow.ID}
		for _, col := range active {
			dests = append(dests, col.dest(&pageRow))
		}
		if err := rows.Scan(dests...); err != nil {
			return nil, 0, err
		}
		pageRow.CreatedByID = userID
		out = append(out, pageRow)
	}
	return out, total, rows.Err()
}

// pageOrder maps case-insensitive sort keys (Title, Created, Updated, ID) with optional
// leading "-" to SQL ORDER BY clauses, falling back to p.id ASC.
func pageOrder(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	switch {
	case strings.EqualFold(key, "Title"):
		if desc {
			return "p.title DESC, p.id DESC"
		}
		return "p.title ASC, p.id ASC"
	case strings.EqualFold(key, "Created"):
		if desc {
			return "p.created_at DESC NULLS LAST, p.id DESC"
		}
		return "p.created_at ASC NULLS LAST, p.id ASC"
	case strings.EqualFold(key, "Updated"):
		if desc {
			return "p.updated_at DESC NULLS LAST, p.id DESC"
		}
		return "p.updated_at ASC NULLS LAST, p.id ASC"
	case strings.EqualFold(key, "ID"):
		if desc {
			return "p.id DESC"
		}
		return "p.id ASC"
	default:
		return "p.id ASC"
	}
}

// shiftPlaceholders increments $n positional parameters in a Lucene subquery so it
// composes cleanly after the outer p.created_by_id = $1 filter.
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
