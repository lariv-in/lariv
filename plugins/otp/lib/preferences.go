package lib

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Preferences is the singleton row of otp.otp_preferences: SMS (MSG91) and SMTP settings.
type Preferences struct {
	ID int64
	// SMSOTPTemplateID overrides OTPTemplateID when non-empty.
	SMSOTPTemplateID string
	// OTPTemplateID is the fallback MSG91 template ID when SMSOTPTemplateID is empty.
	OTPTemplateID   string
	MSG91AuthKey    string
	// SMSOTPFieldName is the MSG91 recipient key carrying the OTP code (defaults to "otp").
	SMSOTPFieldName string
	// SMSOTPExtraFields is an optional JSON object merged into each MSG91 recipient map.
	SMSOTPExtraFields string
	// EmailOTPTemplateString replaces "$otp" with the generated 6-digit code.
	EmailOTPTemplateString string
	SMTPHost               string
	// SMTPPort defaults to 25 when empty or non-positive.
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
}

const (
	prefsTable   = `"otp"."otp_preferences"`
	prefsColumns = `id, sms_otp_template_id, otp_template_id, msg91_auth_key, sms_otp_field_name,
		sms_otp_extra_fields, email_otp_template_string, smtp_host, smtp_port, smtp_username,
		smtp_password, smtp_from`
)

func scanPreferences(row pgx.Row) (Preferences, error) {
	var p Preferences
	err := row.Scan(
		&p.ID,
		&p.SMSOTPTemplateID,
		&p.OTPTemplateID,
		&p.MSG91AuthKey,
		&p.SMSOTPFieldName,
		&p.SMSOTPExtraFields,
		&p.EmailOTPTemplateString,
		&p.SMTPHost,
		&p.SMTPPort,
		&p.SMTPUsername,
		&p.SMTPPassword,
		&p.SMTPFrom,
	)
	return p, err
}

// loadPreferences returns the singleton row, creating it with empty settings when missing.
func loadPreferences(ctx context.Context, pool *pgxpool.Pool) (Preferences, error) {
	row := pool.QueryRow(ctx, "SELECT "+prefsColumns+" FROM "+prefsTable+" ORDER BY id LIMIT 1")
	prefs, err := scanPreferences(row)
	if err == nil {
		return prefs, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Preferences{}, err
	}
	row = pool.QueryRow(ctx, "INSERT INTO "+prefsTable+" (created_at, updated_at) VALUES (now(), now()) RETURNING "+prefsColumns)
	return scanPreferences(row)
}

// savePreferences writes the editable fields onto the singleton row.
func savePreferences(ctx context.Context, pool *pgxpool.Pool, prefs Preferences) error {
	current, err := loadPreferences(ctx, pool)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE `+prefsTable+` SET
		sms_otp_template_id = $1,
		otp_template_id = $2,
		msg91_auth_key = $3,
		sms_otp_field_name = $4,
		sms_otp_extra_fields = $5,
		email_otp_template_string = $6,
		smtp_host = $7,
		smtp_port = $8,
		smtp_username = $9,
		smtp_password = $10,
		smtp_from = $11,
		updated_at = now()
		WHERE id = $12`,
		prefs.SMSOTPTemplateID,
		prefs.OTPTemplateID,
		prefs.MSG91AuthKey,
		prefs.SMSOTPFieldName,
		prefs.SMSOTPExtraFields,
		prefs.EmailOTPTemplateString,
		prefs.SMTPHost,
		prefs.SMTPPort,
		prefs.SMTPUsername,
		prefs.SMTPPassword,
		prefs.SMTPFrom,
		current.ID,
	)
	return err
}

// extraFields parses sms_otp_extra_fields as a JSON object. Invalid JSON yields no fields.
func extraFields(prefs Preferences) map[string]any {
	fields := map[string]any{}
	if prefs.SMSOTPExtraFields == "" {
		return fields
	}
	if err := json.Unmarshal([]byte(prefs.SMSOTPExtraFields), &fields); err != nil {
		log.Printf("otp: failed to parse SMS OTP extra fields JSON: %v", err)
		return map[string]any{}
	}
	return fields
}
