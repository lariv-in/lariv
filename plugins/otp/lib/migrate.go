package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

// installMigration registers the otp schema migrations. The migration runner uses the
// plugin key as the schema name, so these tables land in the otp schema.
func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add("otp", migration.Migration{
		Name:    "create_otp_preferences",
		Version: 1,
		Up:      createOTPPreferencesUp,
		Down:    createOTPPreferencesDown,
	})
	return nil
}

// createOTPPreferencesUp creates the singleton settings table. The search_path during Up
// is the otp schema, so the table name is unqualified.
func createOTPPreferencesUp(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS otp_preferences (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		sms_otp_template_id text NOT NULL DEFAULT '',
		otp_template_id text NOT NULL DEFAULT '',
		msg91_auth_key text NOT NULL DEFAULT '',
		sms_otp_field_name text NOT NULL DEFAULT '',
		sms_otp_extra_fields text NOT NULL DEFAULT '',
		email_otp_template_string text NOT NULL DEFAULT '',
		smtp_host text NOT NULL DEFAULT '',
		smtp_port text NOT NULL DEFAULT '',
		smtp_username text NOT NULL DEFAULT '',
		smtp_password text NOT NULL DEFAULT '',
		smtp_from text NOT NULL DEFAULT ''
	)`)
	return err
}

func createOTPPreferencesDown(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS otp_preferences`)
	return err
}
