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
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// ValidationError reports bad user input and maps to HTTP 422.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }

// NotFoundError reports a missing company or membership and maps to HTTP 404.
type NotFoundError struct {
	Message string
}

func (e NotFoundError) Error() string { return e.Message }

// ForbiddenError reports an unauthorized action and maps to HTTP 403.
type ForbiddenError struct {
	Message string
}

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

const companyColumns = `id, created_at, updated_at, name, address_line_1, address_line_2, city, pincode, state, website, gstin, cin, pan, phone, email`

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
	)
	return c, err
}

func visibleCondition(actor usersLib.Actor, nextArg int) (string, []any, int) {
	if actor.Superuser || actor.UserID <= 0 {
		return "", nil, nextArg
	}
	cond := fmt.Sprintf("id IN (SELECT company_id FROM companies.company_memberships WHERE user_id = $%d)", nextArg)
	return cond, []any{actor.UserID}, nextArg + 1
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

func listCompanies(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, actor usersLib.Actor, luceneQuery, sort string, page, pageSize int, enabled map[string]bool) ([]Company, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 25
	}

	var whereParts []string
	var args []any
	nextArg := 1

	if visSQL, visArgs, next := visibleCondition(actor, nextArg); visSQL != "" {
		whereParts = append(whereParts, visSQL)
		args = append(args, visArgs...)
		nextArg = next
	}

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

func findCompanyScoped(ctx context.Context, q dbQuerier, actor usersLib.Actor, id int64) (Company, bool, error) {
	if id <= 0 {
		return Company{}, false, nil
	}
	whereParts := []string{"id = $1"}
	args := []any{id}
	if visSQL, visArgs, _ := visibleCondition(actor, 2); visSQL != "" {
		whereParts = append(whereParts, visSQL)
		args = append(args, visArgs...)
	}
	sql := fmt.Sprintf(`SELECT %s FROM companies.companies WHERE %s`, companyColumns, strings.Join(whereParts, " AND "))
	c, err := scanCompany(q.QueryRow(ctx, sql, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Company{}, false, nil
	}
	if err != nil {
		return Company{}, false, err
	}
	return c, true, nil
}

func createCompany(ctx context.Context, pool *pgxpool.Pool, input CompanyWrite, ownerUserID int64) (Company, error) {
	if ownerUserID <= 0 {
		return Company{}, ValidationError{Message: "create_company requires a signed-in user"}
	}
	name, err := requireCompanyName(input.Name)
	if err != nil {
		return Company{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Company{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	sql := fmt.Sprintf(
		`INSERT INTO companies.companies (created_at, updated_at, name, address_line_1, address_line_2, city, pincode, state, website, gstin, cin, pan, phone, email)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		 RETURNING %s`,
		companyColumns,
	)
	c, err := scanCompany(tx.QueryRow(
		ctx, sql,
		now, now, name,
		input.AddressLine1, input.AddressLine2, input.City, input.Pincode, input.State,
		input.Website, input.GSTIN, input.CIN, input.PAN, input.Phone, input.Email,
	))
	if err != nil {
		return Company{}, err
	}
	if _, err := addMembershipTx(ctx, tx, c.ID, ownerUserID, true); err != nil {
		return Company{}, err
	}
	if err := tx.Commit(ctx); err != nil {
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
		 SET updated_at = $1, name = $2, address_line_1 = $3, address_line_2 = $4, city = $5, pincode = $6, state = $7, website = $8, gstin = $9, cin = $10, pan = $11, phone = $12, email = $13
		 WHERE id = $14
		 RETURNING %s`,
		companyColumns,
	)
	c, err := scanCompany(q.QueryRow(
		ctx, sql,
		now, name,
		input.AddressLine1, input.AddressLine2, input.City, input.Pincode, input.State,
		input.Website, input.GSTIN, input.CIN, input.PAN, input.Phone, input.Email,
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

func searchCompanies(ctx context.Context, q dbQuerier, actor usersLib.Actor, query string, limit int) ([]Company, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	var whereParts []string
	var args []any
	nextArg := 1

	if visSQL, visArgs, next := visibleCondition(actor, nextArg); visSQL != "" {
		whereParts = append(whereParts, visSQL)
		args = append(args, visArgs...)
		nextArg = next
	}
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

func likePattern(needle string) string {
	escaped := strings.ToLower(needle)
	escaped = strings.ReplaceAll(escaped, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	return "%" + escaped + "%"
}

func addMembershipTx(ctx context.Context, q dbQuerier, companyID, userID int64, ownedBy bool) (CompanyMembership, error) {
	if companyID <= 0 || userID <= 0 {
		return CompanyMembership{}, ValidationError{Message: "membership requires a company and a user"}
	}
	now := time.Now().UTC()
	var m CompanyMembership
	err := q.QueryRow(ctx,
		`INSERT INTO companies.company_memberships (created_at, updated_at, user_id, company_id, owned_by)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, created_at, updated_at, user_id, company_id, owned_by`,
		now, now, userID, companyID, ownedBy,
	).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt, &m.UserID, &m.CompanyID, &m.OwnedBy)
	return m, err
}

func removeMembership(ctx context.Context, q dbQuerier, companyID, membershipID int64) error {
	if membershipID <= 0 {
		return ValidationError{Message: "remove_membership requires a positive id"}
	}
	_, err := q.Exec(ctx, `DELETE FROM companies.company_memberships WHERE id = $1 AND company_id = $2`, membershipID, companyID)
	return err
}

func membershipForUser(ctx context.Context, q dbQuerier, companyID, userID int64) (CompanyMembership, bool, error) {
	var m CompanyMembership
	err := q.QueryRow(ctx,
		`SELECT id, created_at, updated_at, user_id, company_id, owned_by
		 FROM companies.company_memberships
		 WHERE company_id = $1 AND user_id = $2`,
		companyID, userID,
	).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt, &m.UserID, &m.CompanyID, &m.OwnedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return CompanyMembership{}, false, nil
	}
	if err != nil {
		return CompanyMembership{}, false, err
	}
	return m, true, nil
}

func userOwnsCompany(ctx context.Context, q dbQuerier, companyID, userID int64) (bool, error) {
	if companyID <= 0 || userID <= 0 {
		return false, nil
	}
	m, ok, err := membershipForUser(ctx, q, companyID, userID)
	if err != nil || !ok {
		return false, err
	}
	return m.OwnedBy, nil
}

func listMembershipsForCompany(ctx context.Context, q dbQuerier, companyID int64) ([]CompanyMembership, error) {
	rows, err := q.Query(ctx,
		`SELECT id, created_at, updated_at, user_id, company_id, owned_by
		 FROM companies.company_memberships
		 WHERE company_id = $1
		 ORDER BY id ASC`,
		companyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CompanyMembership
	for rows.Next() {
		var m CompanyMembership
		if err := rows.Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt, &m.UserID, &m.CompanyID, &m.OwnedBy); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func listMembershipsForUser(ctx context.Context, q dbQuerier, userID int64) ([]CompanyMembership, error) {
	rows, err := q.Query(ctx,
		`SELECT id, created_at, updated_at, user_id, company_id, owned_by
		 FROM companies.company_memberships
		 WHERE user_id = $1
		 ORDER BY owned_by DESC, id ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CompanyMembership
	for rows.Next() {
		var m CompanyMembership
		if err := rows.Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt, &m.UserID, &m.CompanyID, &m.OwnedBy); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func setActiveCompany(ctx context.Context, q dbQuerier, userID int64, companyID *int64) error {
	if companyID != nil {
		_, ok, err := membershipForUser(ctx, q, *companyID, userID)
		if err != nil {
			return err
		}
		if !ok {
			return ValidationError{Message: "not a member of that company"}
		}
	}
	now := time.Now().UTC()
	_, err := q.Exec(ctx,
		`INSERT INTO companies.company_user_prefs (user_id, active_company_id, updated_at)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (user_id) DO UPDATE SET active_company_id = EXCLUDED.active_company_id, updated_at = EXCLUDED.updated_at`,
		userID, companyID, now,
	)
	return err
}

func activeCompanyForUser(ctx context.Context, q dbQuerier, userID int64) (*int64, error) {
	var hasPref bool
	var preferred *int64
	err := q.QueryRow(ctx,
		`SELECT active_company_id FROM companies.company_user_prefs WHERE user_id = $1`,
		userID,
	).Scan(&preferred)
	if err == nil {
		hasPref = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	// Explicit prefs row with NULL means "no company" — do not fall back.
	if hasPref && preferred == nil {
		return nil, nil
	}

	memberships, err := listMembershipsForUser(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	if len(memberships) == 0 {
		return nil, nil
	}
	if preferred != nil {
		for _, m := range memberships {
			if m.CompanyID == *preferred {
				id := *preferred
				return &id, nil
			}
		}
	}
	for _, m := range memberships {
		if m.OwnedBy {
			id := m.CompanyID
			return &id, nil
		}
	}
	id := memberships[0].CompanyID
	return &id, nil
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

func userDisplayNames(ctx context.Context, q dbQuerier, ids []int64) (map[int64]string, error) {
	names := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	rows, err := q.Query(ctx, `SELECT id, name FROM users.users WHERE id = ANY($1)`, ids)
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
