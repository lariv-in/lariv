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
	registry.Add("crm", migration.Migration{
		Name:    "create_crm",
		Version: 1,
		Up:      createCRMUp,
		Down:    createCRMDown,
	})
	return nil
}

func createCRMUp(ctx context.Context, tx pgx.Tx) error {
	// pgx Exec uses the extended protocol and rejects multiple statements in one call.
	// search_path during Up is only the crm schema, so transacting_party.* and users.* are qualified.
	statements := []string{
		`CREATE TABLE leads (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			source varchar(32),
			notes text,
			assigned_to_id bigint REFERENCES users.users(id) ON DELETE SET NULL ON UPDATE CASCADE,
			order_expected_date date
		)`,
		`CREATE INDEX idx_crm_leads_transacting_party_id ON leads (transacting_party_id)`,
		`CREATE INDEX idx_crm_leads_assigned_to_id ON leads (assigned_to_id)`,
		`CREATE TABLE converted_leads (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			lead_id bigint NOT NULL UNIQUE REFERENCES leads(id) ON DELETE CASCADE ON UPDATE CASCADE,
			converted_at timestamptz NOT NULL,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON DELETE RESTRICT ON UPDATE CASCADE
		)`,
		`CREATE INDEX idx_crm_converted_leads_transacting_party_id ON converted_leads (transacting_party_id)`,
		`CREATE TABLE failed_leads (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			lead_id bigint NOT NULL UNIQUE REFERENCES leads(id) ON DELETE CASCADE ON UPDATE CASCADE,
			failed_at timestamptz NOT NULL,
			reason text,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON DELETE RESTRICT ON UPDATE CASCADE
		)`,
		`CREATE INDEX idx_crm_failed_leads_transacting_party_id ON failed_leads (transacting_party_id)`,
		`CREATE TABLE lead_tags (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL UNIQUE,
			color text NOT NULL DEFAULT '#6366f1'
		)`,
		`CREATE TABLE lead_tag_links (
			lead_id bigint NOT NULL REFERENCES leads(id) ON DELETE CASCADE ON UPDATE CASCADE,
			lead_tag_id bigint NOT NULL REFERENCES lead_tags(id) ON DELETE CASCADE ON UPDATE CASCADE,
			PRIMARY KEY (lead_id, lead_tag_id)
		)`,
		`CREATE INDEX idx_crm_lead_tag_links_tag_id ON lead_tag_links (lead_tag_id)`,
		`CREATE TABLE lead_updates (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			lead_id bigint NOT NULL REFERENCES leads(id) ON DELETE CASCADE ON UPDATE CASCADE,
			created_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			datetime timestamptz NOT NULL,
			description text NOT NULL
		)`,
		`CREATE INDEX idx_crm_lead_updates_lead_id ON lead_updates (lead_id)`,
		`CREATE INDEX idx_crm_lead_updates_created_by_id ON lead_updates (created_by_id)`,
		`CREATE TABLE lead_timelines (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL,
			content text NOT NULL,
			lead_id bigint NOT NULL REFERENCES leads(id) ON DELETE CASCADE ON UPDATE CASCADE
		)`,
		`CREATE INDEX idx_crm_lead_timelines_lead_id ON lead_timelines (lead_id)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createCRMDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS lead_timelines CASCADE`,
		`DROP TABLE IF EXISTS lead_updates CASCADE`,
		`DROP TABLE IF EXISTS lead_tag_links CASCADE`,
		`DROP TABLE IF EXISTS lead_tags CASCADE`,
		`DROP TABLE IF EXISTS failed_leads CASCADE`,
		`DROP TABLE IF EXISTS converted_leads CASCADE`,
		`DROP TABLE IF EXISTS leads CASCADE`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
