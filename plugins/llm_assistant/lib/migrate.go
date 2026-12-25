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
	registry.Add("llm_assistant", migration.Migration{
		Name:    "create_llm_assistant",
		Version: 1,
		Up:      createLLMAssistantUp,
		Down:    createLLMAssistantDown,
	})
	registry.Add("llm_assistant", migration.Migration{
		Name:    "add_hitl_requests_html",
		Version: 2,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hitl_requests ADD COLUMN IF NOT EXISTS html text NOT NULL DEFAULT ''`)
			return err
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hitl_requests DROP COLUMN IF EXISTS html`)
			return err
		},
	})
	registry.Add("llm_assistant", migration.Migration{
		Name:    "add_preferences_smtp",
		Version: 3,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				ALTER TABLE preferences
					ADD COLUMN IF NOT EXISTS smtp_host text NOT NULL DEFAULT '',
					ADD COLUMN IF NOT EXISTS smtp_port text NOT NULL DEFAULT '',
					ADD COLUMN IF NOT EXISTS smtp_username text NOT NULL DEFAULT '',
					ADD COLUMN IF NOT EXISTS smtp_password text NOT NULL DEFAULT '',
					ADD COLUMN IF NOT EXISTS smtp_from text NOT NULL DEFAULT ''
			`)
			return err
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				ALTER TABLE preferences
					DROP COLUMN IF EXISTS smtp_host,
					DROP COLUMN IF EXISTS smtp_port,
					DROP COLUMN IF EXISTS smtp_username,
					DROP COLUMN IF EXISTS smtp_password,
					DROP COLUMN IF EXISTS smtp_from
			`)
			return err
		},
	})
	return nil
}

