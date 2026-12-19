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
    tid smallint;
    kind text;
    detail jsonb;
    new_j jsonb;
    old_j jsonb;
    pk_name text;
BEGIN
    IF (TG_TABLE_SCHEMA = 'logging' AND TG_TABLE_NAME IN ('logs', 'log_tables', 'logs_new'))
       OR TG_NARGS < 1
       OR current_setting('app.audit_disabled', true) = 'true' THEN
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
    IF TG_NARGS >= 2 THEN
        tid := TG_ARGV[1]::smallint;
    ELSE
        SELECT id INTO tid
        FROM logging.log_tables
        WHERE schema_name = TG_TABLE_SCHEMA AND table_name = TG_TABLE_NAME;
    END IF;

    IF TG_OP = 'INSERT' THEN
        kind := 'Create';
        new_j := to_jsonb(NEW);
        rid := (new_j ->> pk_name)::bigint;
        detail := new_j;
    ELSIF TG_OP = 'UPDATE' THEN
        IF OLD IS NOT DISTINCT FROM NEW THEN
            RETURN NEW;
        END IF;
        kind := 'Update';
        new_j := to_jsonb(NEW);
        old_j := to_jsonb(OLD);
        rid := (new_j ->> pk_name)::bigint;
        SELECT jsonb_object_agg(n.key, jsonb_build_object('from', old_j -> n.key, 'to', n.value))
        INTO detail
        FROM jsonb_each(new_j) AS n(key, value)
        WHERE (old_j -> n.key) IS DISTINCT FROM n.value;
        IF detail IS NULL OR detail = '{}'::jsonb THEN
            RETURN NEW;
        END IF;
    ELSE
        kind := 'Delete';
        old_j := to_jsonb(OLD);
        rid := (old_j ->> pk_name)::bigint;
        detail := old_j;
    END IF;

    INSERT INTO logging.logs (created_at, table_id, row_id, log_kind, user_id, company_id, description)
    VALUES (now(), tid, rid, kind::logging.log_kind, uid, cid, detail);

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
    tbl_id smallint;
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
          AND NOT (n.nspname = 'logging' AND c.relname IN ('logs', 'log_tables', 'logs_new'))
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

        INSERT INTO logging.log_tables (schema_name, table_name)
        VALUES (rec.schema_name, rec.table_name)
        ON CONFLICT (schema_name, table_name) DO NOTHING;

        SELECT id INTO tbl_id
        FROM logging.log_tables
        WHERE schema_name = rec.schema_name AND table_name = rec.table_name;

        EXECUTE format('DROP TRIGGER IF EXISTS logging_audit ON %I.%I', rec.schema_name, rec.table_name);
        EXECUTE format(
            'CREATE TRIGGER logging_audit AFTER INSERT OR UPDATE OR DELETE ON %I.%I FOR EACH ROW EXECUTE FUNCTION logging.logging_audit_row(%L, %L)',
            rec.schema_name,
            rec.table_name,
            pk_name,
            tbl_id::text
        );
    END LOOP;
END
$fn$`

// installMigration registers schema migrations create_logs (v1) and compact_logs (v2)
// under plugin key "logging" and attaches AfterMigrate as a post-migration hook.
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
	registry.Add("logging", migration.Migration{
		Name:    "compact_logs",
		Version: 2,
		Up:      compactLogsUp,
		Down:    nil,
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

// compactLogsUp is a one-way migration (Down is nil) that normalizes table names into
// logging.log_tables, converts log_kind to an enum, compacts v1 {"before","after"}
// updates into {"field":{"from","to"}} diffs, drops empty no-op updates, and swaps
// v1 GIN/trigram indexes for (table_id, row_id) and BRIN(created_at).
func compactLogsUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS log_tables (
			id smallserial PRIMARY KEY,
			schema_name text NOT NULL,
			table_name text NOT NULL,
			UNIQUE (schema_name, table_name)
		)`,
		`INSERT INTO log_tables (schema_name, table_name)
		SELECT DISTINCT schema_name, table_name
		FROM logs
		ORDER BY 1, 2
		ON CONFLICT (schema_name, table_name) DO NOTHING`,
		`DO $$
		BEGIN
			CREATE TYPE logging.log_kind AS ENUM ('Create', 'Update', 'Delete');
		EXCEPTION
			WHEN duplicate_object THEN NULL;
		END $$`,
		`CREATE TABLE logs_new (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			table_id smallint NOT NULL REFERENCES log_tables(id),
			row_id bigint NOT NULL,
			log_kind logging.log_kind NOT NULL,
			user_id bigint,
			company_id bigint,
			description jsonb NOT NULL
		)`,
		`INSERT INTO logs_new (id, created_at, table_id, row_id, log_kind, user_id, company_id, description)
		SELECT
			l.id,
			l.created_at,
			t.id,
			l.row_id,
			l.log_kind::logging.log_kind,
			l.user_id,
			l.company_id,
			c.compact_desc
		FROM logs l
		JOIN log_tables t ON t.schema_name = l.schema_name AND t.table_name = l.table_name
		CROSS JOIN LATERAL (
			SELECT CASE
				WHEN l.log_kind = 'Update'
				 AND l.description ? 'before'
				 AND l.description ? 'after'
				 AND jsonb_typeof(l.description -> 'before') = 'object'
				 AND jsonb_typeof(l.description -> 'after') = 'object'
				THEN (
					SELECT jsonb_object_agg(
						k,
						jsonb_build_object(
							'from', (l.description -> 'before') -> k,
							'to', (l.description -> 'after') -> k
						)
					)
					FROM (
						SELECT key AS k FROM jsonb_object_keys(l.description -> 'before') AS key
						UNION
						SELECT key AS k FROM jsonb_object_keys(l.description -> 'after') AS key
					) keys
					WHERE ((l.description -> 'before') -> k) IS DISTINCT FROM ((l.description -> 'after') -> k)
				)
				ELSE l.description
			END AS compact_desc
		) c
		WHERE c.compact_desc IS NOT NULL
		  AND (l.log_kind <> 'Update' OR c.compact_desc <> '{}'::jsonb)`,
		`DROP TABLE logs`,
		`ALTER TABLE logs_new RENAME TO logs`,
		`ALTER SEQUENCE logs_new_id_seq RENAME TO logs_id_seq`,
		`ALTER INDEX logs_new_pkey RENAME TO logs_pkey`,
		`SELECT setval(
			pg_get_serial_sequence('logging.logs', 'id'),
			COALESCE((SELECT max(id) FROM logging.logs), 1),
			EXISTS (SELECT 1 FROM logging.logs)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_table_row_id ON logs (table_id, row_id)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_created_at ON logs USING brin (created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_user_id ON logs (user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_company_id ON logs (company_id)`,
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
		`DROP TABLE IF EXISTS logging.log_tables`,
		`DROP TYPE IF EXISTS logging.log_kind CASCADE`,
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
