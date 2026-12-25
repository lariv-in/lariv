package lib

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func openTestPool(t *testing.T) (*core.App, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("ADDRESSES_TEST_DSN")
	if dsn == "" {
		t.Skip("ADDRESSES_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS addresses CASCADE; CREATE SCHEMA addresses`); err != nil {
		t.Fatalf("recreate schema: %v", err)
	}

	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")
	reg, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || reg == nil {
		t.Fatal("migrations registry missing")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO addresses`); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("search_path: %v", err)
	}
	for _, pm := range *reg {
		if pm.Plugin != "addresses" {
			continue
		}
		for _, m := range pm.Migrations {
			if err := m.Up(ctx, tx); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("migration %s Up: %v", m.Name, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	return app, pool
}

func TestAddressesDBImportCRUDAndVerification(t *testing.T) {
	app, pool := openTestPool(t)
	ctx := context.Background()

	csvData := "circlename,regionname,divisionname,officename,pincode,officetype,delivery,district,statename,latitude,longitude\n" +
		`"Telangana Circle","Hyderabad Region","Adilabad Division","Kothimir B.O",504273,BO,Delivery,"KUMURAM BHEEM ASIFABAD",TELANGANA,19.3638689,79.5376658` + "\n" +
		`"Maharashtra Circle","Mumbai Region","Mumbai Division","Andheri S.O",400053,SO,Delivery,MUMBAI,MAHARASHTRA,19.1197,72.8464` + "\n"

	res, err := importPinCodesCSV(ctx, pool, strings.NewReader(csvData))
	if err != nil || res.ImportedCount != 2 {
		t.Fatalf("importPinCodesCSV: res=%+v err=%v", res, err)
	}

	// Unknown or missing pin code must fail with ValidationError.
	for _, bad := range []string{"999999", ""} {
		_, err = createAddress(ctx, pool, AddressWrite{Label: "Bad", Line1: "1 St", PinCode: bad})
		if _, ok := errors.AsType[ValidationError](err); !ok {
			t.Fatalf("expected ValidationError for pincode %q, got %v", bad, err)
		}
	}

	addr, err := createAddress(ctx, pool, AddressWrite{
		Label:   "Office",
		Line1:   "123 Main Rd",
		City:    "Asifabad",
		PinCode: " 504273 ",
	})
	if err != nil {
		t.Fatalf("createAddress: %v", err)
	}
	if addr.PinCode != "504273" || addr.District != "KUMURAM BHEEM ASIFABAD" || addr.StateName != "TELANGANA" {
		t.Fatalf("pin code metadata not resolved: %+v", addr)
	}

	model, err := AddressModel(app)
	if err != nil {
		t.Fatalf("AddressModel: %v", err)
	}
	rows, total, err := listAddresses(ctx, pool, model, "pin_code.district:KUMURAM", "Label", 1, 25, nil)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("relation search failed: total=%d rows=%+v err=%v", total, rows, err)
	}

	// Legacy/migrated rows may have NULL pincode; findAddress and listAddresses must scan them as "".
	var nullID int64
	if err := pool.QueryRow(ctx, `INSERT INTO addresses.addresses (label, line_1, pincode) VALUES ('Legacy', 'Old St', NULL) RETURNING id`).Scan(&nullID); err != nil {
		t.Fatalf("insert null pincode row: %v", err)
	}
	nullAddr, found, err := findAddress(ctx, pool, nullID)
	if err != nil || !found || nullAddr.PinCode != "" {
		t.Fatalf("findAddress(null pincode): found=%v addr=%+v err=%v", found, nullAddr, err)
	}
	allRows, allTotal, err := listAddresses(ctx, pool, model, "", "Label", 1, 25, nil)
	if err != nil || allTotal != 2 || len(allRows) != 2 {
		t.Fatalf("listAddresses with null pincode: total=%d rows=%+v err=%v", allTotal, allRows, err)
	}

	// Verify read-only pin code lookup services.
	getPinFn, ok := app.GetItem[GetPinCodeFunc]("addresses", "services", "get_pin_code")
	if !ok || getPinFn == nil {
		t.Fatal("addresses.services.get_pin_code missing")
	}
	pc, err := getPinFn(ctx, " 504273 ")
	if err != nil || pc.PinCode != "504273" {
		t.Fatalf("get_pin_code: pc=%+v err=%v", pc, err)
	}
	if _, err := getPinFn(ctx, "999999"); !errors.Is(err, NotFoundError{Message: "pin code 999999 not found"}) {
		t.Fatalf("expected NotFoundError for unknown pin code, got %v", err)
	}
	listPinFn, ok := app.GetItem[ListPinCodesFunc]("addresses", "services", "list_pin_codes")
	if !ok || listPinFn == nil {
		t.Fatal("addresses.services.list_pin_codes missing")
	}
	pcs, pcTotal, err := listPinFn(ctx, "district:MUMBAI", "Pin Code", 1, 10)
	if err != nil || pcTotal != 1 || len(pcs) != 1 || pcs[0].PinCode != "400053" {
		t.Fatalf("list_pin_codes: total=%d rows=%+v err=%v", pcTotal, pcs, err)
	}

	// Verify POST create with invalid pincode returns 422 without double <lariv-modal>.
	h := resolveRoute(t, app, nameCreateSubmit)
	form := url.Values{"label": {"X"}, "line_1": {"Y"}, "pincode": {"000000"}}
	req := httptest.NewRequest(http.MethodPost, httplib.PartialPath("/dashboard/addresses/create"), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:"+usersLib.RoleAdmin+":0")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("422 POST must not wrap in <lariv-modal>")
	}
}
