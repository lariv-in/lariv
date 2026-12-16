package lib

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestPermissionsExclusiveClassAndSuperuser(t *testing.T) {
	// Owner has nothing, role has read, other has write: owner must NOT inherit role or other.
	p := RoleRead | OtherWrite
	if p.Allows(RightRead, true, true, usersLib.Actor{UserID: 1, Role: "editor"}) {
		t.Fatal("owner should not inherit role read")
	}
	if p.Allows(RightWrite, true, false, usersLib.Actor{UserID: 1}) {
		t.Fatal("owner should not inherit other write")
	}
	// Role match must NOT inherit other bits.
	if p.Allows(RightWrite, false, true, usersLib.Actor{UserID: 2, Role: "editor"}) {
		t.Fatal("role member should not inherit other write")
	}
	if !p.Allows(RightRead, false, true, usersLib.Actor{UserID: 2, Role: "editor"}) {
		t.Fatal("role member should have role read")
	}
	// Other gets other write.
	if !p.Allows(RightWrite, false, false, usersLib.Actor{UserID: 3, Role: "viewer"}) {
		t.Fatal("other should have other write")
	}
	// All bits apply to everyone.
	if !AllRead.Allows(RightRead, true, false, usersLib.Actor{UserID: 1}) {
		t.Fatal("all read should apply to owner")
	}
	if !AllExecute.Allows(RightExecute, false, false, usersLib.Actor{UserID: 9}) {
		t.Fatal("all execute should apply to anyone")
	}
	// Superuser always passes even with zero bits.
	if !Permissions(0).Allows(RightWrite, false, false, usersLib.Actor{UserID: 99, Superuser: true}) {
		t.Fatal("superuser must always pass")
	}
}

func TestAccessAuthorizeHelpers(t *testing.T) {
	ownerID := int64(10)
	role := "staff"
	a := Access{
		OwnerID:     &ownerID,
		Role:        &role,
		Permissions: ForOwner() | RoleRead | OtherExec,
	}

	owner := usersLib.Actor{UserID: 10, Role: "staff"}
	colleague := usersLib.Actor{UserID: 11, Role: "staff"}
	stranger := usersLib.Actor{UserID: 12, Role: "guest"}
	super := usersLib.Actor{UserID: 13, Superuser: true}

	if err := AuthorizeView(a, owner); err != nil {
		t.Fatalf("owner view: %v", err)
	}
	if err := AuthorizeChange(a, owner); err != nil {
		t.Fatalf("owner change: %v", err)
	}
	if err := AuthorizeSetAccess(a, owner); err != nil {
		t.Fatalf("owner set access: %v", err)
	}

	if err := AuthorizeView(a, colleague); err != nil {
		t.Fatalf("colleague view: %v", err)
	}
	if err := AuthorizeChange(a, colleague); err == nil {
		t.Fatal("colleague should not have write")
	}
	if err := AuthorizeUse(a, colleague); err == nil {
		t.Fatal("colleague should not have execute")
	}
	if err := AuthorizeSetAccess(a, colleague); err == nil {
		t.Fatal("colleague should not set access")
	}

	if err := AuthorizeView(a, stranger); err == nil {
		t.Fatal("stranger should not have view")
	}
	if err := AuthorizeUse(a, stranger); err != nil {
		t.Fatalf("stranger should have execute via OtherExec: %v", err)
	}

	if err := AuthorizeSetAccess(a, super); err != nil {
		t.Fatalf("superuser set access: %v", err)
	}
	// Null-owned item: only superuser can set access.
	if err := AuthorizeSetAccess(Access{Permissions: Legacy()}, owner); err == nil {
		t.Fatal("non-superuser should not set access on unowned item")
	}
}

func TestPermissionsSummaryAndFormRoundTrip(t *testing.T) {
	p := DefaultNew()
	if got, want := p.Summary(), "user rwx | role r-- | other --- | all ---"; got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
	d := p.Describe()
	if d.Owner != "Read, Write and Execute" || d.Role != "Read only" || d.Others != "No Permissions Granted" || d.All != "No Permissions Granted" {
		t.Fatalf("Describe() = %+v", d)
	}

	vals := url.Values{
		"owner_view":   {"1"},
		"owner_change": {"1"},
		"role_open":    {"1"},
		"other_view":   {"1"},
		"anyone_open":  {"1"},
	}
	got := bitsFromForm(vals)
	want := UserRead | UserWrite | RoleExecute | OtherRead | AllExecute
	if got != want {
		t.Fatalf("bitsFromForm = %v, want %v", got, want)
	}
	view := permissionsView(got)
	if !view.OwnerView || !view.OwnerChange || view.OwnerOpen || !view.RoleOpen || !view.OtherView || !view.AnyoneOpen {
		t.Fatalf("permissionsView mismatch: %+v", view)
	}
}

