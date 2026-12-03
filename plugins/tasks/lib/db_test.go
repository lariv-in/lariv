package lib

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestDatabaseAssigneeScopeAndPeriodicClaim(t *testing.T) {
	dsn := os.Getenv("TASKS_TEST_DSN")
	if dsn == "" {
		t.Skipf("TASKS_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS users`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS users.users (
		id bigint PRIMARY KEY,
		name text NOT NULL DEFAULT '',
		timezone text NOT NULL DEFAULT 'UTC'
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users.users (id, name) VALUES (1, 'Ada'), (2, 'Bea') ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DROP SCHEMA IF EXISTS tasks CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `CREATE SCHEMA tasks`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO tasks`); err != nil {
		t.Fatal(err)
	}
	if err := createTasksUp(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := addPeriodicTaskInstancesUp(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DROP SCHEMA IF EXISTS tasks CASCADE`)

	todo, err := findStatusByName(ctx, pool, statusTodo)
	if err != nil {
		t.Fatal(err)
	}
	ada, err := createTask(ctx, pool, taskWrite{Title: "Ada task", AssignedToID: 1, StatusID: todo.ID, Due: time.Now().UTC().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createTask(ctx, pool, taskWrite{Title: "Bea task", AssignedToID: 2, StatusID: todo.ID, Due: time.Now().UTC().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	page, err := listTasks(ctx, pool, pool, usersLib.Actor{UserID: 1, Role: usersLib.RoleAdmin}, 0, "", "", "", "", true, 25, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != 1 || page.Rows[0].ID != ada.ID {
		t.Fatalf("assignee scope = %+v", page.Rows)
	}
	last := time.Now().UTC().Add(-2 * time.Hour)
	due := time.Now().UTC().Add(time.Hour)
	var periodicID int64
	err = pool.QueryRow(ctx, `INSERT INTO tasks.periodic_tasks
		(created_at, updated_at, title, description, assigned_to_id, status_id, priority, due_datetime, frequency, last_added_at)
		VALUES (now(), now(), 'Repeat', '', 1, $1, 0, $2, $3, $4) RETURNING id`,
		todo.ID, due, int64(time.Hour), last).Scan(&periodicID)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := listPeriodic(ctx, pool, usersLib.Actor{Superuser: true, UserID: 1})
	if err != nil {
		t.Fatal(err)
	}
	var found periodicRow
	for _, row := range rows {
		if row.ID == periodicID {
			found = row
		}
	}
	if found.ID == 0 {
		t.Fatal("periodic row missing")
	}
	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")
	if err := materializePeriodic(ctx, app, pool, found, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	var spawnedTasks int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tasks.tasks WHERE title = 'Repeat'`).Scan(&spawnedTasks); err != nil {
		t.Fatal(err)
	}
	if spawnedTasks != 0 {
		t.Fatalf("expected 0 tasks rows, got %d", spawnedTasks)
	}
	var spawned int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tasks.periodic_task_instances WHERE periodic_task_id = $1 AND title = 'Repeat'`, periodicID).Scan(&spawned); err != nil {
		t.Fatal(err)
	}
	if spawned != 1 {
		t.Fatalf("spawned %d", spawned)
	}
	if err := materializePeriodic(ctx, app, pool, found, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tasks.periodic_task_instances WHERE periodic_task_id = $1 AND title = 'Repeat'`, periodicID).Scan(&spawned); err != nil {
		t.Fatal(err)
	}
	if spawned != 1 {
		t.Fatalf("second claim spawned %d", spawned)
	}
}
