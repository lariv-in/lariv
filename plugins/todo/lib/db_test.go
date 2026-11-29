package lib

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func setupTestDB(t *testing.T) (*core.App, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TODO_TEST_DSN")
	if dsn == "" {
		t.Skipf("TODO_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS todo CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO users.users (id, name) VALUES (7, 'Ada'), (8, 'Other')`,
		`CREATE SCHEMA todo`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup sql %q: %v", stmt, err)
		}
	}

	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")
	reg, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok {
		t.Fatal("migrations registry missing")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO todo`); err != nil {
		t.Fatal(err)
	}
	for _, pm := range *reg {
		if pm.Plugin != "todo" {
			continue
		}
		for _, m := range pm.Migrations {
			if err := m.Up(ctx, tx); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("migration Up: %v", err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return app, pool
}

func TestSyncCreateRejectMoveAndDelete(t *testing.T) {
	_, pool := setupTestDB(t)
	ctx := context.Background()
	page, err := createPage(ctx, pool, 7, "Errands")
	if err != nil {
		t.Fatal(err)
	}

	created, err := ApplyOps(ctx, pool, 7, page.ID, []ClientOp{{
		Type: "create", OpID: "1", ClientID: "c1", Title: "local", Checked: false,
	}})
	if err != nil {
		t.Fatal(err)
	}
	todo := created.Events[0].todo
	if todo == nil || todo.Title != "local" || todo.Rev != 0 {
		t.Fatalf("create event %+v", created.Events)
	}
	id := todo.ID

	again, err := ApplyOps(ctx, pool, 7, page.ID, []ClientOp{{
		Type: "create", OpID: "2", ClientID: "c1", Title: "ignored", Checked: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if again.Events[0].todo.ID != id || again.Events[0].todo.Title != "local" || again.Events[0].todo.Checked {
		t.Fatalf("create was not idempotent: %+v", again.Events[0].todo)
	}

	typed, err := ApplyOps(ctx, pool, 7, page.ID, []ClientOp{
		{Type: "splice_title", OpID: "3", ID: &id, ClientID: "c1", Rev: 0, Index: 5, Delete: 0, Insert: "!"},
		{Type: "splice_title", OpID: "4", ID: &id, ClientID: "c1", Rev: 1, Index: 0, Delete: 0, Insert: "X"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(typed.Rejects) != 0 || len(typed.Events) != 2 {
		t.Fatalf("splices = %+v rejects %+v", typed.Events, typed.Rejects)
	}

	stale, err := ApplyOps(ctx, pool, 7, page.ID, []ClientOp{{
		Type: "splice_title", OpID: "5", ID: &id, ClientID: "c1", Rev: 0, Index: 0, Delete: 1, Insert: "",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(stale.Events) != 0 || len(stale.Rejects) != 1 || stale.Rejects[0].OpID != "5" || stale.Rejects[0].Todo.Title != "Xlocal!" || stale.Rejects[0].Todo.Rev != 2 {
		t.Fatalf("stale splice %+v", stale)
	}

	snapshot, err := LoadSnapshot(ctx, pool, 7, page.ID)
	if err != nil || len(snapshot) != 1 || snapshot[0].Title != "Xlocal!" || snapshot[0].Order != 0 || snapshot[0].ClientID != "c1" {
		t.Fatalf("snapshot %+v %v", snapshot, err)
	}
	other, err := LoadSnapshot(ctx, pool, 8, page.ID)
	if err != nil || len(other) != 0 {
		t.Fatalf("other user snapshot %+v %v", other, err)
	}

	if _, err := ApplyOps(ctx, pool, 7, page.ID, []ClientOp{{
		Type: "create", OpID: "6", ClientID: "c2", Title: "bread",
	}}); err != nil {
		t.Fatal(err)
	}
	moved, err := ApplyOps(ctx, pool, 7, page.ID, []ClientOp{{
		Type: "move", OpID: "7", ClientID: "c2", Index: 0,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Events) != 1 || moved.Events[0].kind != "move" || moved.Events[0].index != 0 || moved.Events[0].clientID != "c2" {
		t.Fatalf("move %+v", moved.Events)
	}
	ordered, err := LoadSnapshot(ctx, pool, 7, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ordered) != 2 || ordered[0].Title != "bread" || ordered[1].Title != "Xlocal!" || ordered[0].Order != 0 || ordered[1].Order != 1 {
		t.Fatalf("order %+v", ordered)
	}

	if err := deletePage(ctx, pool, 7, page.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM todo.todos WHERE todo_page_id = $1`, page.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("items left %d %v", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM todo.todo_pages WHERE id = $1`, page.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("page left %d %v", n, err)
	}
}