func TestAccessPredicateSuperuserAndArgs(t *testing.T) {
	sql, args := accessPredicate("d", RightRead, usersLib.Actor{UserID: 1, Superuser: true}, 1)
	if sql != "TRUE" || len(args) != 0 {
		t.Fatalf("superuser predicate = (%q, %v), want (TRUE, nil)", sql, args)
	}
	sql, args = accessPredicate("t", RightExecute, usersLib.Actor{UserID: 5, Role: "sales"}, 3)
	if !strings.Contains(sql, "$3::bigint") || !strings.Contains(sql, "$4::text") || len(args) != 2 {
		t.Fatalf("unexpected predicate = (%q, %v)", sql, args)
	}
}

const documentsTestDSNEnv = "DOCUMENTS_TEST_DSN"

func setupDocumentsDB(t *testing.T, applyPermissions bool) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv(documentsTestDSNEnv)
	if dsn == "" {
		t.Skipf("set %s to run Postgres integration tests", documentsTestDSNEnv)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS documents CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO users.users (name) VALUES ('Ada'), ('Grace'), ('Linus')`,
		`CREATE SCHEMA documents`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}

	steps := []func(context.Context, pgx.Tx) error{
		createDocumentsUp,
		addDocumentNumberFormatUp,
		addIssuedDateUp,
		addDocumentRevisionsUp,
		addLuaScriptUp,
		addDocumentTagsUp,
		addRevisionNumberUp,
		addDocumentTemplatesUp,
		addDocumentNameUp,
	}
	if applyPermissions {
		steps = append(steps, addPermissionsUp)
	}
	runMigrationSteps(t, pool, steps)
	return pool
}

func runMigrationSteps(t *testing.T, pool *pgxpool.Pool, steps []func(context.Context, pgx.Tx) error) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO documents`); err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if err := step(ctx, tx); err != nil {
			t.Fatalf("migration step: %v", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func newDBTestApp(t *testing.T, pool *pgxpool.Pool) *core.App {
	t.Helper()
	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")
	return app
}

func TestPermissionsMigrationBackfillAndDown(t *testing.T) {
	pool := setupDocumentsDB(t, false)
	ctx := context.Background()

	// Seed pre-permissions document (created by user 1) and template.
	var docID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO documents.documents (created_at, updated_at, document_number, name, content)
		VALUES (now(), now(), 'DOC-PRE-1', 'Pre', 'hello') RETURNING id`,
	).Scan(&docID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO documents.document_revisions (document_id, created_by, source, document_number, content)
		VALUES ($1, 1, 'create', 'DOC-PRE-1', 'hello')`, docID); err != nil {
		t.Fatal(err)
	}
	var tmplID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO documents.document_templates (created_at, updated_at, name)
		VALUES (now(), now(), 'PreTmpl') RETURNING id`,
	).Scan(&tmplID); err != nil {
		t.Fatal(err)
	}

	runMigrationSteps(t, pool, []func(context.Context, pgx.Tx) error{addPermissionsUp})

	doc, err := getDocument(ctx, pool, docID)
	if err != nil {
		t.Fatal(err)
	}
	if doc.OwnerID == nil || *doc.OwnerID != 1 {
		t.Fatalf("backfilled doc owner = %v, want 1", doc.OwnerID)
	}
	if doc.Permissions != ForOwner() {
		t.Fatalf("backfilled doc permissions = %v, want %v", doc.Permissions, ForOwner())
	}

	tmpl, err := findDocumentTemplate(ctx, pool, tmplID)
	if err != nil {
		t.Fatal(err)
	}
	if tmpl.OwnerID != nil {
		t.Fatalf("template owner = %v, want nil", tmpl.OwnerID)
	}
	if tmpl.Permissions != ForOwner() {
		t.Fatalf("template permissions = %v, want %v", tmpl.Permissions, ForOwner())
	}

	runMigrationSteps(t, pool, []func(context.Context, pgx.Tx) error{addPermissionsDown})
}

func TestAccessPredicateMatchesGoAllowsInPostgres(t *testing.T) {
	pool := setupDocumentsDB(t, true)
	ctx := context.Background()

	u1, u2 := int64(1), int64(2)
	rEd, rView := "editor", "viewer"
	rows := []Access{
		{OwnerID: &u1, Role: &rEd, Permissions: UserRead},
		{OwnerID: &u1, Role: &rEd, Permissions: RoleRead | OtherWrite},
		{OwnerID: &u2, Role: &rView, Permissions: OtherRead},
		{OwnerID: nil, Role: &rEd, Permissions: RoleWrite},
		{OwnerID: nil, Role: nil, Permissions: AllExecute},
		{OwnerID: &u1, Role: nil, Permissions: 0},
	}
	for i, a := range rows {
		var id int64
		err := pool.QueryRow(ctx, `
			INSERT INTO documents.documents (document_number, owner_id, role, permissions)
			VALUES ($1, $2, $3, $4) RETURNING id`,
			"PAR-"+itoa64(int64(i+1)), a.OwnerID, a.Role, int32(a.Permissions),
		).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
	}

	actors := []usersLib.Actor{
		{UserID: 0},
		{UserID: 1, Role: "editor"},
		{UserID: 2, Role: "editor"},
		{UserID: 3, Role: "viewer"},
		{UserID: 3, Role: ""},
		{UserID: 9, Superuser: true},
	}
	for _, actor := range actors {
		for _, right := range []Right{RightRead, RightWrite, RightExecute} {
			pred, args := accessPredicate("d", right, actor, 1)
			var count int
			err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents.documents d WHERE `+pred, args...).Scan(&count)
			if err != nil {
				t.Fatalf("query right=%d actor=%+v: %v", right, actor, err)
			}
			want := 0
			for _, a := range rows {
				if a.Allows(right, actor) {
					want++
				}
			}
			if count != want {
				t.Fatalf("SQL/Go parity mismatch right=%d actor=%+v: sql=%d go=%d", right, actor, count, want)
			}
		}
	}
}

