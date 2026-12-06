package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add("tasks", migration.Migration{
		Name:    "create_tasks",
		Version: 1,
		Up:      createTasksUp,
		Down:    createTasksDown,
	})
	registry.Add("tasks", migration.Migration{
		Name:    "add_periodic_task_instances",
		Version: 2,
		Up:      addPeriodicTaskInstancesUp,
		Down:    addPeriodicTaskInstancesDown,
	})
	registry.Add("tasks", migration.Migration{
		Name:    "add_task_updates",
		Version: 3,
		Up:      addTaskUpdatesUp,
		Down:    addTaskUpdatesDown,
	})
	registry.Add("tasks", migration.Migration{
		Name:    "add_task_attachments",
		Version: 4,
		Up:      addTaskAttachmentsUp,
		Down:    addTaskAttachmentsDown,
	})
	return nil
}

func createTasksUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS ltree WITH SCHEMA public`,
		`CREATE TABLE task_statuses (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL,
			color integer NOT NULL
		)`,
		`CREATE UNIQUE INDEX uix_task_statuses_name ON task_statuses (name)`,
		`CREATE TABLE tasks (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			title text NOT NULL,
			description text NOT NULL DEFAULT '',
			assigned_to_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			status_id bigint NOT NULL REFERENCES task_statuses(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			priority integer NOT NULL DEFAULT 0,
			due_datetime timestamptz NOT NULL,
			path public.ltree NOT NULL
		)`,
		`CREATE UNIQUE INDEX uix_tasks_path ON tasks (path)`,
		`CREATE INDEX idx_tasks_path ON tasks USING GIST (path public.gist_ltree_ops)`,
		`CREATE INDEX idx_tasks_assigned_to_id ON tasks (assigned_to_id)`,
		`CREATE INDEX idx_tasks_status_id ON tasks (status_id)`,
		`CREATE TABLE task_logs (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			task_id bigint NOT NULL REFERENCES tasks(id) ON DELETE CASCADE ON UPDATE CASCADE,
			description text NOT NULL,
			datetime timestamptz NOT NULL
		)`,
		`CREATE INDEX idx_task_logs_task_id ON task_logs (task_id)`,
		`CREATE TABLE periodic_tasks (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			title text NOT NULL,
			description text NOT NULL DEFAULT '',
			assigned_to_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			status_id bigint NOT NULL REFERENCES task_statuses(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			parent_id bigint REFERENCES tasks(id) ON DELETE SET NULL ON UPDATE CASCADE,
			priority integer NOT NULL DEFAULT 0,
			due_datetime timestamptz NOT NULL,
			frequency bigint NOT NULL,
			last_added_at timestamptz NOT NULL
		)`,
		`CREATE INDEX idx_periodic_tasks_assigned_to_id ON periodic_tasks (assigned_to_id)`,
		`CREATE INDEX idx_periodic_tasks_parent_id ON periodic_tasks (parent_id)`,
		`CREATE TABLE task_push_subscriptions (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			endpoint text NOT NULL,
			p256dh text NOT NULL,
			auth text NOT NULL
		)`,
		`CREATE UNIQUE INDEX uix_task_push_subscriptions_endpoint ON task_push_subscriptions (endpoint)`,
		`CREATE INDEX idx_task_push_subscriptions_user_id ON task_push_subscriptions (user_id)`,
		`CREATE TABLE task_vapid_keys (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			singleton integer NOT NULL,
			public_key text NOT NULL,
			private_key text NOT NULL,
			subject text NOT NULL
		)`,
		`CREATE UNIQUE INDEX uix_task_vapid_keys_singleton ON task_vapid_keys (singleton)`,
		`INSERT INTO task_statuses (created_at, updated_at, name, color) VALUES
			(now(), now(), 'To Do', 6514417),
			(now(), now(), 'In Progress', 16096779),
			(now(), now(), 'Done', 2278750)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createTasksDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS task_vapid_keys`,
		`DROP TABLE IF EXISTS task_push_subscriptions`,
		`DROP TABLE IF EXISTS periodic_tasks`,
		`DROP TABLE IF EXISTS task_logs`,
		`DROP TABLE IF EXISTS tasks`,
		`DROP TABLE IF EXISTS task_statuses`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addPeriodicTaskInstancesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE periodic_task_instances (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			periodic_task_id bigint NOT NULL REFERENCES periodic_tasks(id) ON DELETE CASCADE ON UPDATE CASCADE,
			title text NOT NULL,
			description text NOT NULL DEFAULT '',
			assigned_to_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			status_id bigint NOT NULL REFERENCES task_statuses(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			parent_id bigint REFERENCES tasks(id) ON DELETE SET NULL ON UPDATE CASCADE,
			priority integer NOT NULL DEFAULT 0,
			due_datetime timestamptz NOT NULL
		)`,
		`CREATE INDEX idx_periodic_task_instances_periodic_task_id ON periodic_task_instances (periodic_task_id)`,
		`CREATE INDEX idx_periodic_task_instances_assigned_to_id ON periodic_task_instances (assigned_to_id)`,
		`CREATE INDEX idx_periodic_task_instances_status_id ON periodic_task_instances (status_id)`,
		`CREATE INDEX idx_periodic_task_instances_parent_id ON periodic_task_instances (parent_id)`,
		`ALTER TABLE task_logs ALTER COLUMN task_id DROP NOT NULL`,
		`ALTER TABLE task_logs ADD COLUMN periodic_task_instance_id bigint REFERENCES periodic_task_instances(id) ON DELETE CASCADE ON UPDATE CASCADE`,
		`CREATE INDEX idx_task_logs_periodic_task_instance_id ON task_logs (periodic_task_instance_id)`,
		`ALTER TABLE task_logs ADD CONSTRAINT chk_task_logs_target CHECK (
			(task_id IS NOT NULL AND periodic_task_instance_id IS NULL) OR
			(task_id IS NULL AND periodic_task_instance_id IS NOT NULL)
		)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addPeriodicTaskInstancesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE task_logs DROP CONSTRAINT IF EXISTS chk_task_logs_target`,
		`DROP INDEX IF EXISTS idx_task_logs_periodic_task_instance_id`,
		`ALTER TABLE task_logs DROP COLUMN IF EXISTS periodic_task_instance_id`,
		`DELETE FROM task_logs WHERE task_id IS NULL`,
		`ALTER TABLE task_logs ALTER COLUMN task_id SET NOT NULL`,
		`DROP TABLE IF EXISTS periodic_task_instances`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addTaskUpdatesUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`ALTER TABLE tasks ADD COLUMN created_by_id bigint REFERENCES users.users(id) ON DELETE SET NULL ON UPDATE CASCADE`,
		`CREATE INDEX idx_tasks_created_by_id ON tasks (created_by_id)`,
		`CREATE TABLE task_updates (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			task_id bigint NOT NULL REFERENCES tasks(id) ON DELETE CASCADE ON UPDATE CASCADE,
			created_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			datetime timestamptz NOT NULL,
			description text NOT NULL
		)`,
		`CREATE INDEX idx_tasks_task_updates_task_id ON task_updates (task_id)`,
		`CREATE INDEX idx_tasks_task_updates_created_by_id ON task_updates (created_by_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addTaskUpdatesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS task_updates`,
		`DROP INDEX IF EXISTS idx_tasks_created_by_id`,
		`ALTER TABLE tasks DROP COLUMN IF EXISTS created_by_id`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addTaskAttachmentsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE task_attachments (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			task_id bigint NOT NULL REFERENCES tasks(id) ON DELETE CASCADE ON UPDATE CASCADE,
			v_node_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON DELETE CASCADE ON UPDATE CASCADE
		)`,
		`CREATE UNIQUE INDEX uix_task_attachments_task_vnode ON task_attachments (task_id, v_node_id)`,
		`CREATE INDEX idx_task_attachments_v_node_id ON task_attachments (v_node_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func addTaskAttachmentsDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS task_attachments`)
	return err
}
