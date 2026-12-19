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
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// ValidationError reports bad user input and maps to HTTP 422.
type ValidationError struct {
	Message string
}

// Error returns the validation failure message.
func (e ValidationError) Error() string { return e.Message }

// NotFoundError reports a missing contact and maps to HTTP 404.
type NotFoundError struct {
	Message string
}

// Error returns the not-found message.
func (e NotFoundError) Error() string { return e.Message }

// ForbiddenError reports an unauthorized action and maps to HTTP 403.
type ForbiddenError struct {
	Message string
}

// Error returns the forbidden message.
func (e ForbiddenError) Error() string { return e.Message }

type dbQuerier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...any) pgx.Row
}

func requireContactName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", ValidationError{Message: "name is required"}
	}
	return trimmed, nil
}

const contactColumns = `id, created_at, updated_at, company_id, name, email, phone, is_primary`

func scanContact(row pgx.Row) (Contact, error) {
	var c Contact
	err := row.Scan(
		&c.ID,
		&c.CreatedAt,
		&c.UpdatedAt,
		&c.CompanyID,
		&c.Name,
		&c.Email,
		&c.Phone,
		&c.IsPrimary,
	)
	return c, err
}

func orderByClause(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	switch {
	case strings.EqualFold(key, "Name"):
		if desc {
			return "c.name DESC, c.id DESC"
		}
		return "c.name ASC, c.id ASC"
	case strings.EqualFold(key, "Company"):
		if desc {
			return "co.name DESC NULLS LAST, c.id DESC"
		}
		return "co.name ASC NULLS LAST, c.id ASC"
	case strings.EqualFold(key, "Email"):
		if desc {
			return "c.email DESC NULLS LAST, c.id DESC"
		}
		return "c.email ASC NULLS LAST, c.id ASC"
	default:
		return "c.id DESC"
	}
}

