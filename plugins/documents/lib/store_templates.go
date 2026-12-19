package lib

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func listDocumentTemplates(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int, actor *usersLib.Actor, rights ...Right) ([]DocumentTemplate, int64, error) {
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
				return nil, 0, errors.New("document template model missing id field")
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

	if actor != nil {
		if len(rights) == 0 {
			rights = []Right{RightRead}
		}
		for _, right := range rights {
			pred, predArgs := accessPredicate("t", right, *actor, nextArg)
			whereParts = append(whereParts, pred)
			args = append(args, predArgs...)
			nextArg += len(predArgs)
		}
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents.document_templates t`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(`
		SELECT t.id, t.created_at, t.updated_at, t.name, COALESCE(t.document_number_format, ''), COALESCE(t.html_template, ''), COALESCE(t.default_content, ''), COALESCE(t.default_lua_script, ''), t.owner_id, t.role, t.permissions
		FROM documents.document_templates t%s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, whereClause, documentTemplateOrder(sort), nextArg, nextArg+1)
	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []DocumentTemplate
	for rows.Next() {
		var tmpl DocumentTemplate
		if err := rows.Scan(&tmpl.ID, &tmpl.CreatedAt, &tmpl.UpdatedAt, &tmpl.Name, &tmpl.DocumentNumberFormat, &tmpl.HTMLTemplate, &tmpl.DefaultContent, &tmpl.DefaultLuaScript, &tmpl.OwnerID, &tmpl.Role, &tmpl.Permissions); err != nil {
			return nil, 0, err
		}
		out = append(out, tmpl)
	}
	return out, total, rows.Err()
}

func documentTemplateOrder(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	switch {
	case strings.EqualFold(key, "DocumentNumberFormat"):
		if desc {
			return "LOWER(COALESCE(t.document_number_format, '')) DESC, t.id DESC"
		}
		return "LOWER(COALESCE(t.document_number_format, '')) ASC, t.id ASC"
	case strings.EqualFold(key, "Name"):
		if desc {
			return "LOWER(t.name) DESC, t.id DESC"
		}
		return "LOWER(t.name) ASC, t.id ASC"
	default:
		return "LOWER(t.name) ASC, t.id ASC"
	}
}

func findDocumentTemplate(ctx context.Context, pool *pgxpool.Pool, id int64) (DocumentTemplate, error) {
	if pool == nil {
		return DocumentTemplate{}, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	var tmpl DocumentTemplate
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, name, COALESCE(document_number_format, ''), COALESCE(html_template, ''), COALESCE(default_content, ''), COALESCE(default_lua_script, ''), owner_id, role, permissions
		FROM documents.document_templates
		WHERE id = $1`, id,
	).Scan(&tmpl.ID, &tmpl.CreatedAt, &tmpl.UpdatedAt, &tmpl.Name, &tmpl.DocumentNumberFormat, &tmpl.HTMLTemplate, &tmpl.DefaultContent, &tmpl.DefaultLuaScript, &tmpl.OwnerID, &tmpl.Role, &tmpl.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocumentTemplate{}, NotFoundError{Message: "document template not found"}
	}
	if err != nil {
		return DocumentTemplate{}, err
	}
	tags, err := listTagsForDocumentTemplate(ctx, pool, tmpl.ID)
	if err != nil {
		return DocumentTemplate{}, err
	}
	tmpl.TagIDs = tagIDsFromTags(tags)
	return tmpl, nil
}

func validateTemplateInput(name, docNumFormat, htmlTmpl string) (string, string, *string, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return "", "", nil, ValidationError{Message: "Template name is required."}
	}
	numFmt := strings.TrimSpace(docNumFormat)
	if numFmt == "" {
		numFmt = defaultDocumentNumberFormat
	}
	trimmedHTML := strings.TrimSpace(htmlTmpl)
	if trimmedHTML != "" {
		if _, err := template.New("document").Parse(trimmedHTML); err != nil {
			return "", "", nil, ValidationError{Message: fmt.Sprintf("invalid HTML template: %v", err)}
		}
	}
	var storedHTML *string
	if trimmedHTML != "" {
		storedHTML = &trimmedHTML
	}
	return trimmedName, numFmt, storedHTML, nil
}

func insertDocumentTemplate(ctx context.Context, pool *pgxpool.Pool, name, docNumFormat, htmlTmpl, defaultContent, defaultLuaScript string, tagIDs []int64) (DocumentTemplate, error) {
	trimmedName, numFmt, storedHTML, err := validateTemplateInput(name, docNumFormat, htmlTmpl)
	if err != nil {
		return DocumentTemplate{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return DocumentTemplate{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	var tmpl DocumentTemplate
	err = tx.QueryRow(ctx, `
		INSERT INTO documents.document_templates (created_at, updated_at, name, document_number_format, html_template, default_content, default_lua_script)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at, name, COALESCE(document_number_format, ''), COALESCE(html_template, ''), COALESCE(default_content, ''), COALESCE(default_lua_script, ''), owner_id, role, permissions`,
		now, now, trimmedName, numFmt, storedHTML, defaultContent, defaultLuaScript,
	).Scan(&tmpl.ID, &tmpl.CreatedAt, &tmpl.UpdatedAt, &tmpl.Name, &tmpl.DocumentNumberFormat, &tmpl.HTMLTemplate, &tmpl.DefaultContent, &tmpl.DefaultLuaScript, &tmpl.OwnerID, &tmpl.Role, &tmpl.Permissions)
	if isUniqueViolation(err) {
		return DocumentTemplate{}, ValidationError{Message: "A document template with this name already exists."}
	}
	if err != nil {
		return DocumentTemplate{}, err
	}
	if err := syncTemplateTagsTx(ctx, tx, tmpl.ID, tagIDs); err != nil {
		return DocumentTemplate{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DocumentTemplate{}, err
	}
	tmpl.TagIDs = normalizeTagIDs(tagIDs)
	return tmpl, nil
}

func updateDocumentTemplate(ctx context.Context, pool *pgxpool.Pool, id int64, name, docNumFormat, htmlTmpl, defaultContent, defaultLuaScript string, tagIDs []int64, syncTags bool) (DocumentTemplate, error) {
	trimmedName, numFmt, storedHTML, err := validateTemplateInput(name, docNumFormat, htmlTmpl)
	if err != nil {
		return DocumentTemplate{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return DocumentTemplate{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	var tmpl DocumentTemplate
	err = tx.QueryRow(ctx, `
		UPDATE documents.document_templates
		SET name = $1, document_number_format = $2, html_template = $3, default_content = $4, default_lua_script = $5, updated_at = $6
		WHERE id = $7
		RETURNING id, created_at, updated_at, name, COALESCE(document_number_format, ''), COALESCE(html_template, ''), COALESCE(default_content, ''), COALESCE(default_lua_script, ''), owner_id, role, permissions`,
		trimmedName, numFmt, storedHTML, defaultContent, defaultLuaScript, now, id,
	).Scan(&tmpl.ID, &tmpl.CreatedAt, &tmpl.UpdatedAt, &tmpl.Name, &tmpl.DocumentNumberFormat, &tmpl.HTMLTemplate, &tmpl.DefaultContent, &tmpl.DefaultLuaScript, &tmpl.OwnerID, &tmpl.Role, &tmpl.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocumentTemplate{}, NotFoundError{Message: "document template not found"}
	}
	if isUniqueViolation(err) {
		return DocumentTemplate{}, ValidationError{Message: "A document template with this name already exists."}
	}
	if err != nil {
		return DocumentTemplate{}, err
	}
	if syncTags {
		if err := syncTemplateTagsTx(ctx, tx, tmpl.ID, tagIDs); err != nil {
			return DocumentTemplate{}, err
		}
		tmpl.TagIDs = normalizeTagIDs(tagIDs)
	}
	if err := tx.Commit(ctx); err != nil {
		return DocumentTemplate{}, err
	}
	if !syncTags {
		tags, err := listTagsForDocumentTemplate(ctx, pool, tmpl.ID)
		if err != nil {
			return DocumentTemplate{}, err
		}
		tmpl.TagIDs = tagIDsFromTags(tags)
	}
	return tmpl, nil
}

func deleteDocumentTemplate(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM documents.document_templates WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "document template not found"}
	}
	return nil
}

func nextDuplicateTemplateName(ctx context.Context, pool *pgxpool.Pool, baseName string) (string, error) {
	base := strings.TrimSpace(baseName)
	if base == "" {
		base = "Template"
	}
	for n := 1; ; n++ {
		candidate := base + " (Copy)"
		if n > 1 {
			candidate = fmt.Sprintf("%s (Copy %d)", base, n)
		}
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM documents.document_templates WHERE name = $1)`, candidate).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
}

