package lib

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// ValidationError reports bad user input and maps to HTTP 422.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }

// NotFoundError reports a missing customer and maps to HTTP 404.
type NotFoundError struct {
	Message string
}

func (e NotFoundError) Error() string { return e.Message }

// ForbiddenError reports an unauthorized action and maps to HTTP 403.
type ForbiddenError struct {
	Message string
}

func (e ForbiddenError) Error() string { return e.Message }

const customerColumns = `id, created_at, updated_at, is_individual, company_id, individual_id`

const customerNameSQL = `CASE WHEN c.is_individual THEN COALESCE(NULLIF(ct.name, ''), '#' || c.id::text) ELSE COALESCE(NULLIF(co.name, ''), '#' || c.id::text) END`

func scanCustomer(row pgx.Row) (Customer, error) {
	var c Customer
	err := row.Scan(
		&c.ID,
		&c.CreatedAt,
		&c.UpdatedAt,
		&c.IsIndividual,
		&c.CompanyID,
		&c.IndividualID,
	)
	return c, err
}

func validatePartyChoice(companyID, individualID int64) (bool, *int64, *int64, error) {
	hasCompany := companyID > 0
	hasIndividual := individualID > 0
	if hasCompany == hasIndividual {
		return false, nil, nil, ValidationError{Message: "select a company or a contact"}
	}
	if hasIndividual {
		id := individualID
		return true, nil, &id, nil
	}
	id := companyID
	return false, &id, nil, nil
}

func findCustomerByParty(ctx context.Context, pool *pgxpool.Pool, isIndividual bool, companyID, individualID *int64) (int64, bool, error) {
	var query string
	var arg any
	if isIndividual {
		if individualID == nil {
			return 0, false, nil
		}
		query = `SELECT id FROM customer.customers WHERE is_individual = true AND individual_id = $1 LIMIT 1`
		arg = *individualID
	} else {
		if companyID == nil {
			return 0, false, nil
		}
		query = `SELECT id FROM customer.customers WHERE is_individual = false AND company_id = $1 LIMIT 1`
		arg = *companyID
	}
	var id int64
	err := pool.QueryRow(ctx, query, arg).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// createForParty finds an existing customer for the given company or contact, or inserts one.
func createForParty(ctx context.Context, pool *pgxpool.Pool, companyID, individualID int64) (int64, error) {
	isIndividual, companyPtr, individualPtr, err := validatePartyChoice(companyID, individualID)
	if err != nil {
		return 0, err
	}
	if existingID, found, err := findCustomerByParty(ctx, pool, isIndividual, companyPtr, individualPtr); err != nil {
		return 0, err
	} else if found {
		return existingID, nil
	}

	now := time.Now().UTC()
	var id int64
	err = pool.QueryRow(ctx,
		`INSERT INTO customer.customers (created_at, updated_at, is_individual, company_id, individual_id)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id`,
		now, now, isIndividual, companyPtr, individualPtr,
	).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if existingID, found, lookupErr := findCustomerByParty(ctx, pool, isIndividual, companyPtr, individualPtr); lookupErr == nil && found {
				return existingID, nil
			}
		}
		return 0, err
	}
	return id, nil
}

// updateForParty points an existing customer at exactly one company or contact.
func updateForParty(ctx context.Context, pool *pgxpool.Pool, customerID, companyID, individualID int64) (int64, error) {
	if customerID <= 0 {
		return 0, NotFoundError{Message: "customer not found"}
	}
	isIndividual, companyPtr, individualPtr, err := validatePartyChoice(companyID, individualID)
	if err != nil {
		return 0, err
	}
	if _, found, err := findCustomerRow(ctx, pool, customerID); err != nil {
		return 0, err
	} else if !found {
		return 0, NotFoundError{Message: "customer not found"}
	}
	if otherID, found, err := findCustomerByParty(ctx, pool, isIndividual, companyPtr, individualPtr); err != nil {
		return 0, err
	} else if found && otherID != customerID {
		return 0, ValidationError{Message: "customer already exists for that party"}
	}

	now := time.Now().UTC()
	tag, err := pool.Exec(ctx,
		`UPDATE customer.customers
		 SET is_individual = $1, company_id = $2, individual_id = $3, updated_at = $4
		 WHERE id = $5`,
		isIndividual, companyPtr, individualPtr, now, customerID,
	)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, NotFoundError{Message: "customer not found"}
	}
	return customerID, nil
}

