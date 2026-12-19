package lib

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// ValidationError reports invalid user input and maps to HTTP 422.
type ValidationError struct {
	Message string
}

// Error returns the validation error message.
func (e ValidationError) Error() string { return e.Message }

// NotFoundError reports a missing document, revision, tag, or template and maps to HTTP 404.
type NotFoundError struct {
	Message string
}

// Error returns the not-found error message.
func (e NotFoundError) Error() string { return e.Message }

// ConflictError reports a concurrent modification and maps to HTTP 409.
type ConflictError struct {
	Message string
}

// Error returns the conflict error message.
func (e ConflictError) Error() string { return e.Message }

// Revision source identifiers stored in documents.document_revisions.source.
const (
	RevisionSourceCreate   = "create"
	RevisionSourceManual   = "manual"
	RevisionSourceAutosave = "autosave"
	RevisionSourceRestore  = "restore"
	autosaveCoalesceWindow = 5 * time.Minute
)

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

func createDocument(ctx context.Context, pool *pgxpool.Pool, docNumber, revisionNumber string, issuedDate *time.Time, content, luaScript string) (Document, error) {
	return createDocumentWithActorAndTags(ctx, pool, docNumber, revisionNumber, issuedDate, content, luaScript, nil, nil)
}

func createDocumentWithActor(ctx context.Context, pool *pgxpool.Pool, docNumber, revisionNumber string, issuedDate *time.Time, content, luaScript string, actorID *int64) (Document, error) {
	return createDocumentWithActorAndTags(ctx, pool, docNumber, revisionNumber, issuedDate, content, luaScript, actorID, nil)
}

func createDocumentWithActorAndTags(ctx context.Context, pool *pgxpool.Pool, docNumber, revisionNumber string, issuedDate *time.Time, content, luaScript string, actorID *int64, tagIDs []int64) (Document, error) {
	return createDocumentFull(ctx, pool, docNumber, "", revisionNumber, issuedDate, content, luaScript, nil, actorID, tagIDs)
}

func createDocumentFull(ctx context.Context, pool *pgxpool.Pool, docNumber, name, revisionNumber string, issuedDate *time.Time, content, luaScript string, templateID, actorID *int64, tagIDs []int64) (Document, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	var doc Document
	err = tx.QueryRow(ctx, `
		INSERT INTO documents.documents (created_at, updated_at, document_number, name, revision_number, issued_date, content, lua_script, template_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at, document_number, name, revision_number, issued_date, content, lua_script, template_id, owner_id, role, permissions`,
		now, now, docNumber, name, revisionNumber, issuedDate, content, luaScript, templateID,
	).Scan(&doc.ID, &doc.CreatedAt, &doc.UpdatedAt, &doc.DocumentNumber, &doc.Name, &doc.RevisionNumber, &doc.IssuedDate, &doc.Content, &doc.LuaScript, &doc.TemplateID, &doc.OwnerID, &doc.Role, &doc.Permissions)
	if isUniqueViolation(err) {
		return Document{}, ValidationError{Message: "A document with this document number already exists."}
	}
	if err != nil {
		return Document{}, err
	}
	if err := syncDocumentTagsTx(ctx, tx, doc.ID, tagIDs); err != nil {
		return Document{}, err
	}
	if err := insertRevisionTx(ctx, tx, doc, RevisionSourceCreate, actorID, now); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return doc, nil
}