func duplicateDocumentTemplate(ctx context.Context, pool *pgxpool.Pool, id int64) (DocumentTemplate, error) {
	src, err := findDocumentTemplate(ctx, pool, id)
	if err != nil {
		return DocumentTemplate{}, err
	}
	copyName, err := nextDuplicateTemplateName(ctx, pool, src.Name)
	if err != nil {
		return DocumentTemplate{}, err
	}
	return insertDocumentTemplate(ctx, pool, copyName, src.DocumentNumberFormat, src.HTMLTemplate, src.DefaultContent, src.DefaultLuaScript, src.TagIDs)
}

func listTagsForDocumentTemplates(ctx context.Context, pool *pgxpool.Pool, templateIDs []int64) (map[int64][]DocumentTag, error) {
	out := make(map[int64][]DocumentTag)
	if pool == nil || len(templateIDs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT l.template_id, t.id, t.created_at, t.updated_at, t.name, t.color
		FROM documents.document_template_tag_links l
		JOIN documents.document_tags t ON t.id = l.tag_id
		WHERE l.template_id = ANY($1)
		ORDER BY LOWER(t.name) ASC, t.id ASC`, templateIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var templateID int64
		var tag DocumentTag
		if err := rows.Scan(&templateID, &tag.ID, &tag.CreatedAt, &tag.UpdatedAt, &tag.Name, &tag.Color); err != nil {
			return nil, err
		}
		out[templateID] = append(out[templateID], tag)
	}
	return out, rows.Err()
}

func listTagsForDocumentTemplate(ctx context.Context, pool *pgxpool.Pool, templateID int64) ([]DocumentTag, error) {
	byTmpl, err := listTagsForDocumentTemplates(ctx, pool, []int64{templateID})
	if err != nil {
		return nil, err
	}
	return byTmpl[templateID], nil
}

func syncTemplateTagsTx(ctx context.Context, tx pgx.Tx, templateID int64, tagIDs []int64) error {
	normalized := normalizeTagIDs(tagIDs)
	if _, err := tx.Exec(ctx, `DELETE FROM documents.document_template_tag_links WHERE template_id = $1`, templateID); err != nil {
		return err
	}
	if len(normalized) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO documents.document_template_tag_links (template_id, tag_id)
		SELECT $1, t.id
		FROM documents.document_tags t
		WHERE t.id = ANY($2)
		ON CONFLICT DO NOTHING`, templateID, normalized,
	)
	return err
}
