package lib

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// ValidationError reports bad user input and maps to HTTP 422.
type ValidationError struct {
	Message string
}

// Error returns the validation failure message.
func (e ValidationError) Error() string { return e.Message }

// NotFoundError reports a missing resource and maps to HTTP 404.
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

var placeholderRE = regexp.MustCompile(`\$(\d+)`)

// shiftPlaceholders bumps every $N parameter marker by offset so a Lucene subquery
// can be embedded inside an outer query without placeholder collisions.
func shiftPlaceholders(sql string, offset int) string {
	if offset == 0 {
		return sql
	}
	return placeholderRE.ReplaceAllStringFunc(sql, func(m string) string {
		n, err := strconv.Atoi(m[1:])
		if err != nil {
			return m
		}
		return "$" + strconv.Itoa(n+offset)
	})
}

func requireNonEmpty(label, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", ValidationError{Message: label + " is required"}
	}
	return trimmed, nil
}

func optText(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

const addressSelect = `
	SELECT a.id, a.created_at, a.updated_at, a.label, a.line_1,
		COALESCE(a.line_2, ''), COALESCE(a.landmark, ''), COALESCE(a.city, ''),
		COALESCE(a.pincode, ''), COALESCE(p.office_name, ''), COALESCE(p.district, ''), COALESCE(p.state_name, '')
	FROM addresses.addresses a
	LEFT JOIN addresses.pin_codes p ON p.pincode = a.pincode`

func scanAddress(row pgx.Row) (Address, error) {
	var a Address
	err := row.Scan(
		&a.ID,
		&a.CreatedAt,
		&a.UpdatedAt,
		&a.Label,
		&a.Line1,
		&a.Line2,
		&a.Landmark,
		&a.City,
		&a.PinCode,
		&a.OfficeName,
		&a.District,
		&a.StateName,
	)
	return a, err
}

func findAddress(ctx context.Context, pool *pgxpool.Pool, id int64) (Address, bool, error) {
	row := pool.QueryRow(ctx, addressSelect+` WHERE a.id = $1`, id)
	a, err := scanAddress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Address{}, false, nil
	}
	if err != nil {
		return Address{}, false, err
	}
	return a, true, nil
}

// normalizePinCode trims whitespace around a pin code.
func normalizePinCode(raw string) string {
	return strings.TrimSpace(raw)
}

// ensurePinCode requires a non-empty pin code that exists in addresses.pin_codes and returns it normalized.
func ensurePinCode(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, raw string) (string, error) {
	pin, err := requireNonEmpty("pin code", raw)
	if err != nil {
		return "", err
	}
	var exists bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM addresses.pin_codes WHERE pincode = $1)`, pin).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		return "", ValidationError{Message: fmt.Sprintf("pin code %s not found", pin)}
	}
	return pin, nil
}

func createAddress(ctx context.Context, pool *pgxpool.Pool, input AddressWrite) (Address, error) {
	label, err := requireNonEmpty("label", input.Label)
	if err != nil {
		return Address{}, err
	}
	line1, err := requireNonEmpty("address line 1", input.Line1)
	if err != nil {
		return Address{}, err
	}
	pin, err := ensurePinCode(ctx, pool, input.PinCode)
	if err != nil {
		return Address{}, err
	}
	now := time.Now().UTC()
	var id int64
	err = pool.QueryRow(ctx, `
		INSERT INTO addresses.addresses (created_at, updated_at, label, line_1, line_2, landmark, city, pincode)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		now, now, label, line1, optText(input.Line2), optText(input.Landmark), optText(input.City), pin,
	).Scan(&id)
	if err != nil {
		return Address{}, err
	}
	a, found, err := findAddress(ctx, pool, id)
	if err != nil {
		return Address{}, err
	}
	if !found {
		return Address{}, NotFoundError{Message: fmt.Sprintf("address %d not found", id)}
	}
	return a, nil
}

