package lib

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// testDSNEnv names the throwaway Postgres database for the integration tests. The tests drop and
// recreate the "filesystem" and "users" schemas, so never point this at real data.
const testDSNEnv = "FILESYSTEM_TEST_DSN"

// setupDB resets the schemas, creates the users table that the owner foreign key needs, and runs
// the plugin migration. Without the DSN the calling test is skipped.
func setupDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv(testDSNEnv)
	if dsn == "" {
		t.Skipf("set %s to run the Postgres integration tests", testDSNEnv)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	setup := []string{
		`DROP SCHEMA IF EXISTS filesystem CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO users.users (name) VALUES ('Ada'), ('Grace')`,
	}
	for _, stmt := range setup {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, stmt := range []string{`CREATE SCHEMA filesystem`, `SET LOCAL search_path TO filesystem`} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			t.Fatalf("migrate %q: %v", stmt, err)
		}
	}
	if err := createFilesystemUp(ctx, tx); err != nil {
		t.Fatalf("migration Up: %v", err)
	}
	if err := createNodeNamesUp(ctx, tx); err != nil {
		t.Fatalf("migration Up: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit migration: %v", err)
	}
	return pool
}

// newDBApp is newTestApp with a live pool and a local filestore in a temp directory.
func newDBApp(t *testing.T, pool *pgxpool.Pool) (*core.App, Filestore) {
	t.Helper()
	app := newTestApp(t)
	store, err := NewLocalFilestore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app.SetItem(pool, "db", "pg")
	app.SetItem(Filestore(store), busNamespace, busStore)
	return app, store
}

// seedTree builds docs/sub/deep/notes.txt and returns the node at each level.
type seedNodes struct {
	docs, sub, deep, notes Node
}

