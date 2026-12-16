package lib

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func listDocumentTags(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int) ([]DocumentTag, int64, error) {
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
		if model != nil {
			pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
			if err != nil {
				return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
			}
			idField, ok := model.Field("id")
			if !ok {
				return nil, 0, errors.New("document tag model missing id field")
			}
			subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
			if err != nil {
				return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
			}
			shifted := shiftPlaceholders(subSQL, nextArg-1)
			whereParts = append(whereParts, "t.id IN ("+shifted+")")
			args = append(args, subArgs...)
			nextArg += len(subArgs)
		} else {
			whereParts = append(whereParts, fmt.Sprintf("LOWER(t.name) LIKE $%d", nextArg))
			args = append(args, "%"+strings.ToLower(q)+"%")
			nextArg++
		}
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents.document_tags t`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(`
		SELECT t.id, t.created_at, t.updated_at, t.name, t.color
		FROM documents.document_tags t%s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, whereClause, documentTagOrder(sort), nextArg, nextArg+1)
	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []DocumentTag
	for rows.Next() {
		var tag DocumentTag
		if err := rows.Scan(&tag.ID, &tag.CreatedAt, &tag.UpdatedAt, &tag.Name, &tag.Color); err != nil {
			return nil, 0, err
		}
		out = append(out, tag)
	}
	return out, total, rows.Err()
}

func documentTagOrder(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	switch {
	case strings.EqualFold(key, "Color"):
		if desc {
			return "t.color DESC, t.id DESC"
		}
		return "t.color ASC, t.id ASC"
	case strings.EqualFold(key, "Name"):
		if desc {
			return "LOWER(t.name) DESC, t.id DESC"
		}
		return "LOWER(t.name) ASC, t.id ASC"
	default:
		return "LOWER(t.name) ASC, t.id ASC"
	}
}

func findDocumentTag(ctx context.Context, pool *pgxpool.Pool, id int64) (DocumentTag, error) {
	var tag DocumentTag
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, name, color
		FROM documents.document_tags
		WHERE id = $1`, id,
	).Scan(&tag.ID, &tag.CreatedAt, &tag.UpdatedAt, &tag.Name, &tag.Color)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocumentTag{}, NotFoundError{Message: "document tag not found"}
	}
	return tag, err
}

func findDocumentTagsByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) ([]DocumentTag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT id, created_at, updated_at, name, color
		FROM documents.document_tags
		WHERE id = ANY($1)
		ORDER BY LOWER(name) ASC, id ASC`, ids,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DocumentTag
	for rows.Next() {
		var tag DocumentTag
		if err := rows.Scan(&tag.ID, &tag.CreatedAt, &tag.UpdatedAt, &tag.Name, &tag.Color); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}

func insertDocumentTag(ctx context.Context, pool *pgxpool.Pool, name string, color int32) (DocumentTag, error) {
	now := time.Now().UTC()
	var tag DocumentTag
	err := pool.QueryRow(ctx, `
		INSERT INTO documents.document_tags (created_at, updated_at, name, color)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at, name, color`,
		now, now, name, color,
	).Scan(&tag.ID, &tag.CreatedAt, &tag.UpdatedAt, &tag.Name, &tag.Color)
	if isUniqueViolation(err) {
		return DocumentTag{}, ValidationError{Message: "A document tag with this name already exists."}
	}
	return tag, err
}

func updateDocumentTag(ctx context.Context, pool *pgxpool.Pool, id int64, name string, color int32) (DocumentTag, error) {
	now := time.Now().UTC()
	var tag DocumentTag
	err := pool.QueryRow(ctx, `
		UPDATE documents.document_tags
		SET name = $1, color = $2, updated_at = $3
		WHERE id = $4
		RETURNING id, created_at, updated_at, name, color`,
		name, color, now, id,
	).Scan(&tag.ID, &tag.CreatedAt, &tag.UpdatedAt, &tag.Name, &tag.Color)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocumentTag{}, NotFoundError{Message: "document tag not found"}
	}
	if isUniqueViolation(err) {
		return DocumentTag{}, ValidationError{Message: "A document tag with this name already exists."}
	}
	return tag, err
}