func getDocument(ctx context.Context, pool *pgxpool.Pool, id int64) (Document, error) {
	var doc Document
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, document_number, name, revision_number, issued_date, content, lua_script, template_id, owner_id, role, permissions
		FROM documents.documents
		WHERE id = $1`, id,
	).Scan(&doc.ID, &doc.CreatedAt, &doc.UpdatedAt, &doc.DocumentNumber, &doc.Name, &doc.RevisionNumber, &doc.IssuedDate, &doc.Content, &doc.LuaScript, &doc.TemplateID, &doc.OwnerID, &doc.Role, &doc.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, NotFoundError{Message: "document not found"}
	}
	return doc, err
}

func updateDocument(ctx context.Context, pool *pgxpool.Pool, id int64, docNumber, revisionNumber string, issuedDate *time.Time, content, luaScript string) error {
	_, err := updateDocumentWithRevision(ctx, pool, id, docNumber, revisionNumber, issuedDate, content, luaScript, RevisionSourceManual, nil, nil)
	return err
}

func updateDocumentWithRevision(
	ctx context.Context,
	pool *pgxpool.Pool,
	id int64,
	docNumber string,
	revisionNumber string,
	issuedDate *time.Time,
	content string,
	luaScript string,
	source string,
	actorID *int64,
	expectedUpdatedAt *time.Time,
) (Document, error) {
	return updateDocumentWithRevisionAndTags(ctx, pool, id, docNumber, revisionNumber, issuedDate, content, luaScript, nil, false, source, actorID, expectedUpdatedAt)
}

func updateDocumentWithRevisionAndTags(
	ctx context.Context,
	pool *pgxpool.Pool,
	id int64,
	docNumber string,
	revisionNumber string,
	issuedDate *time.Time,
	content string,
	luaScript string,
	tagIDs []int64,
	syncTags bool,
	source string,
	actorID *int64,
	expectedUpdatedAt *time.Time,
) (Document, error) {
	return updateDocumentFull(ctx, pool, id, docNumber, "", revisionNumber, issuedDate, content, luaScript, nil, false, tagIDs, syncTags, source, actorID, expectedUpdatedAt)
}

// updateDocumentFull locks the row FOR UPDATE, checks expectedUpdatedAt at microsecond
// precision, and writes a revision only when document content/metadata fields change
// (tag-only or template-only changes update updated_at without creating a revision).
func updateDocumentFull(
	ctx context.Context,
	pool *pgxpool.Pool,
	id int64,
	docNumber string,
	name string,
	revisionNumber string,
	issuedDate *time.Time,
	content string,
	luaScript string,
	templateID *int64,
	syncTemplate bool,
	tagIDs []int64,
	syncTags bool,
	source string,
	actorID *int64,
	expectedUpdatedAt *time.Time,
) (Document, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var current Document
	err = tx.QueryRow(ctx, `
		SELECT id, created_at, updated_at, document_number, name, revision_number, issued_date, content, lua_script, template_id, owner_id, role, permissions
		FROM documents.documents
		WHERE id = $1
		FOR UPDATE`, id,
	).Scan(&current.ID, &current.CreatedAt, &current.UpdatedAt, &current.DocumentNumber, &current.Name, &current.RevisionNumber, &current.IssuedDate, &current.Content, &current.LuaScript, &current.TemplateID, &current.OwnerID, &current.Role, &current.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, NotFoundError{Message: "document not found"}
	}
	if err != nil {
		return Document{}, err
	}

	if expectedUpdatedAt != nil && !sameTimestamp(current.UpdatedAt, expectedUpdatedAt) {
		return Document{}, ConflictError{Message: "This document was modified elsewhere. Reload to view the latest version."}
	}

	tagsChanged := false
	if syncTags {
		existingTags, err := listTagIDsTx(ctx, tx, id)
		if err != nil {
			return Document{}, err
		}
		tagsChanged = !slices.Equal(existingTags, normalizeTagIDs(tagIDs))
	}

	nextTemplateID := current.TemplateID
	if syncTemplate {
		nextTemplateID = templateID
	}
	templateChanged := syncTemplate && !sameActor(current.TemplateID, nextTemplateID)

	fieldsChanged := current.DocumentNumber != docNumber || current.Name != name || current.RevisionNumber != revisionNumber || !sameDate(current.IssuedDate, issuedDate) || current.Content != content || current.LuaScript != luaScript
	if !fieldsChanged && !tagsChanged && !templateChanged {
		if err := tx.Commit(ctx); err != nil {
			return Document{}, err
		}
		return current, nil
	}

	now := time.Now().UTC()
	var updated Document
	err = tx.QueryRow(ctx, `
		UPDATE documents.documents
		SET document_number = $1, name = $2, revision_number = $3, issued_date = $4, content = $5, lua_script = $6, template_id = $7, updated_at = $8
		WHERE id = $9
		RETURNING id, created_at, updated_at, document_number, name, revision_number, issued_date, content, lua_script, template_id, owner_id, role, permissions`,
		docNumber, name, revisionNumber, issuedDate, content, luaScript, nextTemplateID, now, id,
	).Scan(&updated.ID, &updated.CreatedAt, &updated.UpdatedAt, &updated.DocumentNumber, &updated.Name, &updated.RevisionNumber, &updated.IssuedDate, &updated.Content, &updated.LuaScript, &updated.TemplateID, &updated.OwnerID, &updated.Role, &updated.Permissions)
	if isUniqueViolation(err) {
		return Document{}, ValidationError{Message: "A document with this document number already exists."}
	}
	if err != nil {
		return Document{}, err
	}

	if tagsChanged {
		if err := syncDocumentTagsTx(ctx, tx, id, tagIDs); err != nil {
			return Document{}, err
		}
	}
	if fieldsChanged {
		if err := recordRevisionTx(ctx, tx, updated, source, actorID, now); err != nil {
			return Document{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return updated, nil
}

func recordRevisionTx(ctx context.Context, tx pgx.Tx, doc Document, source string, actorID *int64, now time.Time) error {
	if source == RevisionSourceAutosave {
		var latestID int64
		var latestSource string
		var latestActor *int64
		var latestCreatedAt time.Time
		err := tx.QueryRow(ctx, `
			SELECT id, source, created_by, created_at
			FROM documents.document_revisions
			WHERE document_id = $1
			ORDER BY created_at DESC, id DESC
			LIMIT 1`, doc.ID,
		).Scan(&latestID, &latestSource, &latestActor, &latestCreatedAt)
		if err == nil && latestSource == RevisionSourceAutosave && sameActor(latestActor, actorID) && now.Sub(latestCreatedAt) <= autosaveCoalesceWindow {
			_, err = tx.Exec(ctx, `
				UPDATE documents.document_revisions
				SET created_at = $1, document_number = $2, name = $3, revision_number = $4, issued_date = $5, content = $6, lua_script = $7
				WHERE id = $8`,
				now, doc.DocumentNumber, doc.Name, doc.RevisionNumber, doc.IssuedDate, doc.Content, doc.LuaScript, latestID,
			)
			return err
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return insertRevisionTx(ctx, tx, doc, source, actorID, now)
}

func insertRevisionTx(ctx context.Context, tx pgx.Tx, doc Document, source string, actorID *int64, now time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO documents.document_revisions (document_id, created_at, created_by, source, document_number, name, revision_number, issued_date, content, lua_script)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		doc.ID, now, actorID, source, doc.DocumentNumber, doc.Name, doc.RevisionNumber, doc.IssuedDate, doc.Content, doc.LuaScript,
	)
	return err
}

func listDocumentRevisions(ctx context.Context, pool *pgxpool.Pool, documentID int64, limit, offset int) ([]DocumentRevision, int64, error) {
	if limit < 1 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents.document_revisions WHERE document_id = $1`, documentID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := pool.Query(ctx, `
		SELECT id, document_id, created_at, created_by, source, document_number, name, revision_number, issued_date, content, lua_script
		FROM documents.document_revisions
		WHERE document_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, documentID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []DocumentRevision
	for rows.Next() {
		var rev DocumentRevision
		if err := rows.Scan(&rev.ID, &rev.DocumentID, &rev.CreatedAt, &rev.CreatedBy, &rev.Source, &rev.DocumentNumber, &rev.Name, &rev.RevisionNumber, &rev.IssuedDate, &rev.Content, &rev.LuaScript); err != nil {
			return nil, 0, err
		}
		out = append(out, rev)
	}
	return out, total, rows.Err()
}

func getDocumentRevision(ctx context.Context, pool *pgxpool.Pool, documentID, revisionID int64) (DocumentRevision, error) {
	var rev DocumentRevision
	err := pool.QueryRow(ctx, `
		SELECT id, document_id, created_at, created_by, source, document_number, name, revision_number, issued_date, content, lua_script
		FROM documents.document_revisions
		WHERE document_id = $1 AND id = $2`, documentID, revisionID,
	).Scan(&rev.ID, &rev.DocumentID, &rev.CreatedAt, &rev.CreatedBy, &rev.Source, &rev.DocumentNumber, &rev.Name, &rev.RevisionNumber, &rev.IssuedDate, &rev.Content, &rev.LuaScript)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocumentRevision{}, NotFoundError{Message: "revision not found"}
	}
	return rev, err
}

func restoreDocumentRevision(ctx context.Context, pool *pgxpool.Pool, documentID, revisionID int64, actorID *int64) (Document, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rev DocumentRevision
	err = tx.QueryRow(ctx, `
		SELECT id, document_id, created_at, created_by, source, document_number, name, revision_number, issued_date, content, lua_script
		FROM documents.document_revisions
		WHERE document_id = $1 AND id = $2`, documentID, revisionID,
	).Scan(&rev.ID, &rev.DocumentID, &rev.CreatedAt, &rev.CreatedBy, &rev.Source, &rev.DocumentNumber, &rev.Name, &rev.RevisionNumber, &rev.IssuedDate, &rev.Content, &rev.LuaScript)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, NotFoundError{Message: "revision not found"}
	}
	if err != nil {
		return Document{}, err
	}

	now := time.Now().UTC()
	var updated Document
	err = tx.QueryRow(ctx, `
		UPDATE documents.documents
		SET document_number = $1, name = $2, revision_number = $3, issued_date = $4, content = $5, lua_script = $6, updated_at = $7
		WHERE id = $8
		RETURNING id, created_at, updated_at, document_number, name, revision_number, issued_date, content, lua_script, template_id, owner_id, role, permissions`,
		rev.DocumentNumber, rev.Name, rev.RevisionNumber, rev.IssuedDate, rev.Content, rev.LuaScript, now, documentID,
	).Scan(&updated.ID, &updated.CreatedAt, &updated.UpdatedAt, &updated.DocumentNumber, &updated.Name, &updated.RevisionNumber, &updated.IssuedDate, &updated.Content, &updated.LuaScript, &updated.TemplateID, &updated.OwnerID, &updated.Role, &updated.Permissions)
	if isUniqueViolation(err) {
		return Document{}, ValidationError{Message: "A document with this document number already exists."}
	}
	if err != nil {
		return Document{}, err
	}
	if err := insertRevisionTx(ctx, tx, updated, RevisionSourceRestore, actorID, now); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return updated, nil
}

func pruneAutosaveRevisions(ctx context.Context, pool *pgxpool.Pool, documentID int64) (int64, error) {
	tag, err := pool.Exec(ctx, `
		DELETE FROM documents.document_revisions
		WHERE document_id = $1 AND source = $2`, documentID, RevisionSourceAutosave)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func sameTimestamp(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.UTC().Truncate(time.Microsecond).Equal(b.UTC().Truncate(time.Microsecond))
}

func sameDate(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.UTC().Format("2006-01-02") == b.UTC().Format("2006-01-02")
}

func sameActor(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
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

func listDocuments(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int, enabled map[string]bool, actor *usersLib.Actor) ([]Document, int64, error) {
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

	if actor != nil {
		pred, predArgs := accessPredicate("d", RightRead, *actor, nextArg)
		whereParts = append(whereParts, pred)
		args = append(args, predArgs...)
		nextArg += len(predArgs)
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
	cols := []string{"d.id", "d.owner_id", "d.role", "d.permissions"}
	type colScan struct {
		key  string
		sql  string
		dest func(*Document) any
	}
	optional := []colScan{
		{"document_number", "d.document_number", func(d *Document) any { return &d.DocumentNumber }},
		{"name", "d.name", func(d *Document) any { return &d.Name }},
		{"revision_number", "d.revision_number", func(d *Document) any { return &d.RevisionNumber }},
		{"issued_date", "d.issued_date", func(d *Document) any { return &d.IssuedDate }},
		{"content", "d.content", func(d *Document) any { return &d.Content }},
		{"lua_script", "d.lua_script", func(d *Document) any { return &d.LuaScript }},
		{"template_id", "d.template_id", func(d *Document) any { return &d.TemplateID }},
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
	case strings.EqualFold(key, "Name"):
		if desc {
			return "LOWER(d.name) DESC, d.id DESC"
		}
		return "LOWER(d.name) ASC, d.id ASC"
	case strings.EqualFold(key, "RevisionNumber"):
		if desc {
			return "d.revision_number DESC, d.id DESC"
		}
		return "d.revision_number ASC, d.id ASC"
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