func TestDocumentsAndTemplatesPermissionHandlers(t *testing.T) {
	pool := setupDocumentsDB(t, true)
	app := newDBTestApp(t, pool)
	ctx := context.Background()

	// Create document as user 1 (viewer role).
	createH := routeHandler(t, app, nameCreateSubmit)
	form := url.Values{
		"document_number": {"DOC-PERM-1"},
		"name":            {"Secret"},
		"content":         {"# Secret"},
	}
	req := httptest.NewRequest(http.MethodPost, "/dashboard/documents/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec := httptest.NewRecorder()
	createH.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create status = %d, want 303", rec.Code)
	}

	// User 2 cannot see it in list or access detail/export/edit/autosave/delete/permissions.
	listH := routeHandler(t, app, nameList)
	req = httptest.NewRequest(http.MethodGet, "/dashboard/documents", nil)
	req.Header.Set("X-Test-User", "2:viewer:0")
	rec = httptest.NewRecorder()
	listH.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "DOC-PERM-1") {
		t.Fatalf("user 2 should not see user 1 doc in list (status=%d)", rec.Code)
	}

	for _, tc := range []struct {
		route  string
		method string
		path   string
	}{
		{nameDetail, http.MethodGet, "/dashboard/documents/1"},
		{nameDetailSubmit, http.MethodPost, "/dashboard/documents/1"},
		{nameAutosave, http.MethodPost, "/dashboard/documents/1/autosave"},
		{nameHistory, http.MethodGet, "/dashboard/documents/1/history"},
		{nameDelete, http.MethodGet, "/dashboard/documents/1/delete"},
		{nameDeleteSubmit, http.MethodPost, "/dashboard/documents/1/delete"},
		{nameDuplicate, http.MethodPost, "/dashboard/documents/1/duplicate"},
		{nameExportHTML, http.MethodGet, "/dashboard/documents/1/export/html"},
		{namePermissions, http.MethodGet, "/dashboard/documents/1/permissions"},
		{namePermissionsPost, http.MethodPost, "/dashboard/documents/1/permissions"},
	} {
		h := routeHandler(t, app, tc.route)
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader("document_number=DOC-PERM-1"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-Test-User", "2:admin:0")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s by non-owner status = %d, want 403", tc.route, w.Code)
		}
	}

	// Owner (user 1) grants "other_view" only -> user 2 sees read-only detail, still 403 on write.
	permPost := routeHandler(t, app, namePermissionsPost)
	permForm := url.Values{
		"owner_id":     {"1"},
		"owner_view":   {"1"},
		"owner_change": {"1"},
		"owner_open":   {"1"},
		"other_view":   {"1"},
	}
	req = httptest.NewRequest(http.MethodPost, "/dashboard/documents/1/permissions", strings.NewReader(permForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec = httptest.NewRecorder()
	permPost.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("owner permissions save status = %d", rec.Code)
	}

	detailH := routeHandler(t, app, nameDetail)
	req = httptest.NewRequest(http.MethodGet, "/dashboard/documents/1", nil)
	req.Header.Set("X-Test-User", "2:viewer:0")
	rec = httptest.NewRecorder()
	detailH.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("user 2 detail with other_view status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "autosave-action=") || strings.Contains(body, `label="Save"`) {
		t.Fatalf("read-only detail should omit Save and autosave-action")
	}

	// Autosave by user 2 still returns 403 JSON.
	autoH := routeHandler(t, app, nameAutosave)
	req = httptest.NewRequest(http.MethodPost, "/dashboard/documents/1/autosave", strings.NewReader("document_number=DOC-PERM-1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "2:viewer:0")
	rec = httptest.NewRecorder()
	autoH.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("autosave by reader status = %d, want 403", rec.Code)
	}
	var autoResp autosaveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &autoResp); err != nil || autoResp.Error == "" {
		t.Fatalf("expected JSON error from autosave, got %q", rec.Body.String())
	}

	// Template Execute enforcement: user 1 creates a template (defaultNew has no other execute).
	tmplCreateH := routeHandler(t, app, nameTemplateCreatePost)
	tForm := url.Values{"name": {"PrivateTmpl"}, "document_number_format": {"PVT-{n}"}}
	req = httptest.NewRequest(http.MethodPost, "/dashboard/document-templates/create", strings.NewReader(tForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec = httptest.NewRecorder()
	tmplCreateH.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("template create status = %d", rec.Code)
	}

	// User 2 cannot use template 1 to create a document or fetch its defaults.
	cForm := url.Values{"template_id": {"1"}, "document_number": {"DOC-BY-2"}}
	req = httptest.NewRequest(http.MethodPost, "/dashboard/documents/create", strings.NewReader(cForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "2:viewer:0")
	rec = httptest.NewRecorder()
	createH.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create with unexecutable template status = %d, want 403", rec.Code)
	}

	// Superuser can apply defaults to all items via defaultsSubmit with apply_all.
	defPost := routeHandler(t, app, nameDefaultsPost)
	dForm := url.Values{"owner_view": {"1"}, "anyone_view": {"1"}, "apply_all": {"1"}}
	req = httptest.NewRequest(http.MethodPost, "/dashboard/documents/preferences/access?kind=document", strings.NewReader(dForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "3:admin:1")
	rec = httptest.NewRecorder()
	defPost.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("superuser defaults apply_all status = %d", rec.Code)
	}
	updatedDoc, err := getDocument(ctx, pool, 1)
	if err != nil {
		t.Fatal(err)
	}
	if updatedDoc.OwnerID == nil || *updatedDoc.OwnerID != 1 {
		t.Fatalf("apply_all should preserve existing owner, got %v", updatedDoc.OwnerID)
	}
	if updatedDoc.Permissions != (UserRead | AllRead) {
		t.Fatalf("apply_all bits = %v, want UserRead|AllRead", updatedDoc.Permissions)
	}

	// Owner opening document permissions page gets the document sidebar with Permissions active.
	permGet := routeHandler(t, app, namePermissions)
	req = httptest.NewRequest(http.MethodGet, "/dashboard/documents/1/permissions", nil)
	req.Header.Set("X-Test-User", "1:viewer:0")
	rec = httptest.NewRecorder()
	permGet.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner permissions GET status = %d, want 200", rec.Code)
	}
	permBody := rec.Body.String()
	for _, want := range []string{
		`<lariv-sidebar-menu title="DOC-PERM-1">`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/1">Detail</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/1/history">History</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents/1/permissions" active>Permissions</lariv-sidebar-menu-item>`,
		`<lariv-sidebar-menu-item href="/dashboard/documents">All Documents</lariv-sidebar-menu-item>`,
	} {
		if !strings.Contains(permBody, want) {
			t.Errorf("document permissions page missing %q", want)
		}
	}
}