func seedTree(t *testing.T, pool *pgxpool.Pool, store Filestore) seedNodes {
	t.Helper()
	ctx := context.Background()
	owner := int64(1)
	docs, err := Create(ctx, pool, store, nil, NewNode{Name: "docs", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create docs: %v", err)
	}
	sub, err := Create(ctx, pool, store, &docs, NewNode{Name: "sub", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create sub: %v", err)
	}
	deep, err := Create(ctx, pool, store, &sub, NewNode{Name: "deep", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create deep: %v", err)
	}
	notes, err := Create(ctx, pool, store, &deep, NewNode{
		Name:        "notes.txt",
		Filename:    "notes.txt",
		File:        strings.NewReader("hello"),
		Owner:       &owner,
		Permissions: ForFile(),
	})
	if err != nil {
		t.Fatalf("create notes: %v", err)
	}
	return seedNodes{docs: docs, sub: sub, deep: deep, notes: notes}
}

func TestNestedPathsDescendantsAndAncestors(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	if got := s.notes.Path; got != "docs.sub.deep.notes_2etxt" {
		t.Fatalf("notes path = %q", got)
	}
	if got := s.notes.Name(); got != "notes.txt" {
		t.Fatalf("notes name = %q", got)
	}

	desc, err := Descendants(ctx, pool, s.docs)
	if err != nil {
		t.Fatal(err)
	}
	if len(desc) != 3 {
		t.Fatalf("docs has %d descendants, want 3", len(desc))
	}

	chain, err := Ancestors(ctx, pool, s.notes)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(chain))
	for i, n := range chain {
		names[i] = n.Name()
	}
	if got := strings.Join(names, "/"); got != "docs/sub/deep/notes.txt" {
		t.Fatalf("ancestors = %s", got)
	}
}

func TestMoveRewritesSubtreeAndRefusesCycles(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	if _, err := Move(ctx, pool, s.docs, &s.deep); !isValidation(err, "descendants") {
		t.Fatalf("moving docs under its own descendant: %v", err)
	}
	if _, err := Move(ctx, pool, s.docs, &s.docs); !isValidation(err, "itself") {
		t.Fatalf("moving docs into itself: %v", err)
	}
	moved, err := Move(ctx, pool, s.sub, nil)
	if err != nil {
		t.Fatalf("move sub to the root: %v", err)
	}
	if moved.Path != "sub" {
		t.Fatalf("moved path = %q, want sub", moved.Path)
	}
	notes, ok, err := NodeAtPath(ctx, pool, "sub.deep.notes_2etxt")
	if err != nil || !ok {
		t.Fatalf("descendant path not rewritten: %v %v", ok, err)
	}
	if notes.ID != s.notes.ID {
		t.Fatal("the rewritten path points at a different row")
	}
}

func TestMoveToSiblingNameIsConflict(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	if _, err := Create(ctx, pool, store, nil, NewNode{Name: "docs", IsDirectory: true, Permissions: ForDirectory()}); err != ErrConflict {
		t.Fatalf("creating a second root folder named docs: %v", err)
	}
	other, err := Create(ctx, pool, store, nil, NewNode{Name: "other", IsDirectory: true, Permissions: ForDirectory()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(ctx, pool, store, &other, NewNode{Name: "sub", IsDirectory: true, Permissions: ForDirectory()}); err != nil {
		t.Fatalf("same name under another folder should be fine: %v", err)
	}
	if _, err := Move(ctx, pool, s.sub, &other); err != ErrConflict {
		t.Fatalf("moving sub into a folder that already has sub: %v", err)
	}
}

func TestRenameRewritesDescendants(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	renamed, err := Rename(ctx, pool, store, s.sub, "renamed folder", nil, "")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if renamed.Name() != "renamed folder" {
		t.Fatalf("renamed name = %q", renamed.Name())
	}
	notes, ok, err := NodeAtPath(ctx, pool, "docs.renamed_20folder.deep.notes_2etxt")
	if err != nil || !ok || notes.ID != s.notes.ID {
		t.Fatalf("descendant after rename: ok=%v err=%v", ok, err)
	}
}

func TestDeleteTreeRemovesRowsAndBlobs(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	if _, err := store.Size(ctx, s.notes.FilePath); err != nil {
		t.Fatalf("blob should exist before delete: %v", err)
	}
	if err := DeleteTree(ctx, pool, store, s.docs); err != nil {
		t.Fatalf("DeleteTree: %v", err)
	}
	remaining, err := AllNodes(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("%d rows survived the delete", len(remaining))
	}
	if _, err := store.Size(ctx, s.notes.FilePath); err == nil {
		t.Fatal("the blob of a deleted file should be gone")
	}
}

func TestSetAccessRecursiveReachesDescendants(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	owner := int64(2)
	role := "editors"
	if err := SetAccess(ctx, pool, s.docs, &owner, &role, ForFile(), true); err != nil {
		t.Fatalf("SetAccess: %v", err)
	}
	notes, _, err := GetNode(ctx, pool, s.notes.ID)
	if err != nil {
		t.Fatal(err)
	}
	if notes.OwnerID == nil || *notes.OwnerID != 2 || notes.Role == nil || *notes.Role != "editors" || notes.Permissions != ForFile() {
		t.Fatalf("descendant access not updated: %+v", notes)
	}
}

func TestZipRoundTripKeepsNestedTree(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	name, data, err := BuildZip(ctx, pool, store, &s.docs)
	if err != nil {
		t.Fatalf("BuildZip: %v", err)
	}
	if name != "docs.zip" {
		t.Fatalf("zip name = %q", name)
	}

	target, err := Create(ctx, pool, store, nil, NewNode{Name: "target", IsDirectory: true, Permissions: ForDirectory()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReplaceChildrenFromArchive(ctx, pool, store, &target, "docs.zip", data, nil, nil, nil); err != nil {
		t.Fatalf("ReplaceChildrenFromArchive: %v", err)
	}
	restored, err := Descendants(ctx, pool, target)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, n := range restored {
		rel, _ := pathSuffix(n.Path, target.Depth())
		paths = append(paths, rel)
	}
	if !containsAll(paths, "sub", "sub/deep", "sub/deep/notes.txt") {
		t.Fatalf("restored paths = %v", paths)
	}
}

func TestBadZipLeavesFolderUntouched(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	if _, err := ReplaceChildrenFromArchive(ctx, pool, store, &s.docs, "bad.zip", []byte("not a zip"), nil, nil, nil); err == nil {
		t.Fatal("a bad archive should fail")
	}
	kept, err := Descendants(ctx, pool, s.docs)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 3 {
		t.Fatalf("a bad archive deleted children: %d left", len(kept))
	}
}

func TestSQLDecodeMatchesGo(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	for _, name := range []string{"report final.pdf", "naïve", "a_b", "名前", "-x", ".hidden", "Report2026"} {
		label, err := EncodeLabel(name)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if err := pool.QueryRow(ctx, `SELECT filesystem.decode_label($1::public.ltree)`, label).Scan(&got); err != nil {
			t.Fatalf("decode_label(%q): %v", label, err)
		}
		if got != name {
			t.Errorf("SQL decode of %q = %q, want %q", label, got, name)
		}
	}
}

func TestNameSearchFindsNestedNodes(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	seedTree(t, pool, store)

	found, err := ListChildren(ctx, pool, nil, false, "NOTES")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name() != "notes.txt" {
		t.Fatalf("search across the tree found %d nodes", len(found))
	}
}

func TestNameSearchLuceneFieldAndErrors(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	seedTree(t, pool, store)

	found, err := ListChildren(ctx, pool, nil, false, "name:notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name() != "notes.txt" {
		t.Fatalf("name field search found %d nodes", len(found))
	}

	if _, err := ListChildren(ctx, pool, nil, false, "(("); !isValidation(err, "invalid search") {
		t.Fatalf("malformed query error = %v, want a validation error", err)
	}
}

func isValidation(err error, contains string) bool {
	v, ok := err.(ValidationError)
	return ok && strings.Contains(v.Message, contains)
}

func containsAll(have []string, want ...string) bool {
	set := map[string]bool{}
	for _, h := range have {
		set[h] = true
	}
	for _, w := range want {
		if !set[w] {
			return false
		}
	}
	return true
}
