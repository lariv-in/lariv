package lib

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func setupCRMTestDB(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	dsn := os.Getenv("CRM_TEST_DSN")
	if dsn == "" {
		t.Skip("CRM_TEST_DSN not set; skipping Postgres integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS crm CASCADE`,
		`DROP SCHEMA IF EXISTS customer CASCADE`,
		`DROP SCHEMA IF EXISTS contacts CASCADE`,
		`DROP SCHEMA IF EXISTS companies CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO users.users (id, name) VALUES (1, 'Ada Lovelace')`,
		`CREATE SCHEMA companies`,
		`CREATE TABLE companies.companies (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO companies.companies (id, name) VALUES (1, 'Acme Corp')`,
		`CREATE SCHEMA contacts`,
		`CREATE TABLE contacts.contacts (id bigserial PRIMARY KEY, company_id bigint, name text NOT NULL, email text)`,
		`CREATE SCHEMA transacting_party`,
		`CREATE TABLE transacting_party.transacting_parties (id bigserial PRIMARY KEY, is_individual boolean NOT NULL DEFAULT false, company_id bigint, individual_id bigint)`,
		`INSERT INTO transacting_party.transacting_parties (id, is_individual, company_id) VALUES (1, false, 1)`,
		`CREATE SCHEMA crm`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			pool.Close()
			t.Fatalf("setup stmt %q: %v", stmt, err)
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("Begin: %v", err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO crm`); err != nil {
		_ = tx.Rollback(ctx)
		pool.Close()
		t.Fatalf("SET search_path: %v", err)
	}
	if err := createCRMUp(ctx, tx); err != nil {
		_ = tx.Rollback(ctx)
		pool.Close()
		t.Fatalf("createCRMUp: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		pool.Close()
		t.Fatalf("Commit: %v", err)
	}

	return pool, func() { pool.Close() }
}

func TestCRMPostgresLifecycle(t *testing.T) {
	pool, cleanup := setupCRMTestDB(t)
	defer cleanup()

	ctx := context.Background()
	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")

	tag, err := createLeadTag(ctx, pool, "Enterprise", "#3b82f6")
	if err != nil {
		t.Fatalf("createLeadTag: %v", err)
	}

	src := LeadSourceReferral
	notes := "Interested in annual plan"
	leadID, err := createLead(ctx, pool, LeadWrite{
		TransactingPartyID: 1,
		Source:             &src,
		Notes:              &notes,
		TagIDs:             []int64{tag.ID},
	})
	if err != nil {
		t.Fatalf("createLead: %v", err)
	}

	rec, err := getLeadRecord(app, ctx, pool, leadID)
	if err != nil || rec.Status != LeadStatusActive || len(rec.TagIDs) != 1 {
		t.Fatalf("getLeadRecord = (%+v, %v)", rec, err)
	}

	if _, err := createLeadUpdate(ctx, pool, LeadUpdateWrite{
		LeadID:      leadID,
		CreatedByID: 1,
		Datetime:    time.Now().UTC(),
		Description: "Had intro call",
	}); err != nil {
		t.Fatalf("createLeadUpdate: %v", err)
	}

	if _, err := convertLead(ctx, pool, leadID); err != nil {
		t.Fatalf("convertLead: %v", err)
	}
	if err := deleteLead(ctx, pool, leadID); err == nil {
		t.Fatal("expected deleteLead to fail for converted lead")
	}

	reason := "Budget freeze"
	if _, err := failLead(ctx, pool, leadID, &reason); err != nil {
		t.Fatalf("failLead from converted: %v", err)
	}
	if err := reactivateLead(ctx, pool, leadID); err != nil {
		t.Fatalf("reactivateLead: %v", err)
	}
	rec, err = getLeadRecord(app, ctx, pool, leadID)
	if err != nil || rec.Status != LeadStatusActive {
		t.Fatalf("expected active lead after reactivate, got %+v (%v)", rec, err)
	}

	timelines, err := listLeadTimelines(ctx, pool, leadID)
	if err != nil || len(timelines) < 4 {
		t.Fatalf("expected >=4 timeline entries, got %d (%v)", len(timelines), err)
	}
}
