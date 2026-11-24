package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const pageSize = 12

var (
	errNotFound = errors.New("user not found")

	publicColumns = []string{
		"id", "created_at", "updated_at", "name", "email", "phone", "role", "timezone", "last_login_time",
	}
	authColumns = []string{
		"id", "created_at", "updated_at", "name", "email", "phone", "role", "timezone", "last_login_time",
		"password", "password_salt",
	}
)

type conflictError struct {
	Constraint string
}

func (e *conflictError) Error() string {
	return "unique violation on " + e.Constraint
}

type listFilter struct {
	Name             string
	Email            string
	Phone            string
	Sort             string
	Page             int
	ShowLastLogin    bool
	ExcludeSuperuser bool
}

type newUser struct {
	Name     string
	Email    *string
	Phone    string
	Role     string
	Timezone string
	Password []byte
	Salt     []byte
}

type userPatch struct {
	Name     string
	Email    *string
	Phone    string
	Timezone string
	Role     string
	SetRole  bool
}

func database(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("pg database pool not found")
	}
	return pool, nil
}

func dollar() sq.StatementBuilderType {
	return sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
}

func quotedColumn(model *pgdb.Model, name string) (string, error) {
	field, ok := model.Field(name)
	if !ok || field == nil {
		return "", fmt.Errorf("user model has no column %q", name)
	}
	column := field.Name()
	if column == "" {
		return "", fmt.Errorf("user model column %q has an empty name", name)
	}
	return pgx.Identifier{column}.Sanitize(), nil
}

func quotedColumns(model *pgdb.Model, names []string) ([]string, error) {
	out := make([]string, len(names))
	for i, name := range names {
		column, err := quotedColumn(model, name)
		if err != nil {
			return nil, err
		}
		out[i] = column
	}
	return out, nil
}

func tableIdent(model *pgdb.Model) (string, error) {
	if model == nil || model.Schema == "" || model.Table == "" {
		return "", errors.New("user model is missing a schema or table")
	}
	return pgx.Identifier{model.Schema, model.Table}.Sanitize(), nil
}

func containsPattern(value string) string {
	var b strings.Builder
	b.WriteByte('%')
	for _, r := range value {
		switch r {
		case '%', '_', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('%')
	return b.String()
}

func splitSort(raw string) (label, dir string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "DESC"
	}
	upper := strings.ToUpper(raw)
	switch {
	case strings.HasSuffix(upper, " DESC"):
		return strings.TrimSpace(raw[:len(raw)-5]), "DESC"
	case strings.HasSuffix(upper, " ASC"):
		return strings.TrimSpace(raw[:len(raw)-4]), "ASC"
	default:
		return raw, "ASC"
	}
}

func sortField(label string, showLastLogin bool) (string, bool) {
	switch strings.ToLower(label) {
	case "name":
		return "name", true
	case "email":
		return "email", true
	case "phone":
		return "phone", true
	case "last login":
		if !showLastLogin {
			return "", false
		}
		return "last_login_time", true
	default:
		return "", false
	}
}

func orderBy(model *pgdb.Model, filter listFilter) (string, error) {
	label, dir := splitSort(filter.Sort)
	field := "id"
	useDir := "DESC"
	if label != "" {
		if mapped, ok := sortField(label, filter.ShowLastLogin); ok {
			field = mapped
			useDir = dir
		}
	}
	if useDir != "ASC" && useDir != "DESC" {
		return "", errors.New("invalid sort direction")
	}
	column, err := quotedColumn(model, field)
	if err != nil {
		return "", err
	}
	return column + " " + useDir, nil
}

func applyFilters(b sq.SelectBuilder, model *pgdb.Model, filter listFilter) (sq.SelectBuilder, error) {
	pairs := []struct {
		value string
		name  string
	}{
		{filter.Name, "name"},
		{filter.Email, "email"},
		{filter.Phone, "phone"},
	}
	for _, pair := range pairs {
		if pair.value == "" {
			continue
		}
		column, err := quotedColumn(model, pair.name)
		if err != nil {
			return b, err
		}
		b = b.Where(sq.Expr(column+" ILIKE ? ESCAPE '\\'", containsPattern(pair.value)))
	}
	if filter.ExcludeSuperuser {
		column, err := quotedColumn(model, "role")
		if err != nil {
			return b, err
		}
		b = b.Where(sq.Expr(column+" <> ?", RoleSuperuser))
	}
	return b, nil
}

func buildListSQL(app *core.App, filter listFilter) (string, []any, error) {
	model, err := Model(app)
	if err != nil {
		return "", nil, err
	}
	table, err := tableIdent(model)
	if err != nil {
		return "", nil, err
	}
	columns, err := quotedColumns(model, publicColumns)
	if err != nil {
		return "", nil, err
	}
	order, err := orderBy(model, filter)
	if err != nil {
		return "", nil, err
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	builder := dollar().Select(columns...).From(table).OrderBy(order).Limit(pageSize).Offset(uint64(page-1) * pageSize)
	builder, err = applyFilters(builder, model, filter)
	if err != nil {
		return "", nil, err
	}
	return builder.ToSql()
}

func countQuery(app *core.App, filter listFilter) (string, []any, error) {
	model, err := Model(app)
	if err != nil {
		return "", nil, err
	}
	table, err := tableIdent(model)
	if err != nil {
		return "", nil, err
	}
	builder := dollar().Select("count(*)").From(table)
	builder, err = applyFilters(builder, model, filter)
	if err != nil {
		return "", nil, err
	}
	return builder.ToSql()
}

func deleteQuery(app *core.App, id int64) (string, []any, error) {
	model, err := Model(app)
	if err != nil {
		return "", nil, err
	}
	table, err := tableIdent(model)
	if err != nil {
		return "", nil, err
	}
	idColumn, err := quotedColumn(model, "id")
	if err != nil {
		return "", nil, err
	}
	return dollar().Delete(table).Where(sq.Expr(idColumn+" = ?", id)).ToSql()
}

func touchLoginQuery(app *core.App, id int64) (string, []any, error) {
	model, err := Model(app)
	if err != nil {
		return "", nil, err
	}
	table, err := tableIdent(model)
	if err != nil {
		return "", nil, err
	}
	idColumn, err := quotedColumn(model, "id")
	if err != nil {
		return "", nil, err
	}
	loginColumn, err := quotedColumn(model, "last_login_time")
	if err != nil {
		return "", nil, err
	}
	return dollar().Update(table).Set(loginColumn, sq.Expr("now()")).Where(sq.Expr(idColumn+" = ?", id)).ToSql()
}

func nullBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

func nullString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func mapWriteErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return &conflictError{Constraint: pgErr.ConstraintName}
	}
	return err
}

