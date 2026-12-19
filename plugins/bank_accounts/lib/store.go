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

func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

const bankAccountSelect = `
	SELECT ba.id, ba.created_at, ba.updated_at, ba.name, ba.account_number,
		COALESCE(ba.ifsc_code, ''), COALESCE(b.bank_name, ''), COALESCE(b.branch_name, '')
	FROM bank_accounts.bank_accounts ba
	LEFT JOIN bank_accounts.banks b ON b.ifsc = ba.ifsc_code`

func scanBankAccount(row pgx.Row) (BankAccount, error) {
	var a BankAccount
	err := row.Scan(
		&a.ID,
		&a.CreatedAt,
		&a.UpdatedAt,
		&a.Name,
		&a.AccountNumber,
		&a.IfscCode,
		&a.BankName,
		&a.BranchName,
	)
	return a, err
}

func findBankAccount(ctx context.Context, pool *pgxpool.Pool, id int64) (BankAccount, bool, error) {
	row := pool.QueryRow(ctx, bankAccountSelect+` WHERE ba.id = $1`, id)
	a, err := scanBankAccount(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BankAccount{}, false, nil
	}
	if err != nil {
		return BankAccount{}, false, err
	}
	return a, true, nil
}

// normalizeIFSC trims and upper-cases an IFSC code.
func normalizeIFSC(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// ensureBankIFSC requires a non-empty IFSC that exists in bank_accounts.banks and returns it
// normalized.
func ensureBankIFSC(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, raw string) (string, error) {
	if _, err := requireNonEmpty("IFSC code", raw); err != nil {
		return "", err
	}
	ifsc := normalizeIFSC(raw)
	var exists bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM bank_accounts.banks WHERE ifsc = $1)`, ifsc).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		return "", ValidationError{Message: fmt.Sprintf("bank IFSC %s not found", ifsc)}
	}
	return ifsc, nil
}

func createBankAccount(ctx context.Context, pool *pgxpool.Pool, input BankAccountWrite) (BankAccount, error) {
	name, err := requireNonEmpty("name", input.Name)
	if err != nil {
		return BankAccount{}, err
	}
	acctNum, err := requireNonEmpty("account number", input.AccountNumber)
	if err != nil {
		return BankAccount{}, err
	}
	ifsc, err := ensureBankIFSC(ctx, pool, input.IfscCode)
	if err != nil {
		return BankAccount{}, err
	}
	now := time.Now().UTC()
	var id int64
	err = pool.QueryRow(ctx, `
		INSERT INTO bank_accounts.bank_accounts (created_at, updated_at, name, account_number, ifsc_code)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`,
		now, now, name, acctNum, ifsc,
	).Scan(&id)
	if err != nil {
		return BankAccount{}, err
	}
	a, found, err := findBankAccount(ctx, pool, id)
	if err != nil {
		return BankAccount{}, err
	}
	if !found {
		return BankAccount{}, NotFoundError{Message: fmt.Sprintf("bank account %d not found", id)}
	}
	return a, nil
}

func updateBankAccount(ctx context.Context, pool *pgxpool.Pool, id int64, input BankAccountWrite) (BankAccount, error) {
	name, err := requireNonEmpty("name", input.Name)
	if err != nil {
		return BankAccount{}, err
	}
	acctNum, err := requireNonEmpty("account number", input.AccountNumber)
	if err != nil {
		return BankAccount{}, err
	}
	ifsc, err := ensureBankIFSC(ctx, pool, input.IfscCode)
	if err != nil {
		return BankAccount{}, err
	}
	now := time.Now().UTC()
	tag, err := pool.Exec(ctx, `
		UPDATE bank_accounts.bank_accounts
		SET updated_at = $1, name = $2, account_number = $3, ifsc_code = $4
		WHERE id = $5`,
		now, name, acctNum, ifsc, id,
	)
	if err != nil {
		return BankAccount{}, err
	}
	if tag.RowsAffected() == 0 {
		return BankAccount{}, NotFoundError{Message: fmt.Sprintf("bank account %d not found", id)}
	}
	a, found, err := findBankAccount(ctx, pool, id)
	if err != nil {
		return BankAccount{}, err
	}
	if !found {
		return BankAccount{}, NotFoundError{Message: fmt.Sprintf("bank account %d not found", id)}
	}
	return a, nil
}

func deleteBankAccount(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM bank_accounts.bank_accounts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: fmt.Sprintf("bank account %d not found", id)}
	}
	return nil
}

func accountOrderByClause(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	switch {
	case strings.EqualFold(key, "Name"):
		if desc {
			return "ba.name DESC, ba.id DESC"
		}
		return "ba.name ASC, ba.id ASC"
	case strings.EqualFold(key, "Account Number"):
		if desc {
			return "ba.account_number DESC, ba.id DESC"
		}
		return "ba.account_number ASC, ba.id ASC"
	case strings.EqualFold(key, "Bank"):
		if desc {
			return "b.bank_name DESC NULLS LAST, ba.id DESC"
		}
		return "b.bank_name ASC NULLS LAST, ba.id ASC"
	case strings.EqualFold(key, "IFSC"):
		if desc {
			return "ba.ifsc_code DESC NULLS LAST, ba.id DESC"
		}
		return "ba.ifsc_code ASC NULLS LAST, ba.id ASC"
	default:
		return "ba.id DESC"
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

func listBankAccounts(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int, enabled map[string]bool) ([]BankAccount, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 12
	}

	var args []any
	whereClause := ""
	if clause, fArgs, err := luceneFilterSQL(ctx, pool, model, "ba", luceneQuery, 1); err != nil {
		return nil, 0, err
	} else if clause != "" {
		whereClause = " WHERE " + clause
		args = append(args, fArgs...)
	}

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM bank_accounts.bank_accounts ba`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// Project only enabled table columns (always selecting ba.id for links and picker values).
	// BranchName is omitted here and loaded only on single-row detail/edit lookups.
	selectCols := []string{"ba.id"}
	type colEntry struct {
		key  string
		col  string
		dest func(*BankAccount) any
	}
	entries := []colEntry{
		{"name", "ba.name", func(a *BankAccount) any { return &a.Name }},
		{"account_number", "ba.account_number", func(a *BankAccount) any { return &a.AccountNumber }},
		{"bank", "COALESCE(b.bank_name, '')", func(a *BankAccount) any { return &a.BankName }},
		{"ifsc_code", "COALESCE(ba.ifsc_code, '')", func(a *BankAccount) any { return &a.IfscCode }},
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
		`SELECT %s FROM bank_accounts.bank_accounts ba LEFT JOIN bank_accounts.banks b ON b.ifsc = ba.ifsc_code%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		strings.Join(selectCols, ", "),
		whereClause,
		accountOrderByClause(sort),
		len(args)+1,
		len(args)+2,
	)
	args = append(args, pageSize, offset)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []BankAccount
	for rows.Next() {
		var item BankAccount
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
