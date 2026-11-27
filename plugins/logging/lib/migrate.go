package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

const auditRowFunctionSQL = `CREATE OR REPLACE FUNCTION logging.logging_audit_row() RETURNS trigger
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = logging, pg_temp
AS $fn$
DECLARE
    uid bigint;
    cid bigint;
    rid bigint;
    kind text;
    detail jsonb;
    new_j jsonb;
    old_j jsonb;
    pk_name text;
BEGIN
    IF (TG_TABLE_SCHEMA = 'logging' AND TG_TABLE_NAME = 'logs') OR TG_NARGS < 1 THEN
        IF TG_OP = 'DELETE' THEN
            RETURN OLD;
        END IF;
        RETURN NEW;
    END IF;

    BEGIN
        uid := NULLIF(current_setting('app.user_id', true), '')::bigint;
    EXCEPTION
        WHEN OTHERS THEN
            uid := NULL;
    END;

    BEGIN
        cid := NULLIF(current_setting('app.company_id', true), '')::bigint;
    EXCEPTION
        WHEN OTHERS THEN
            cid := NULL;
    END;

    pk_name := TG_ARGV[0];
    IF TG_OP = 'INSERT' THEN
        kind := 'Create';
        new_j := to_jsonb(NEW);
        rid := (new_j ->> pk_name)::bigint;
        detail := new_j;
    ELSIF TG_OP = 'UPDATE' THEN
        kind := 'Update';
        new_j := to_jsonb(NEW);
        old_j := to_jsonb(OLD);
        rid := (new_j ->> pk_name)::bigint;
        detail := jsonb_build_object('before', old_j, 'after', new_j);
    ELSE
        kind := 'Delete';
        old_j := to_jsonb(OLD);
        rid := (old_j ->> pk_name)::bigint;
        detail := old_j;
    END IF;

    INSERT INTO logging.logs (created_at, schema_name, table_name, row_id, log_kind, user_id, company_id, description)
    VALUES (now(), TG_TABLE_SCHEMA, TG_TABLE_NAME, rid, kind, uid, cid, detail);

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$fn$`

const installTriggersFunctionSQL = `CREATE OR REPLACE FUNCTION logging.logging_install_triggers()
RETURNS void
LANGUAGE plpgsql
AS $fn$
DECLARE
    rec record;
    pk_count int;
    pk_names text[];
    pk_types text[];
    pk_name text;
BEGIN
    FOR rec IN
        SELECT n.nspname AS schema_name, c.relname AS table_name, c.oid AS table_oid
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast')
          AND n.nspname NOT LIKE 'pg_temp_%'
          AND n.nspname NOT LIKE 'pg_toast_temp_%'
          AND c.relkind = 'r'
          AND c.relname <> 'schema_migrations'
          AND NOT (n.nspname = 'logging' AND c.relname = 'logs')
        ORDER BY n.nspname, c.relname
    LOOP
        SELECT count(*),
               array_agg(a.attname ORDER BY a.attnum),
               array_agg(format_type(a.atttypid, a.atttypmod) ORDER BY a.attnum)
        INTO pk_count, pk_names, pk_types
        FROM pg_index i
        JOIN pg_attribute a
          ON a.attrelid = i.indrelid
         AND a.attnum = ANY (i.indkey)
        WHERE i.indrelid = rec.table_oid
          AND i.indisprimary;

        IF pk_count IS DISTINCT FROM 1 OR pk_types[1] IS DISTINCT FROM 'bigint' THEN
            CONTINUE;
        END IF;
        pk_name := pk_names[1];
        EXECUTE format('DROP TRIGGER IF EXISTS logging_audit ON %I.%I', rec.schema_name, rec.table_name);
        EXECUTE format(
            'CREATE TRIGGER logging_audit AFTER INSERT OR UPDATE OR DELETE ON %I.%I FOR EACH ROW EXECUTE FUNCTION logging.logging_audit_row(%L)',
            rec.schema_name,
            rec.table_name,
            pk_name
        );
    END LOOP;
END
$fn$`

func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add("logging", migration.Migration{
		Name:    "create_logs",
		Version: 1,
		Up:      createLogsUp,
		Down:    createLogsDown,
	})
	return migration.AddAfter(app, "logging", AfterMigrate)
}

func createLogsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE IF NOT EXISTS logs (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			schema_name text NOT NULL,
			table_name text NOT NULL,
			row_id bigint NOT NULL,
			log_kind varchar(16) NOT NULL,
			user_id bigint,
			company_id bigint,
			description jsonb NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_schema_table_row_id ON logs (schema_name, table_name, row_id)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_created_at ON logs (created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_user_id ON logs (user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_company_id ON logs (company_id)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_schema_name_trgm ON logs USING gin (schema_name public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_table_name_trgm ON logs USING gin (table_name public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_description_gin ON logs USING gin (description)`,
		auditRowFunctionSQL,
		installTriggersFunctionSQL,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createLogsDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP FUNCTION IF EXISTS logging.logging_install_triggers() CASCADE`,
		`DROP FUNCTION IF EXISTS logging.logging_audit_row() CASCADE`,
		`DROP TABLE IF EXISTS logging.logs`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// AfterMigrate replaces the audit trigger functions and attaches the trigger to
// every eligible table across all non-system schemas.
func AfterMigrate(ctx context.Context, pool *pgxpool.Pool) error {
	statements := []string{
		auditRowFunctionSQL,
		installTriggersFunctionSQL,
		`SELECT logging.logging_install_triggers()`,
	}
	for _, stmt := range statements {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
