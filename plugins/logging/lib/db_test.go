package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func testPostgresPool(t *testing.T, app *core.App) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("LOGGING_TEST_DSN")
	if dsn == "" {
		t.Skipf("LOGGING_TEST_DSN not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()

	// Reset throwaway schemas before opening the hooked pool.
	adminPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS sample CASCADE`,
		`DROP SCHEMA IF EXISTS logging CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`CREATE SCHEMA users`,
		`CREATE SCHEMA logging`,
		`CREATE SCHEMA sample`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY, name text NOT NULL, email text)`,
		`INSERT INTO users.users (id, name, email) VALUES (10, 'Ada Lovelace', 'ada@example.com')`,
		`CREATE TABLE sample.items (id bigserial PRIMARY KEY, title text NOT NULL)`,
		`CREATE TABLE sample.composite_pk (a bigint NOT NULL, b bigint NOT NULL, PRIMARY KEY (a, b))`,
	} {
		if _, err := adminPool.Exec(ctx, stmt); err != nil {
			adminPool.Close()
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	adminPool.Close()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	hooks, err := pgdb.PrepareConnHooks(app)
	if err != nil {
		t.Fatalf("PrepareConnHooks: %v", err)
	}
	cfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		for _, hook := range hooks {
			ok, err := hook(ctx, conn)
			if !ok || err != nil {
				return ok, err
			}
		}
		return true, nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("NewWithConfig: %v", err)
	}
	t.Cleanup(pool.Close)
	app.SetItem(pool, "db", "pg")
	return pool
}

func runLoggingTestMigrations(t *testing.T, ctx context.Context, app *core.App, pool *pgxpool.Pool) {
	t.Helper()
	reg, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || reg == nil {
		t.Fatal("migrations missing")
	}
	for _, pm := range *reg {
		if pm.Plugin != "logging" {
			continue
		}
		for _, m := range pm.Migrations {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			if _, err := tx.Exec(ctx, `SET LOCAL search_path TO logging`); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("search_path: %v", err)
			}
			if err := m.Up(ctx, tx); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("migration %s: %v", m.Name, err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit: %v", err)
			}
		}
	}
	afterHooks, err := migration.AfterHooks(app)
	if err != nil {
		t.Fatalf("AfterHooks: %v", err)
	}
	for _, hook := range afterHooks {
		if err := hook(ctx, pool); err != nil {
			t.Fatalf("AfterHook: %v", err)
		}
	}
}

func TestLoggingPostgresTriggersAndQueries(t *testing.T) {
	app := newTestApp(t)
	_ = webcomponents.Registry{}
	_ = httplib.MethodGet
	_ = usersLib.RoleAdmin

	ctx := context.Background()
	pool := testPostgresPool(t, app)
	runLoggingTestMigrations(t, ctx, app, pool)

	// Trigger must not exist on composite_pk or logs, and must exist on sample.items & users.users.
	var trigCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM pg_trigger t
		JOIN pg_class c ON c.oid = t.tgrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE t.tgname = 'logging_audit' AND n.nspname = 'sample' AND c.relname = 'composite_pk'
	`).Scan(&trigCount); err != nil {
		t.Fatalf("check composite_pk trigger: %v", err)
	}
	if trigCount != 0 {
		t.Fatalf("composite_pk unexpectedly has logging_audit trigger")
	}

	// Authenticated actor context stamps app.user_id via PrepareConn.
	actorCtx := context.WithValue(ctx, testActorKey{}, usersLib.Actor{UserID: 10, Role: usersLib.RoleAdmin})
	var itemID int64
	if err := pool.QueryRow(actorCtx, `INSERT INTO sample.items (title) VALUES ('First') RETURNING id`).Scan(&itemID); err != nil {
		t.Fatalf("insert sample.items: %v", err)
	}
	if _, err := pool.Exec(actorCtx, `UPDATE sample.items SET title = 'Second' WHERE id = $1`, itemID); err != nil {
		t.Fatalf("update sample.items: %v", err)
	}

	// Unauthenticated context clears app.user_id so pooled connections never leak previous actor.
	if _, err := pool.Exec(ctx, `DELETE FROM sample.items WHERE id = $1`, itemID); err != nil {
		t.Fatalf("delete sample.items: %v", err)
	}

	res, err := LoadLogs(ctx, app, pool, ListFilter{
		Query: fmt.Sprintf(`schema_name:sample AND table_name:items AND row_id:%d`, itemID),
		Sort:  "CreatedAt ASC",
	})
	if err != nil {
		t.Fatalf("LoadLogs: %v", err)
	}
	if res.Total != 3 || len(res.Logs) != 3 {
		t.Fatalf("got %d logs (total %d), want 3", len(res.Logs), res.Total)
	}

	// Verify Create, Update, Delete order, schema_name, table_name, user_id, and JSON diff sides.
	if res.Logs[0].LogKind != KindCreate || res.Logs[0].UserID == nil || *res.Logs[0].UserID != 10 {
		t.Fatalf("unexpected Create log: %+v", res.Logs[0])
	}
	if res.Logs[0].SchemaName != "sample" || res.Logs[0].TableName != "items" {
		t.Fatalf("unexpected schema/table: %s.%s", res.Logs[0].SchemaName, res.Logs[0].TableName)
	}
	if res.Logs[1].LogKind != KindUpdate || res.Logs[1].UserID == nil || *res.Logs[1].UserID != 10 {
		t.Fatalf("unexpected Update log: %+v", res.Logs[1])
	}
	left, right := LogDescriptionSides(string(res.Logs[1].LogKind), res.Logs[1].Description)
	if !strings.Contains(left, `"First"`) || !strings.Contains(right, `"Second"`) {
		t.Fatalf("unexpected Update sides: left=%s right=%s", left, right)
	}
	if res.Logs[2].LogKind != KindDelete || res.Logs[2].UserID != nil {
		t.Fatalf("expected Delete log with nil UserID (no leakage), got %+v", res.Logs[2])
	}

	// Verify JSONPath and ManyToOne relation queries via Lucene.
	relRes, err := LoadLogs(ctx, app, pool, ListFilter{
		Query: `user.name:Ada AND description.after.title:Second`,
	})
	if err != nil {
		t.Fatalf("LoadLogs relation+jsonpath: %v", err)
	}
	if relRes.Total != 1 || relRes.Logs[0].LogKind != KindUpdate {
		t.Fatalf("unexpected relation+jsonpath result: %+v", relRes)
	}
	var desc map[string]any
	if err := json.Unmarshal(relRes.Logs[0].Description, &desc); err != nil {
		t.Fatalf("unmarshal description: %v", err)
	}

	got, err := GetLog(ctx, app, pool, res.Logs[1].ID)
	if err != nil {
		t.Fatalf("GetLog: %v", err)
	}
	if got.ID != res.Logs[1].ID || got.LogKind != KindUpdate || got.RowID != itemID {
		t.Fatalf("unexpected GetLog result: %+v", got)
	}
	if _, err := GetLog(ctx, app, pool, 999999999); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for missing log, got %v", err)
	}
}
