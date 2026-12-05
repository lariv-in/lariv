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
	beaSub, err := createTask(ctx, pool, taskWrite{Title: "Bea subtask", AssignedToID: 2, StatusID: todo.ID, ParentID: ada.ID, Due: time.Now().UTC().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	page, err := listTasks(ctx, pool, pool, usersLib.Actor{UserID: 1, Role: usersLib.RoleAdmin}, 0, "", "", "", "", true, 25, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != 1 || page.Rows[0].ID != ada.ID {
		t.Fatalf("assignee scope = %+v", page.Rows)
	}
	beaPage, err := listTasks(ctx, pool, pool, usersLib.Actor{UserID: 2, Role: usersLib.RoleAdmin}, 0, "", "", "", "", true, 25, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(beaPage.Rows) != 2 || beaPage.Rows[0].ID == ada.ID || beaPage.Rows[1].ID == ada.ID || (beaPage.Rows[0].ID != beaSub.ID && beaPage.Rows[1].ID != beaSub.ID) {
		t.Fatalf("non-superuser leaked ancestor task = %+v", beaPage.Rows)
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

func TestCatchUpPeriodicOnCreateAndUpdate(t *testing.T) {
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
	if _, err := pool.Exec(ctx, `INSERT INTO users.users (id, name) VALUES (1, 'Ada') ON CONFLICT (id) DO NOTHING`); err != nil {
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

	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")

	todo, err := findStatusByName(ctx, pool, statusTodo)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	startDue := now.Add(-2*time.Hour - 30*time.Minute) // 09:30, 10:30, 11:30 <= 12:00 (3 missed)
	id, err := savePeriodic(ctx, pool, 0, periodicWrite{
		Title:        "Hourly check",
		AssignedToID: 1,
		StatusID:     todo.ID,
		Due:          startDue,
		Frequency:    int64(time.Hour),
		LastAdded:    now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := catchUpPeriodic(ctx, app, pool, id, now); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tasks.periodic_task_instances WHERE periodic_task_id = $1`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("expected 3 caught-up instances, got %d", count)
	}

	var nextDue, lastAdded time.Time
	if err := pool.QueryRow(ctx, `SELECT due_datetime, last_added_at FROM tasks.periodic_tasks WHERE id = $1`, id).Scan(&nextDue, &lastAdded); err != nil {
		t.Fatal(err)
	}
	wantNextDue := now.Add(30 * time.Minute) // 12:30
	wantLastAdded := now.Add(-30 * time.Minute) // 11:30
	if !nextDue.Equal(wantNextDue) {
		t.Fatalf("due_datetime = %v, want %v", nextDue, wantNextDue)
	}
	if !lastAdded.Equal(wantLastAdded) {
		t.Fatalf("last_added_at = %v, want %v", lastAdded, wantLastAdded)
	}

	// Idempotent when called again at the same time.
	if err := catchUpPeriodic(ctx, app, pool, id, now); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tasks.periodic_task_instances WHERE periodic_task_id = $1`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("expected 3 instances after idempotent catchUp, got %d", count)
	}

	// Updating due_datetime into the past catches up the new missed intervals.
	if _, err := savePeriodic(ctx, pool, id, periodicWrite{
		Title:        "Hourly check",
		AssignedToID: 1,
		StatusID:     todo.ID,
		Due:          now.Add(-90 * time.Minute), // 10:30, 11:30 -> 2 more
		Frequency:    int64(time.Hour),
		LastAdded:    lastAdded,
	}); err != nil {
		t.Fatal(err)
	}
	if err := catchUpPeriodic(ctx, app, pool, id, now); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tasks.periodic_task_instances WHERE periodic_task_id = $1`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 5 {
		t.Fatalf("expected 5 total instances after update catchUp, got %d", count)
	}
}
