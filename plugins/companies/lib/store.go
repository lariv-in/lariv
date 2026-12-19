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

// NotFoundError reports a missing company and maps to HTTP 404.
type NotFoundError struct {
	Message string
}

// Error returns the not-found message.
func (e NotFoundError) Error() string { return e.Message }

// ForbiddenError reports an unauthorized action and maps to HTTP 403.
type ForbiddenError struct {
	Message string
}

// Error returns the forbidden error message.
func (e ForbiddenError) Error() string { return e.Message }

type dbQuerier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...any) pgx.Row
}

func requireCompanyName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", ValidationError{Message: "name is required"}
	}
	return trimmed, nil
}

const companyColumns = `id, created_at, updated_at, name, address_line_1, address_line_2, city, pincode, state, website, gstin, cin, pan, phone, email, logo_vnode_id, bank_account_id`

func scanCompany(row pgx.Row) (Company, error) {
	var c Company
	err := row.Scan(
		&c.ID,
		&c.CreatedAt,
		&c.UpdatedAt,
		&c.Name,
		&c.AddressLine1,
		&c.AddressLine2,
		&c.City,
		&c.Pincode,
		&c.State,
		&c.Website,
		&c.GSTIN,
		&c.CIN,
		&c.PAN,
		&c.Phone,
		&c.Email,
		&c.LogoVNodeID,
		&c.BankAccountID,
	)
	return c, err
}

var sortableColumns = map[string]string{
	"name":           "name",
	"address_line_1": "address_line_1",
	"address_line_2": "address_line_2",
	"city":           "city",
	"pincode":        "pincode",
	"state":          "state",
	"website":        "website",
	"gstin":          "gstin",
	"cin":            "cin",
	"pan":            "pan",
	"phone":          "phone",
	"email":          "email",
}

// orderByClause maps a sort parameter (with optional leading "-") through sortableColumns,
// using NULLS LAST and id as a deterministic tie-breaker. Unknown keys fall back to id DESC.
func orderByClause(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.ToLower(strings.TrimPrefix(trimmed, "-"))
	col, ok := sortableColumns[key]
	if !ok {
		return "id DESC"
	}
	if desc {
		return col + " DESC NULLS LAST, id DESC"
	}
	return col + " ASC NULLS LAST, id ASC"
}