func scanPublic(row pgx.Row) (User, error) {
	var user User
	err := row.Scan(
		&user.ID,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Name,
		&user.Email,
		&user.Phone,
		&user.Role,
		&user.Timezone,
		&user.LastLoginTime,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errNotFound
	}
	return user, err
}

func scanAuth(row pgx.Row) (User, error) {
	var user User
	err := row.Scan(
		&user.ID,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Name,
		&user.Email,
		&user.Phone,
		&user.Role,
		&user.Timezone,
		&user.LastLoginTime,
		&user.Password,
		&user.PasswordSalt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errNotFound
	}
	return user, err
}

func listUsers(ctx context.Context, pool *pgxpool.Pool, app *core.App, filter listFilter) ([]User, int64, error) {
	countSQL, countArgs, err := countQuery(app, filter)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := pool.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sql, args, err := buildListSQL(app, filter)
	if err != nil {
		return nil, 0, err
	}
	users, err := queryUsers(ctx, pool, sql, args)
	if err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func searchUsers(ctx context.Context, pool *pgxpool.Pool, app *core.App, filter listFilter) ([]User, error) {
	filter.Page = 1
	sql, args, err := buildListSQL(app, filter)
	if err != nil {
		return nil, err
	}
	return queryUsers(ctx, pool, sql, args)
}

func queryUsers(ctx context.Context, pool *pgxpool.Pool, sql string, args []any) ([]User, error) {
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []User
	for rows.Next() {
		user, err := scanPublic(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return users, nil
}

func getUser(ctx context.Context, pool *pgxpool.Pool, app *core.App, id int64) (User, error) {
	return getByID(ctx, pool, app, id, publicColumns, scanPublic)
}

func getAuthUser(ctx context.Context, pool *pgxpool.Pool, app *core.App, id int64) (User, error) {
	return getByID(ctx, pool, app, id, authColumns, scanAuth)
}

func getByID(ctx context.Context, pool *pgxpool.Pool, app *core.App, id int64, names []string, scan func(pgx.Row) (User, error)) (User, error) {
	model, err := Model(app)
	if err != nil {
		return User{}, err
	}
	table, err := tableIdent(model)
	if err != nil {
		return User{}, err
	}
	columns, err := quotedColumns(model, names)
	if err != nil {
		return User{}, err
	}
	idColumn, err := quotedColumn(model, "id")
	if err != nil {
		return User{}, err
	}
	sql, args, err := dollar().Select(columns...).From(table).Where(sq.Expr(idColumn+" = ?", id)).ToSql()
	if err != nil {
		return User{}, err
	}
	return scan(pool.QueryRow(ctx, sql, args...))
}

func findByEmail(ctx context.Context, pool *pgxpool.Pool, app *core.App, email string) (User, error) {
	model, err := Model(app)
	if err != nil {
		return User{}, err
	}
	table, err := tableIdent(model)
	if err != nil {
		return User{}, err
	}
	columns, err := quotedColumns(model, authColumns)
	if err != nil {
		return User{}, err
	}
	emailColumn, err := quotedColumn(model, "email")
	if err != nil {
		return User{}, err
	}
	sql, args, err := dollar().Select(columns...).From(table).Where(sq.Expr(emailColumn+" = ?", email)).ToSql()
	if err != nil {
		return User{}, err
	}
	return scanAuth(pool.QueryRow(ctx, sql, args...))
}

func insertUser(ctx context.Context, pool *pgxpool.Pool, app *core.App, user newUser) (int64, error) {
	model, err := Model(app)
	if err != nil {
		return 0, err
	}
	table, err := tableIdent(model)
	if err != nil {
		return 0, err
	}
	names := []string{"created_at", "updated_at", "name", "email", "phone", "role", "password", "password_salt", "timezone"}
	columns, err := quotedColumns(model, names)
	if err != nil {
		return 0, err
	}
	idColumn, err := quotedColumn(model, "id")
	if err != nil {
		return 0, err
	}
	sql, args, err := dollar().Insert(table).Columns(columns...).Values(
		sq.Expr("now()"),
		sq.Expr("now()"),
		user.Name,
		nullString(user.Email),
		user.Phone,
		user.Role,
		nullBytes(user.Password),
		nullBytes(user.Salt),
		user.Timezone,
	).Suffix("RETURNING " + idColumn).ToSql()
	if err != nil {
		return 0, err
	}
	var id int64
	if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
		return 0, mapWriteErr(err)
	}
	return id, nil
}

func updateUser(ctx context.Context, pool *pgxpool.Pool, app *core.App, id int64, patch userPatch) error {
	model, err := Model(app)
	if err != nil {
		return err
	}
	table, err := tableIdent(model)
	if err != nil {
		return err
	}
	updated, err := quotedColumn(model, "updated_at")
	if err != nil {
		return err
	}
	name, err := quotedColumn(model, "name")
	if err != nil {
		return err
	}
	email, err := quotedColumn(model, "email")
	if err != nil {
		return err
	}
	phone, err := quotedColumn(model, "phone")
	if err != nil {
		return err
	}
	timezone, err := quotedColumn(model, "timezone")
	if err != nil {
		return err
	}
	idColumn, err := quotedColumn(model, "id")
	if err != nil {
		return err
	}
	builder := dollar().Update(table).
		Set(updated, sq.Expr("now()")).
		Set(name, patch.Name).
		Set(email, nullString(patch.Email)).
		Set(phone, patch.Phone).
		Set(timezone, patch.Timezone).
		Where(sq.Expr(idColumn+" = ?", id))
	if patch.SetRole {
		role, err := quotedColumn(model, "role")
		if err != nil {
			return err
		}
		builder = builder.Set(role, patch.Role)
	}
	sql, args, err := builder.ToSql()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, sql, args...)
	return mapWriteErr(err)
}

func setPassword(ctx context.Context, pool *pgxpool.Pool, app *core.App, id int64, hash, salt []byte) error {
	model, err := Model(app)
	if err != nil {
		return err
	}
	table, err := tableIdent(model)
	if err != nil {
		return err
	}
	updated, err := quotedColumn(model, "updated_at")
	if err != nil {
		return err
	}
	password, err := quotedColumn(model, "password")
	if err != nil {
		return err
	}
	passwordSalt, err := quotedColumn(model, "password_salt")
	if err != nil {
		return err
	}
	idColumn, err := quotedColumn(model, "id")
	if err != nil {
		return err
	}
	sql, args, err := dollar().Update(table).
		Set(updated, sq.Expr("now()")).
		Set(password, hash).
		Set(passwordSalt, salt).
		Where(sq.Expr(idColumn+" = ?", id)).
		ToSql()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, sql, args...)
	return err
}

