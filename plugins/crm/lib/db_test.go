package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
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
		`DROP SCHEMA IF EXISTS transacting_party CASCADE`,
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

func TestCRMSelectedTagsTable(t *testing.T) {
	pool, cleanup := setupCRMTestDB(t)
	defer cleanup()

	ctx := context.Background()
	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")

	// 13 tags overflow the smallest page size (12), so the selection spans two pages.
	var ids []int64
	for i := 1; i <= 13; i++ {
		tag, err := createLeadTag(ctx, pool, "Tag "+strconv.Itoa(100+i), "#3b82f6")
		if err != nil {
			t.Fatalf("createLeadTag: %v", err)
		}
		ids = append(ids, tag.ID)
	}
	other, err := createLeadTag(ctx, pool, "Not selected", "#ef4444")
	if err != nil {
		t.Fatalf("createLeadTag: %v", err)
	}

	page2, total, err := listLeadTagsByIDs(ctx, pool, ids, "name", 2, 12)
	if err != nil {
		t.Fatalf("listLeadTagsByIDs: %v", err)
	}
	if total != 13 || len(page2) != 1 || page2[0].Name != "Tag 113" {
		t.Fatalf("page 2 = %+v (total %d), want the last tag", page2, total)
	}
	last, _, err := listLeadTagsByIDs(ctx, pool, ids, "-name", 9, 12)
	if err != nil {
		t.Fatalf("listLeadTagsByIDs past the end: %v", err)
	}
	if len(last) != 1 || last[0].Name != "Tag 101" {
		t.Fatalf("a page past the end = %+v, want the last page of the descending sort", last)
	}
	if none, n, err := listLeadTagsByIDs(ctx, pool, nil, "", 1, 12); err != nil || n != 0 || none != nil {
		t.Fatalf("no ids = %v, %d, %v", none, n, err)
	}

	form := url.Values{"sort": {"-name"}, "page": {"1"}}
	for _, id := range ids {
		form.Add("ids", itoa64(id))
	}
	req := httptest.NewRequest("QUERY", "/partials/dashboard/crm/lead-tags/selected", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	routeHandler(t, app, nameLeadTagsSelectedQry).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<lariv-table managed ",
		`data-m2m-remove value="` + itoa64(ids[12]) + `"`,
		"subtitle=\"13 selected\"",
		`<lariv-table-pagination slot="pagination">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("response is missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, `value="`+itoa64(other.ID)+`"`) {
		t.Errorf("response lists a tag that was not selected:\n%s", body)
	}
	if strings.Index(body, "Tag 113") > strings.Index(body, "Tag 112") {
		t.Errorf("descending name sort is not applied:\n%s", body)
	}
}