func listCompanies(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int, enabled map[string]bool) ([]Company, int64, error) {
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
			return nil, 0, errors.New("company model missing id field")
		}
		subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		shiftedSQL := shiftPlaceholders(subSQL, nextArg-1)
		whereParts = append(whereParts, "id IN ("+shiftedSQL+")")
		args = append(args, subArgs...)
		nextArg += len(subArgs)
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	countSQL := `SELECT COUNT(*) FROM companies.companies` + whereClause
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	type colBinding struct {
		key  string
		sql  string
		dest func(*Company) any
	}
	bindings := []colBinding{
		{"name", "name", func(c *Company) any { return &c.Name }},
		{"address_line_1", "address_line_1", func(c *Company) any { return &c.AddressLine1 }},
		{"address_line_2", "address_line_2", func(c *Company) any { return &c.AddressLine2 }},
		{"city", "city", func(c *Company) any { return &c.City }},
		{"pincode", "pincode", func(c *Company) any { return &c.Pincode }},
		{"state", "state", func(c *Company) any { return &c.State }},
		{"website", "website", func(c *Company) any { return &c.Website }},
		{"gstin", "gstin", func(c *Company) any { return &c.GSTIN }},
		{"cin", "cin", func(c *Company) any { return &c.CIN }},
		{"pan", "pan", func(c *Company) any { return &c.PAN }},
		{"phone", "phone", func(c *Company) any { return &c.Phone }},
		{"email", "email", func(c *Company) any { return &c.Email }},
	}
	selectCols := []string{"id"}
	var active []colBinding
	for _, b := range bindings {
		if enabled == nil || enabled[b.key] {
			selectCols = append(selectCols, b.sql)
			active = append(active, b)
		}
	}

	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(
		`SELECT %s FROM companies.companies%s ORDER BY %s LIMIT $%d OFFSET $%d`,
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

	var out []Company
	for rows.Next() {
		var c Company
		dests := make([]any, 0, 1+len(active))
		dests = append(dests, &c.ID)
		for _, b := range active {
			dests = append(dests, b.dest(&c))
		}
		if err := rows.Scan(dests...); err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// shiftPlaceholders increments $n positional parameters in a generated Lucene subquery
// so it can be embedded safely into an outer SQL statement that already binds offset parameters.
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

func findCompany(ctx context.Context, q dbQuerier, id int64) (Company, bool, error) {
	if id <= 0 {
		return Company{}, false, nil
	}
	sql := fmt.Sprintf(`SELECT %s FROM companies.companies WHERE id = $1`, companyColumns)
	c, err := scanCompany(q.QueryRow(ctx, sql, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Company{}, false, nil
	}
	if err != nil {
		return Company{}, false, err
	}
	return c, true, nil
}

func createCompany(ctx context.Context, q dbQuerier, input CompanyWrite) (Company, error) {
	name, err := requireCompanyName(input.Name)
	if err != nil {
		return Company{}, err
	}
	now := time.Now().UTC()
	sql := fmt.Sprintf(
		`INSERT INTO companies.companies (created_at, updated_at, name, address_line_1, address_line_2, city, pincode, state, website, gstin, cin, pan, phone, email, logo_vnode_id, bank_account_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		 RETURNING %s`,
		companyColumns,
	)
	c, err := scanCompany(q.QueryRow(
		ctx, sql,
		now, now, name,
		input.AddressLine1, input.AddressLine2, input.City, input.Pincode, input.State,
		input.Website, input.GSTIN, input.CIN, input.PAN, input.Phone, input.Email,
		input.LogoVNodeID, input.BankAccountID,
	))
	if err != nil {
		return Company{}, err
	}
	return c, nil
}

func updateCompany(ctx context.Context, q dbQuerier, companyID int64, input CompanyWrite) (Company, error) {
	if companyID <= 0 {
		return Company{}, ValidationError{Message: "update_company requires a positive company id"}
	}
	name, err := requireCompanyName(input.Name)
	if err != nil {
		return Company{}, err
	}
	now := time.Now().UTC()
	sql := fmt.Sprintf(
		`UPDATE companies.companies
		 SET updated_at = $1, name = $2, address_line_1 = $3, address_line_2 = $4, city = $5, pincode = $6, state = $7, website = $8, gstin = $9, cin = $10, pan = $11, phone = $12, email = $13, logo_vnode_id = $14, bank_account_id = $15
		 WHERE id = $16
		 RETURNING %s`,
		companyColumns,
	)
	c, err := scanCompany(q.QueryRow(
		ctx, sql,
		now, name,
		input.AddressLine1, input.AddressLine2, input.City, input.Pincode, input.State,
		input.Website, input.GSTIN, input.CIN, input.PAN, input.Phone, input.Email,
		input.LogoVNodeID, input.BankAccountID,
		companyID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Company{}, NotFoundError{Message: fmt.Sprintf("company %d not found", companyID)}
	}
	return c, err
}

func deleteCompany(ctx context.Context, q dbQuerier, companyID int64) error {
	if companyID <= 0 {
		return ValidationError{Message: "delete_company requires a positive company id"}
	}
	tag, err := q.Exec(ctx, `DELETE FROM companies.companies WHERE id = $1`, companyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: fmt.Sprintf("company %d not found", companyID)}
	}
	return nil
}

func searchCompanies(ctx context.Context, q dbQuerier, query string, limit int) ([]Company, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	var whereParts []string
	var args []any
	nextArg := 1

	if needle := strings.TrimSpace(query); needle != "" {
		pattern := likePattern(needle)
		whereParts = append(whereParts, fmt.Sprintf(
			`(LOWER(name) LIKE $%d OR LOWER(COALESCE(email, '')) LIKE $%d OR LOWER(COALESCE(city, '')) LIKE $%d)`,
			nextArg, nextArg, nextArg,
		))
		args = append(args, pattern)
		nextArg++
	}
	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}
	sql := fmt.Sprintf(`SELECT %s FROM companies.companies%s ORDER BY id DESC LIMIT $%d`, companyColumns, whereClause, nextArg)
	args = append(args, limit)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Company
	for rows.Next() {
		c, err := scanCompany(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// likePattern lowercases needle and escapes LIKE wildcards (\, %, _) for literal substring matching.
func likePattern(needle string) string {
	escaped := strings.ToLower(needle)
	escaped = strings.ReplaceAll(escaped, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	return "%" + escaped + "%"
}

func companyDisplayLabel(ctx context.Context, q dbQuerier, id int64) (string, error) {
	if id <= 0 {
		return "", nil
	}
	var name string
	err := q.QueryRow(ctx, `SELECT name FROM companies.companies WHERE id = $1`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}