func deleteDocumentTag(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM documents.document_tags WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "document tag not found"}
	}
	return nil
}

func listTagsForDocuments(ctx context.Context, pool *pgxpool.Pool, docIDs []int64) (map[int64][]DocumentTag, error) {
	out := make(map[int64][]DocumentTag)
	if pool == nil || len(docIDs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT l.document_id, t.id, t.created_at, t.updated_at, t.name, t.color
		FROM documents.document_tag_links l
		JOIN documents.document_tags t ON t.id = l.tag_id
		WHERE l.document_id = ANY($1)
		ORDER BY LOWER(t.name) ASC, t.id ASC`, docIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var docID int64
		var tag DocumentTag
		if err := rows.Scan(&docID, &tag.ID, &tag.CreatedAt, &tag.UpdatedAt, &tag.Name, &tag.Color); err != nil {
			return nil, err
		}
		out[docID] = append(out[docID], tag)
	}
	return out, rows.Err()
}

func listTagsForDocument(ctx context.Context, pool *pgxpool.Pool, docID int64) ([]DocumentTag, error) {
	byDoc, err := listTagsForDocuments(ctx, pool, []int64{docID})
	if err != nil {
		return nil, err
	}
	return byDoc[docID], nil
}

func listTagIDsTx(ctx context.Context, tx pgx.Tx, docID int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `
		SELECT tag_id
		FROM documents.document_tag_links
		WHERE document_id = $1
		ORDER BY tag_id ASC`, docID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func normalizeTagIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

func syncDocumentTagsTx(ctx context.Context, tx pgx.Tx, docID int64, tagIDs []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM documents.document_tag_links WHERE document_id = $1`, docID); err != nil {
		return err
	}
	normalized := normalizeTagIDs(tagIDs)
	for _, tagID := range normalized {
		if _, err := tx.Exec(ctx, `
			INSERT INTO documents.document_tag_links (document_id, tag_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING`, docID, tagID,
		); err != nil {
			return err
		}
	}
	return nil
}

func listDocumentsByTag(ctx context.Context, pool *pgxpool.Pool, tagID int64, model *pgdb.Model, luceneQuery, sort string, page, pageSize int, enabled map[string]bool, actor *usersLib.Actor) ([]Document, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 12
	}
	whereParts := []string{
		"EXISTS (SELECT 1 FROM documents.document_tag_links l WHERE l.document_id = d.id AND l.tag_id = $1)",
	}
	args := []any{tagID}
	nextArg := 2

	if q := strings.TrimSpace(luceneQuery); q != "" && model != nil {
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

	if actor != nil {
		pred, predArgs := accessPredicate("d", RightRead, *actor, nextArg)
		whereParts = append(whereParts, pred)
		args = append(args, predArgs...)
		nextArg += len(predArgs)
	}

	whereClause := " WHERE " + strings.Join(whereParts, " AND ")
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents.documents d`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	cols := []string{"d.id", "d.owner_id", "d.role", "d.permissions"}
	type colScan struct {
		key  string
		sql  string
		dest func(*Document) any
	}
	optional := []colScan{
		{"document_number", "d.document_number", func(d *Document) any { return &d.DocumentNumber }},
		{"name", "d.name", func(d *Document) any { return &d.Name }},
		{"issued_date", "d.issued_date", func(d *Document) any { return &d.IssuedDate }},
		{"content", "d.content", func(d *Document) any { return &d.Content }},
		{"lua_script", "d.lua_script", func(d *Document) any { return &d.LuaScript }},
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
		dests := []any{&row.ID, &row.OwnerID, &row.Role, &row.Permissions}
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