func deleteUser(ctx context.Context, pool *pgxpool.Pool, app *core.App, id int64) error {
	sql, args, err := deleteQuery(app, id)
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

func touchLogin(ctx context.Context, pool *pgxpool.Pool, app *core.App, id int64) error {
	sql, args, err := touchLoginQuery(app, id)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, sql, args...)
	return err
}

func allUsers(ctx context.Context, pool *pgxpool.Pool, app *core.App) ([]User, error) {
	model, err := Model(app)
	if err != nil {
		return nil, err
	}
	table, err := tableIdent(model)
	if err != nil {
		return nil, err
	}
	columns, err := quotedColumns(model, []string{"id", "name", "email", "phone"})
	if err != nil {
		return nil, err
	}
	idColumn, err := quotedColumn(model, "id")
	if err != nil {
		return nil, err
	}
	sql, args, err := dollar().Select(columns...).From(table).OrderBy(idColumn + " ASC").ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []User
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Name, &user.Email, &user.Phone); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return users, nil
}

func updateContact(ctx context.Context, pool *pgxpool.Pool, app *core.App, id int64, email *string, phone string) error {
	model, err := Model(app)
	if err != nil {
		return err
	}
	table, err := tableIdent(model)
	if err != nil {
		return err
	}
	updated, err := quotedColumn(model, "updated_at")
	if err != nil {
		return err
	}
	emailColumn, err := quotedColumn(model, "email")
	if err != nil {
		return err
	}
	phoneColumn, err := quotedColumn(model, "phone")
	if err != nil {
		return err
	}
	idColumn, err := quotedColumn(model, "id")
	if err != nil {
		return err
	}
	sql, args, err := dollar().Update(table).
		Set(updated, sq.Expr("now()")).
		Set(emailColumn, nullString(email)).
		Set(phoneColumn, phone).
		Where(sq.Expr(idColumn+" = ?", id)).
		ToSql()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, sql, args...)
	return mapWriteErr(err)
}
