package lib

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	logging "github.com/lariv-in/lariv/plugins/logging/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func setupHRTestDB(t *testing.T) (*core.App, *pgxpool.Pool, func()) {
	t.Helper()
	dsn := os.Getenv("HR_TEST_DSN")
	if dsn == "" {
		t.Skip("HR_TEST_DSN not set; skipping Postgres integration test")
	}
	ctx := context.Background()

	adminPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS hr CASCADE`,
		`DROP SCHEMA IF EXISTS logging CASCADE`,
		`DROP SCHEMA IF EXISTS filesystem CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (
			id bigserial PRIMARY KEY,
			name text NOT NULL,
			email text,
			mobile text,
			role text NOT NULL DEFAULT 'employee',
			timezone text NOT NULL DEFAULT 'Asia/Kolkata'
		)`,
		`INSERT INTO users.users (id, name, email, mobile, role) VALUES
			(1, 'Ada Lovelace', 'ada@example.com', '9999999991', 'admin'),
			(2, 'Grace Hopper', 'grace@example.com', '9999999992', 'employee')`,
		`CREATE SCHEMA filesystem`,
		`CREATE TABLE filesystem.filesystem_nodes (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA logging`,
		`CREATE SCHEMA hr`,
	} {
		if _, err := adminPool.Exec(ctx, stmt); err != nil {
			adminPool.Close()
			t.Fatalf("setup stmt %q: %v", stmt, err)
		}
	}
	adminPool.Close()

	app := newTestApp(t)
	if err := logging.Install(app); err != nil {
		t.Fatalf("logging.Install: %v", err)
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	hooks, err := pgdb.PrepareConnHooks(app)
	if err != nil {
		t.Fatalf("PrepareConnHooks: %v", err)
	}
	cfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		for _, hook := range hooks {
			ok, err := hook(ctx, conn)
			if !ok || err != nil {
				return ok, err
			}
		}
		return true, nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pgxpool.NewWithConfig: %v", err)
	}
	app.SetItem(pool, "db", "pg")

	reg, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || reg == nil {
		pool.Close()
		t.Fatal("migrations registry missing")
	}
	for _, pm := range *reg {
		for _, m := range pm.Migrations {
			tx, err := pool.Begin(ctx)
			if err != nil {
				pool.Close()
				t.Fatalf("begin %s: %v", pm.Plugin, err)
			}
			if _, err := tx.Exec(ctx, `SET LOCAL search_path TO `+pm.Plugin); err != nil {
				_ = tx.Rollback(ctx)
				pool.Close()
				t.Fatalf("search_path %s: %v", pm.Plugin, err)
			}
			if err := m.Up(ctx, tx); err != nil {
				_ = tx.Rollback(ctx)
				pool.Close()
				t.Fatalf("migrate %s.%s: %v", pm.Plugin, m.Name, err)
			}
			if err := tx.Commit(ctx); err != nil {
				pool.Close()
				t.Fatalf("commit %s: %v", pm.Plugin, err)
			}
		}
	}
	if err := logging.AfterMigrate(ctx, pool); err != nil {
		pool.Close()
		t.Fatalf("logging.AfterMigrate: %v", err)
	}

	return app, pool, func() { pool.Close() }
}

func TestHRPostgresPostGISAndAuditLifecycle(t *testing.T) {
	_, pool, cleanup := setupHRTestDB(t)
	defer cleanup()

	ctx := context.Background()

	// 1. Verify PostGIS extension is active.
	var postgisVer string
	if err := pool.QueryRow(ctx, `SELECT PostGIS_Version()`).Scan(&postgisVer); err != nil {
		t.Fatalf("PostGIS_Version(): %v", err)
	}
	if postgisVer == "" {
		t.Fatal("expected non-empty PostGIS version")
	}

	// 2. Verify logging_audit triggers are attached to HR tables.
	for _, tbl := range []string{"hr_employees", "hr_preferences", "hr_leave_applications", "hr_attendances"} {
		var count int
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FROM pg_trigger t
			JOIN pg_class c ON c.oid = t.tgrelid
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'hr' AND c.relname = $1 AND t.tgname = 'logging_audit'`, tbl).Scan(&count); err != nil {
			t.Fatalf("check logging_audit trigger on %s: %v", tbl, err)
		}
		if count != 1 {
			t.Fatalf("expected logging_audit trigger on hr.%s, got %d", tbl, count)
		}
	}

	// 3. Preferences + PostGIS point roundtrip + leave-calc preferences.
	lat, lon, rng := 12.9716, 77.5946, 500.0
	fmtStr := "EMP-{{.ID}}"
	if err := savePreferences(ctx, pool, Preferences{
		EmployeeIDFormat:      &fmtStr,
		AttendanceLatitude:    &lat,
		AttendanceLongitude:   &lon,
		AttendanceRangeMeters: &rng,
	}); err != nil {
		t.Fatalf("savePreferences: %v", err)
	}
	prefs, err := loadPreferences(ctx, pool)
	if err != nil {
		t.Fatalf("loadPreferences: %v", err)
	}
	if prefs.AttendanceLatitude == nil || prefs.AttendanceLongitude == nil || *prefs.AttendanceRangeMeters != 500.0 {
		t.Fatalf("unexpected preferences: %+v", prefs)
	}
	if err := SaveLeaveCalcPreferences(ctx, pool, LeaveCalcPreferencesInput{
		Timezone:                     "Asia/Kolkata",
		CasualLeaveAllocated:         "2",
		CasualScheduleKind:           ScheduleMonthly,
		CasualMonth:                  "1",
		CasualDay:                    DayLast,
		SickLeaveAllocated:           "1",
		SickScheduleKind:             ScheduleMonthly,
		SickMonth:                    "1",
		SickDay:                      DayLast,
		PrivilegeConsecutiveRequired: "10",
		PrivilegeLeaveAllocated:      "1",
	}); err != nil {
		t.Fatalf("SaveLeaveCalcPreferences: %v", err)
	}
	leavePrefs, err := LoadLeaveCalcPreferences(ctx, pool)
	if err != nil || leavePrefs[0].LeaveAllocated != 2 || leavePrefs[2].ConsecutiveRequired != 10 {
		t.Fatalf("LoadLeaveCalcPreferences = (%+v, %v)", leavePrefs, err)
	}

	// 4. Insert an employee (joined >24h ago) and test punchIn / punchOut within PostGIS geofence.
	var empID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO hr.hr_employees (created_at, updated_at, user_id, employee_code, name, mobile, email, verified, date_of_joining)
		VALUES ($1::timestamptz, now(), 2, 'EMP-2', 'Grace Hopper', '9999999992', 'grace@example.com', true, $1::date)
		RETURNING id`, time.Now().UTC().Add(-72*time.Hour)).Scan(&empID); err != nil {
		t.Fatalf("insert employee: %v", err)
	}

	// A configured allowance requires a location.
	if _, err := punchIn(ctx, pool, 2, nil); err == nil {
		t.Fatal("expected punchIn without a location to fail")
	}
	// Outside geofence should fail.
	if _, err := punchIn(ctx, pool, 2, &LocationPoint{Latitude: 28.6139, Longitude: 77.2090}); err == nil {
		t.Fatal("expected punchIn outside geofence to fail")
	}
	// Inside geofence should succeed.
	att, err := punchIn(ctx, pool, 2, &LocationPoint{Latitude: 12.9717, Longitude: 77.5947})
	if err != nil {
		t.Fatalf("punchIn inside geofence: %v", err)
	}
	attOut, err := punchOut(ctx, pool, 2, &LocationPoint{Latitude: 12.9717, Longitude: 77.5947})
	if err != nil || attOut.ID != att.ID || attOut.EndedAt == nil {
		t.Fatalf("punchOut = (%+v, %v)", attOut, err)
	}
	var startedLat, startedLon, endedLat, endedLon float64
	if err := pool.QueryRow(ctx, `
		SELECT public.ST_Y(started_position::public.geometry), public.ST_X(started_position::public.geometry),
			public.ST_Y(ended_position::public.geometry), public.ST_X(ended_position::public.geometry)
		FROM hr.hr_attendances WHERE id = $1`, att.ID).Scan(&startedLat, &startedLon, &endedLat, &endedLon); err != nil {
		t.Fatalf("read attendance locations: %v", err)
	}
	if !near(startedLat, 12.9717) || !near(startedLon, 77.5947) || !near(endedLat, 12.9717) || !near(endedLon, 77.5947) {
		t.Fatalf("locations = entry (%v, %v) exit (%v, %v)", startedLat, startedLon, endedLat, endedLon)
	}

	// 5. Leave application approve / revoke / reject / revoke + journal balances.
	var appID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO hr.hr_leave_applications (created_at, updated_at, applied_by_id, date, reason, leave_type)
		VALUES (now(), now(), 2, current_date, 'Personal', $1)
		RETURNING id`, LeaveCasual).Scan(&appID); err != nil {
		t.Fatalf("insert leave application: %v", err)
	}
	if err := approveLeave(ctx, pool, appID, 1); err != nil {
		t.Fatalf("approveLeave: %v", err)
	}
	bals, err := leaveJournalBalances(ctx, pool, 2)
	if err != nil || bals[LeaveCasual] != -1 {
		t.Fatalf("leaveJournalBalances after approve = (%+v, %v)", bals, err)
	}
	if err := revokeApproval(ctx, pool, appID); err != nil {
		t.Fatalf("revokeApproval: %v", err)
	}
	bals, err = leaveJournalBalances(ctx, pool, 2)
	if err != nil || bals[LeaveCasual] != 0 {
		t.Fatalf("leaveJournalBalances after revoke = (%+v, %v)", bals, err)
	}
	reason := "Busy sprint"
	if err := rejectLeave(ctx, pool, appID, 1, &reason); err != nil {
		t.Fatalf("rejectLeave: %v", err)
	}
	if err := revokeRejection(ctx, pool, appID); err != nil {
		t.Fatalf("revokeRejection: %v", err)
	}

	// 6. Terminate employee -> moves to hr_ex_employees.
	if err := terminateEmployee(ctx, pool, empID); err != nil {
		t.Fatalf("terminateEmployee: %v", err)
	}
	var exCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM hr.hr_ex_employees WHERE user_id = 2`).Scan(&exCount); err != nil || exCount != 1 {
		t.Fatalf("expected 1 ex_employee, got %d (%v)", exCount, err)
	}

	// 7. Verify logging.logs recorded audit rows for hr mutations.
	var logCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM logging.logs WHERE schema_name = 'hr'`).Scan(&logCount); err != nil {
		t.Fatalf("count logging.logs for hr: %v", err)
	}
	if logCount == 0 {
		t.Fatal("expected logging.logs audit entries for hr schema mutations")
	}
}

func near(got, want float64) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d < 0.0001
}