func findCustomerRow(ctx context.Context, pool *pgxpool.Pool, customerID int64) (Customer, bool, error) {
	c, err := scanCustomer(pool.QueryRow(ctx,
		`SELECT `+customerColumns+` FROM customer.customers WHERE id = $1`,
		customerID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Customer{}, false, nil
	}
	if err != nil {
		return Customer{}, false, err
	}
	return c, true, nil
}

func requireExistingCustomer(ctx context.Context, pool *pgxpool.Pool, customerID int64) (int64, error) {
	if customerID <= 0 {
		return 0, ValidationError{Message: "select a customer"}
	}
	var id int64
	err := pool.QueryRow(ctx, `SELECT id FROM customer.customers WHERE id = $1`, customerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ValidationError{Message: "select a customer"}
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

func deleteCustomer(ctx context.Context, pool *pgxpool.Pool, customerID int64) error {
	if customerID <= 0 {
		return ValidationError{Message: "delete_customer requires a positive customer id"}
	}
	tag, err := pool.Exec(ctx, `DELETE FROM customer.customers WHERE id = $1`, customerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: fmt.Sprintf("customer %d not found", customerID)}
	}
	return nil
}

func loadCustomerRecord(app *core.App, ctx context.Context, pool *pgxpool.Pool, customerID int64) (CustomerRecord, error) {
	if customerID <= 0 {
		return CustomerRecord{}, ValidationError{Message: "get_customer requires a positive customer id"}
	}
	var rec CustomerRecord
	err := pool.QueryRow(ctx,
		`SELECT c.id, c.created_at, c.updated_at, c.is_individual, c.company_id, c.individual_id, `+customerNameSQL+` AS name
		 FROM customer.customers c
		 LEFT JOIN companies.companies co ON co.id = c.company_id
		 LEFT JOIN contacts.contacts ct ON ct.id = c.individual_id
		 WHERE c.id = $1`,
		customerID,
	).Scan(
		&rec.ID,
		&rec.CreatedAt,
		&rec.UpdatedAt,
		&rec.IsIndividual,
		&rec.CompanyID,
		&rec.IndividualID,
		&rec.Name,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CustomerRecord{}, NotFoundError{Message: fmt.Sprintf("customer %d not found", customerID)}
	}
	if err != nil {
		return CustomerRecord{}, err
	}
	if rec.IsIndividual {
		rec.Kind = "Contact"
	} else {
		rec.Kind = "Company"
	}
	rec.Href = customerDetailHref(app, rec.Customer)
	return rec, nil
}

func customerDetailHref(app *core.App, c Customer) string {
	if app == nil {
		return ""
	}
	if c.IsIndividual {
		if c.IndividualID != nil && *c.IndividualID > 0 {
			if p, err := httplib.Path(app, "contacts", "detail", strconv.FormatInt(*c.IndividualID, 10)); err == nil {
				return p
			}
		}
		return ""
	}
	if c.CompanyID != nil && *c.CompanyID > 0 {
		if p, err := httplib.Path(app, "companies", "detail", strconv.FormatInt(*c.CompanyID, 10)); err == nil {
			return p
		}
	}
	return ""
}

func orderByClause(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-") || strings.Contains(strings.ToUpper(trimmed), "DESC")
	key := strings.TrimPrefix(trimmed, "-")
	key = strings.TrimSpace(strings.SplitN(key, " ", 2)[0])
	switch {
	case strings.EqualFold(key, "Name") || key == "":
		if desc {
			return customerNameSQL + " DESC, c.id ASC"
		}
		return customerNameSQL + " ASC, c.id ASC"
	default:
		return customerNameSQL + " ASC, c.id ASC"
	}
}

func listCustomers(app *core.App, ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, query, sort string, page, pageSize int) ([]CustomerRecord, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 25
	}

	var whereParts []string
	var args []any
	nextArg := 1

	if q := strings.TrimSpace(query); q != "" {
		if needle, isName := extractNameNeedle(q); isName {
			if needle != "" {
				like := "%" + strings.ReplaceAll(strings.ToLower(needle), "%", "\\%") + "%"
				whereParts = append(whereParts, fmt.Sprintf("LOWER(%s) LIKE $%d", customerNameSQL, nextArg))
				args = append(args, like)
				nextArg++
			}
		} else if model != nil {
			pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
			if err != nil {
				return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
			}
			idField, ok := model.Field("id")
			if !ok {
				return nil, 0, errors.New("customer model missing id field")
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
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	const joins = ` FROM customer.customers c
		 LEFT JOIN companies.companies co ON co.id = c.company_id
		 LEFT JOIN contacts.contacts ct ON ct.id = c.individual_id`

	var total int64
	countSQL := `SELECT COUNT(*)` + joins + whereClause
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(
		`SELECT c.id, c.created_at, c.updated_at, c.is_individual, c.company_id, c.individual_id, %s AS name%s%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		customerNameSQL,
		joins,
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

	var out []CustomerRecord
	for rows.Next() {
		var rec CustomerRecord
		if err := rows.Scan(
			&rec.ID,
			&rec.CreatedAt,
			&rec.UpdatedAt,
			&rec.IsIndividual,
			&rec.CompanyID,
			&rec.IndividualID,
			&rec.Name,
		); err != nil {
			return nil, 0, err
		}
		if rec.IsIndividual {
			rec.Kind = "Contact"
		} else {
			rec.Kind = "Company"
		}
		rec.Href = customerDetailHref(app, rec.Customer)
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func extractNameNeedle(q string) (string, bool) {
	if !strings.Contains(q, ":") {
		return q, true
	}
	if strings.HasPrefix(strings.ToLower(q), "name:") && !strings.ContainsAny(q[5:], " \t") {
		val := strings.TrimSpace(q[5:])
		val = strings.Trim(val, `"`)
		return val, true
	}
	return "", false
}

func searchCustomers(app *core.App, ctx context.Context, pool *pgxpool.Pool, query string, limit int) ([]CustomerRecord, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	rows, _, err := listCustomers(app, ctx, pool, nil, strings.TrimSpace(query), "Name ASC", 1, limit)
	return rows, err
}

func shiftPlaceholders(sql string, offset int) string {
	if offset == 0 {
		return sql
	}
	var b strings.Builder
	b.Grow(len(sql) + 8)
	for i := 0; i < len(sql); i++ {
		if sql[i] == '$' && i+1 < len(sql) && sql[i+1] >= '0' && sql[i+1] <= '9' {
			j := i + 1
			for j < len(sql) && sql[j] >= '0' && sql[j] <= '9' {
				j++
			}
			n, _ := strconv.Atoi(sql[i+1 : j])
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n + offset))
			i = j - 1
			continue
		}
		b.WriteByte(sql[i])
	}
	return b.String()
}