// createLLMAssistantUp creates the schema objects in the active search_path
// (configured by lariv.migration) and seeds the singleton preferences row (id = 1).
func createLLMAssistantUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE preferences (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			api_key text NOT NULL DEFAULT '',
			chat_model text NOT NULL DEFAULT '',
			cse_api_key text NOT NULL DEFAULT '',
			cse_cx text NOT NULL DEFAULT '',
			chat_attachments_parent_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
			compactor_model text NOT NULL DEFAULT '',
			compaction_threshold_percent integer NOT NULL DEFAULT 80,
			max_output_tokens integer NOT NULL DEFAULT 65536
		)`,
		`INSERT INTO preferences (id) VALUES (1) ON CONFLICT DO NOTHING`,
		`CREATE TABLE sessions (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			title text NOT NULL DEFAULT '',
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE,
			context_tokens integer NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX sessions_user_id_idx ON sessions (user_id)`,
		`CREATE INDEX sessions_title_trgm ON sessions USING gin (lower(title) public.gin_trgm_ops)`,
		`CREATE TABLE session_messages (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			session_id bigint NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			role text NOT NULL,
			interaction_id text
		)`,
		`CREATE INDEX session_messages_session_id_idx ON session_messages (session_id)`,
		`CREATE TABLE video_metadata (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			start_offset bigint NOT NULL DEFAULT 0,
			end_offset bigint NOT NULL DEFAULT 0,
			fps double precision
		)`,
		`CREATE TABLE session_message_parts (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			message_id bigint NOT NULL REFERENCES session_messages(id) ON DELETE CASCADE,
			part_order integer NOT NULL DEFAULT 0,
			kind text NOT NULL,
			thought boolean NOT NULL DEFAULT false,
			thought_signature bytea,
			video_metadata_id bigint REFERENCES video_metadata(id) ON DELETE SET NULL,
			part_metadata jsonb
		)`,
		`CREATE INDEX session_message_parts_message_order_idx ON session_message_parts (message_id, part_order)`,
		`CREATE TABLE session_message_texts (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			text text NOT NULL
		)`,
		`CREATE TABLE session_message_inline_data (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			mime_type text NOT NULL,
			data bytea NOT NULL,
			display_name text,
			vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL
		)`,
		`CREATE TABLE session_message_file_data (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			display_name text,
			file_uri text NOT NULL,
			mime_type text NOT NULL,
			vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL
		)`,
		`CREATE TABLE session_message_function_calls (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			function_call_id text,
			name text,
			args jsonb,
			will_continue boolean
		)`,
		`CREATE INDEX session_message_function_calls_fc_id_idx ON session_message_function_calls (function_call_id)`,
		`CREATE TABLE session_message_function_responses (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			will_continue boolean,
			scheduling text DEFAULT 'WHEN_IDLE',
			function_response_id text,
			name text NOT NULL,
			response jsonb
		)`,
		`CREATE TABLE session_message_function_response_parts (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			function_response_id bigint NOT NULL REFERENCES session_message_function_responses(id) ON DELETE CASCADE,
			kind text NOT NULL
		)`,
		`CREATE INDEX session_message_fr_parts_fr_id_idx ON session_message_function_response_parts (function_response_id)`,
		`CREATE TABLE session_message_function_response_blobs (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			function_response_part_id bigint NOT NULL UNIQUE REFERENCES session_message_function_response_parts(id) ON DELETE CASCADE,
			mime_type text NOT NULL,
			data bytea NOT NULL,
			display_name text
		)`,
		`CREATE TABLE session_message_function_response_file_data (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			function_response_part_id bigint NOT NULL UNIQUE REFERENCES session_message_function_response_parts(id) ON DELETE CASCADE,
			file_uri text NOT NULL,
			mime_type text NOT NULL,
			display_name text,
			vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL
		)`,
		`CREATE TABLE session_message_executable_codes (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			code text,
			language text,
			executable_code_id text
		)`,
		`CREATE INDEX session_message_executable_codes_id_idx ON session_message_executable_codes (executable_code_id)`,
		`CREATE TABLE session_message_code_execution_results (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			outcome text NOT NULL,
			output text,
			executable_code_id text
		)`,
		`CREATE TABLE session_message_tool_calls (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			tool_call_id text,
			tool_type text,
			args jsonb
		)`,
		`CREATE INDEX session_message_tool_calls_id_idx ON session_message_tool_calls (tool_call_id)`,
		`CREATE TABLE session_message_tool_responses (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			tool_call_id text,
			tool_type text,
			response jsonb
		)`,
		`CREATE INDEX session_message_tool_responses_id_idx ON session_message_tool_responses (tool_call_id)`,
		`CREATE TABLE session_message_media_resolutions (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			part_id bigint NOT NULL UNIQUE REFERENCES session_message_parts(id) ON DELETE CASCADE,
			level text NOT NULL,
			num_tokens integer
		)`,
		`CREATE TABLE skills (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			name text NOT NULL DEFAULT '',
			description text NOT NULL DEFAULT '',
			content text NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX skills_name_trgm ON skills USING gin (lower(name) public.gin_trgm_ops)`,
		`CREATE INDEX skills_description_trgm ON skills USING gin (lower(description) public.gin_trgm_ops)`,
		`CREATE TABLE skill_file_links (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			skill_id bigint NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
			vnode_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON DELETE CASCADE
		)`,
		`CREATE UNIQUE INDEX skill_file_links_unique ON skill_file_links (skill_id, vnode_id)`,
		`CREATE TABLE token_usage (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE,
			used_at timestamptz NOT NULL DEFAULT now(),
			model text NOT NULL DEFAULT '',
			tokens bigint NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX token_usage_user_used_at_idx ON token_usage (user_id, used_at)`,
		`CREATE TABLE session_compactions (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			session_id bigint NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			through_message_id bigint NOT NULL,
			summary text NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX session_compactions_session_id_idx ON session_compactions (session_id)`,
		`CREATE TABLE session_vnode_reads (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			session_id bigint NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			vnode_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON DELETE CASCADE,
			read_at timestamptz NOT NULL DEFAULT now(),
			vnode_updated_at timestamptz,
			content_sha256 bytea NOT NULL
		)`,
		`CREATE UNIQUE INDEX session_vnode_reads_unique ON session_vnode_reads (session_id, vnode_id)`,
		`CREATE TABLE gemini_file_cache (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			vnode_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON DELETE CASCADE,
			content_sha256 bytea NOT NULL,
			file_uri text NOT NULL,
			file_name text NOT NULL,
			mime_type text NOT NULL,
			display_name text NOT NULL DEFAULT '',
			expires_at timestamptz
		)`,
		`CREATE UNIQUE INDEX gemini_file_cache_unique ON gemini_file_cache (vnode_id, content_sha256)`,
		`CREATE TABLE hitl_requests (
			id text PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			session_id bigint NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE,
			binding_name text NOT NULL,
			args_json jsonb NOT NULL DEFAULT '{}'::jsonb,
			status text NOT NULL DEFAULT 'pending'
		)`,
		`CREATE INDEX hitl_requests_session_idx ON hitl_requests (session_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createLLMAssistantDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS hitl_requests`,
		`DROP TABLE IF EXISTS gemini_file_cache`,
		`DROP TABLE IF EXISTS session_vnode_reads`,
		`DROP TABLE IF EXISTS session_compactions`,
		`DROP TABLE IF EXISTS token_usage`,
		`DROP TABLE IF EXISTS skill_file_links`,
		`DROP TABLE IF EXISTS skills`,
		`DROP TABLE IF EXISTS session_message_media_resolutions`,
		`DROP TABLE IF EXISTS session_message_tool_responses`,
		`DROP TABLE IF EXISTS session_message_tool_calls`,
		`DROP TABLE IF EXISTS session_message_code_execution_results`,
		`DROP TABLE IF EXISTS session_message_executable_codes`,
		`DROP TABLE IF EXISTS session_message_function_response_file_data`,
		`DROP TABLE IF EXISTS session_message_function_response_blobs`,
		`DROP TABLE IF EXISTS session_message_function_response_parts`,
		`DROP TABLE IF EXISTS session_message_function_responses`,
		`DROP TABLE IF EXISTS session_message_function_calls`,
		`DROP TABLE IF EXISTS session_message_file_data`,
		`DROP TABLE IF EXISTS session_message_inline_data`,
		`DROP TABLE IF EXISTS session_message_texts`,
		`DROP TABLE IF EXISTS session_message_parts`,
		`DROP TABLE IF EXISTS video_metadata`,
		`DROP TABLE IF EXISTS session_messages`,
		`DROP TABLE IF EXISTS sessions`,
		`DROP TABLE IF EXISTS preferences`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