func listContacts(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int, enabled map[string]bool) ([]ContactWithCompany, int64, error) {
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
			return nil, 0, errors.New("contact model missing id field")
		}
		subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		shiftedSQL := shiftPlaceholders(subSQL, nextArg-1)
		whereParts = append(whereParts, "c.id IN ("+shiftedSQL+")")
		args = append(args, subArgs...)
		nextArg += len(subArgs)
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	countSQL := `SELECT COUNT(*) FROM contacts.contacts c` + whereClause
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// Project only enabled table columns (always selecting c.id for links and picker values).
	selectCols := []string{"c.id"}
	type colEntry struct {
		key  string
		cols []string
		dest func(*ContactWithCompany) []any
	}
	entries := []colEntry{
		{"name", []string{"c.name"}, func(r *ContactWithCompany) []any { return []any{&r.Name} }},
		{"company", []string{"c.company_id", "COALESCE(co.name, '')"}, func(r *ContactWithCompany) []any { return []any{&r.CompanyID, &r.CompanyName} }},
		{"email", []string{"c.email"}, func(r *ContactWithCompany) []any { return []any{&r.Email} }},
		{"phone", []string{"c.phone"}, func(r *ContactWithCompany) []any { return []any{&r.Phone} }},
		{"is_primary", []string{"c.is_primary"}, func(r *ContactWithCompany) []any { return []any{&r.IsPrimary} }},
	}

	var active []colEntry
	for _, e := range entries {
		if enabled == nil || enabled[e.key] {
			selectCols = append(selectCols, e.cols...)
			active = append(active, e)
		}
	}

	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(
		`SELECT %s FROM contacts.contacts c LEFT JOIN companies.companies co ON co.id = c.company_id%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		strings.Join(selectCols, ", "),
		whereClause,
		orderByClause(sort),
		nextArg,
		nextArg+1,
	)
	listArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []ContactWithCompany
	for rows.Next() {
		var r ContactWithCompany
		dests := make([]any, 0, 1+len(active)*2)
		dests = append(dests, &r.ID)
		for _, e := range active {
			dests = append(dests, e.dest(&r)...)
		}
		if err := rows.Scan(dests...); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// shiftPlaceholders bumps every $N parameter marker by offset so a Lucene subquery
// can be embedded inside an outer query without placeholder collisions.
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

func findContact(ctx context.Context, q dbQuerier, id int64) (Contact, bool, error) {
	if id <= 0 {
		return Contact{}, false, nil
	}
	sql := fmt.Sprintf(`SELECT %s FROM contacts.contacts WHERE id = $1`, contactColumns)
	c, err := scanContact(q.QueryRow(ctx, sql, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, false, nil
	}
	if err != nil {
		return Contact{}, false, err
	}
	return c, true, nil
}

func createContact(ctx context.Context, q dbQuerier, input ContactWrite) (Contact, error) {
	name, err := requireContactName(input.Name)
	if err != nil {
		return Contact{}, err
	}
	now := time.Now().UTC()
	sql := fmt.Sprintf(
		`INSERT INTO contacts.contacts (created_at, updated_at, company_id, name, email, phone, is_primary)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING %s`,
		contactColumns,
	)
	return scanContact(q.QueryRow(
		ctx, sql,
		now, now, input.CompanyID, name, input.Email, input.Phone, input.IsPrimary,
	))
}

func updateContact(ctx context.Context, q dbQuerier, contactID int64, input ContactWrite) (Contact, error) {
	if contactID <= 0 {
		return Contact{}, ValidationError{Message: "update_contact requires a positive contact id"}
	}
	name, err := requireContactName(input.Name)
	if err != nil {
		return Contact{}, err
	}
	now := time.Now().UTC()
	sql := fmt.Sprintf(
		`UPDATE contacts.contacts
		 SET updated_at = $1, company_id = $2, name = $3, email = $4, phone = $5, is_primary = $6
		 WHERE id = $7
		 RETURNING %s`,
		contactColumns,
	)
	c, err := scanContact(q.QueryRow(
		ctx, sql,
		now, input.CompanyID, name, input.Email, input.Phone, input.IsPrimary, contactID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, NotFoundError{Message: fmt.Sprintf("contact %d not found", contactID)}
	}
	return c, err
}

func deleteContact(ctx context.Context, q dbQuerier, contactID int64) error {
	if contactID <= 0 {
		return ValidationError{Message: "delete_contact requires a positive contact id"}
	}
	tag, err := q.Exec(ctx, `DELETE FROM contacts.contacts WHERE id = $1`, contactID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: fmt.Sprintf("contact %d not found", contactID)}
	}
	return nil
}

func searchContacts(ctx context.Context, q dbQuerier, query string, limit int) ([]Contact, error) {
	if limit <= 0 {
		limit = 20
	} else if limit > 50 {
		limit = 50
	}
	needle := strings.TrimSpace(query)
	var rows pgx.Rows
	var err error
	if needle != "" {
		like := likePattern(needle)
		sql := fmt.Sprintf(
			`SELECT %s FROM contacts.contacts
			 WHERE LOWER(name) LIKE $1 ESCAPE '\'
			    OR LOWER(COALESCE(email, '')) LIKE $1 ESCAPE '\'
			    OR LOWER(COALESCE(phone, '')) LIKE $1 ESCAPE '\'
			 ORDER BY id DESC LIMIT $2`,
			contactColumns,
		)
		rows, err = q.Query(ctx, sql, like, limit)
	} else {
		sql := fmt.Sprintf(`SELECT %s FROM contacts.contacts ORDER BY id DESC LIMIT $1`, contactColumns)
		rows, err = q.Query(ctx, sql, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Contact
	for rows.Next() {
		c, err := scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// likePattern lower-cases needle and escapes LIKE metacharacters for ESCAPE '\'.
func likePattern(needle string) string {
	escaped := strings.ToLower(needle)
	escaped = strings.ReplaceAll(escaped, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	return "%" + escaped + "%"
}

func derefTrim(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