func updateAddress(ctx context.Context, pool *pgxpool.Pool, id int64, input AddressWrite) (Address, error) {
	label, err := requireNonEmpty("label", input.Label)
	if err != nil {
		return Address{}, err
	}
	line1, err := requireNonEmpty("address line 1", input.Line1)
	if err != nil {
		return Address{}, err
	}
	pin, err := ensurePinCode(ctx, pool, input.PinCode)
	if err != nil {
		return Address{}, err
	}
	now := time.Now().UTC()
	tag, err := pool.Exec(ctx, `
		UPDATE addresses.addresses
		SET updated_at = $1, label = $2, line_1 = $3, line_2 = $4, landmark = $5, city = $6, pincode = $7
		WHERE id = $8`,
		now, label, line1, optText(input.Line2), optText(input.Landmark), optText(input.City), pin, id,
	)
	if err != nil {
		return Address{}, err
	}
	if tag.RowsAffected() == 0 {
		return Address{}, NotFoundError{Message: fmt.Sprintf("address %d not found", id)}
	}
	a, found, err := findAddress(ctx, pool, id)
	if err != nil {
		return Address{}, err
	}
	if !found {
		return Address{}, NotFoundError{Message: fmt.Sprintf("address %d not found", id)}
	}
	return a, nil
}

func deleteAddress(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM addresses.addresses WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: fmt.Sprintf("address %d not found", id)}
	}
	return nil
}

func addressOrderByClause(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	switch {
	case strings.EqualFold(key, "Label"):
		if desc {
			return "a.label DESC, a.id DESC"
		}
		return "a.label ASC, a.id ASC"
	case strings.EqualFold(key, "City"):
		if desc {
			return "a.city DESC NULLS LAST, a.id DESC"
		}
		return "a.city ASC NULLS LAST, a.id ASC"
	case strings.EqualFold(key, "Pin Code"):
		if desc {
			return "a.pincode DESC, a.id DESC"
		}
		return "a.pincode ASC, a.id ASC"
	case strings.EqualFold(key, "District"):
		if desc {
			return "p.district DESC NULLS LAST, a.id DESC"
		}
		return "p.district ASC NULLS LAST, a.id ASC"
	case strings.EqualFold(key, "State"):
		if desc {
			return "p.state_name DESC NULLS LAST, a.id DESC"
		}
		return "p.state_name ASC NULLS LAST, a.id ASC"
	default:
		return "a.id DESC"
	}
}

// luceneFilterSQL compiles a Lucene search string into an "<alias>.id IN (...)" predicate
// with placeholders shifted to start at nextArg. Empty queries return ("", nil, nil).
func luceneFilterSQL(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, alias, luceneQuery string, nextArg int) (string, []any, error) {
	q := strings.TrimSpace(luceneQuery)
	if q == "" {
		return "", nil, nil
	}
	pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
	if err != nil {
		return "", nil, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
	}
	idField, ok := model.Field("id")
	if !ok {
		return "", nil, errors.New("model missing id field")
	}
	subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
	if err != nil {
		return "", nil, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
	}
	shifted := shiftPlaceholders(subSQL, nextArg-1)
	return alias + ".id IN (" + shifted + ")", subArgs, nil
}

func listAddresses(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int, enabled map[string]bool) ([]Address, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}

	var args []any
	whereClause := ""
	if clause, fArgs, err := luceneFilterSQL(ctx, pool, model, "a", luceneQuery, 1); err != nil {
		return nil, 0, err
	} else if clause != "" {
		whereClause = " WHERE " + clause
		args = append(args, fArgs...)
	}

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM addresses.addresses a`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	selectCols := []string{"a.id"}
	type colEntry struct {
		key  string
		col  string
		dest func(*Address) any
	}
	entries := []colEntry{
		{"label", "a.label", func(a *Address) any { return &a.Label }},
		{"line_1", "a.line_1", func(a *Address) any { return &a.Line1 }},
		{"city", "COALESCE(a.city, '')", func(a *Address) any { return &a.City }},
		{"pincode", "COALESCE(a.pincode, '')", func(a *Address) any { return &a.PinCode }},
		{"district", "COALESCE(p.district, '')", func(a *Address) any { return &a.District }},
		{"state_name", "COALESCE(p.state_name, '')", func(a *Address) any { return &a.StateName }},
	}

	var active []colEntry
	for _, e := range entries {
		if enabled == nil || enabled[e.key] {
			selectCols = append(selectCols, e.col)
			active = append(active, e)
		}
	}

	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(
		`SELECT %s FROM addresses.addresses a LEFT JOIN addresses.pin_codes p ON p.pincode = a.pincode%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		strings.Join(selectCols, ", "),
		whereClause,
		addressOrderByClause(sort),
		len(args)+1,
		len(args)+2,
	)
	args = append(args, pageSize, offset)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []Address
	for rows.Next() {
		var item Address
		dests := make([]any, 0, 1+len(active))
		dests = append(dests, &item.ID)
		for _, e := range active {
			dests = append(dests, e.dest(&item))
		}
		if err := rows.Scan(dests...); err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}
