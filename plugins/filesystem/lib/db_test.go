package lib

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"slices"
	"strconv"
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
	if err := addSizeBytesUp(ctx, tx); err != nil {
		t.Fatalf("migration Up v2: %v", err)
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
	docs, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "docs", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create docs: %v", err)
	}
	sub, err := Create(ctx, testModel(t), pool, store, &docs, NewNode{Name: "sub", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create sub: %v", err)
	}
	deep, err := Create(ctx, testModel(t), pool, store, &sub, NewNode{Name: "deep", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create deep: %v", err)
	}
	notes, err := Create(ctx, testModel(t), pool, store, &deep, NewNode{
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

// A size query reads each file's cached size, and fills in a size that is not cached yet from the
// Filestore. A folder's size totals the files below it. A file that has no cached size and whose
// bytes are gone has no size, so it matches only IS NULL.
func TestSizeQueryReadsBlobSizes(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	names := func(query string) []string {
		t.Helper()
		nodes, err := ListChildren(ctx, m, pool, store, nil, false, query)
		if err != nil {
			t.Fatalf("ListChildren(%q): %v", query, err)
		}
		var out []string
		for _, n := range nodes {
			out = append(out, n.Name())
		}
		slices.Sort(out)
		return out
	}

	// notes.txt holds 5 bytes, and each folder above it totals those 5 bytes.
	all := []string{"deep", "docs", "notes.txt", "sub"}
	if got := names("size:5"); !slices.Equal(got, all) {
		t.Fatalf("size:5 = %v, want %v", got, all)
	}
	if got := names("size:>0"); !slices.Equal(got, all) {
		t.Fatalf("size:>0 = %v, want %v", got, all)
	}
	if got := names("size:0"); len(got) != 0 {
		t.Fatalf("size:0 = %v, want none", got)
	}
	if got := names(`size:"1 KiB"`); len(got) != 0 {
		t.Fatalf(`size:"1 KiB" = %v, want none`, got)
	}

	// The size is cached on the row, so a size that is already known survives the blob's removal.
	if err := store.Delete(ctx, s.notes.FilePath); err != nil {
		t.Fatal(err)
	}
	if got := names("size:>0"); !slices.Equal(got, all) {
		t.Fatalf("size:>0 after the blob is gone = %v, want the cached %v", got, all)
	}

	// With no cached size and no blob, notes.txt has no size at all.
	if _, err := pool.Exec(ctx, `UPDATE filesystem.filesystem_nodes SET size_bytes = NULL WHERE id = $1`, s.notes.ID); err != nil {
		t.Fatal(err)
	}
	if got := names("size:>0"); len(got) != 0 {
		t.Fatalf("size:>0 with no cached size and no blob = %v, want none", got)
	}
	if got := names("size:0"); !slices.Equal(got, []string{"deep", "docs", "sub"}) {
		t.Fatalf("size:0 with no cached size and no blob = %v, want the three folders", got)
	}

	if _, err := ListChildren(ctx, m, pool, store, nil, false, "size:>"); !isValidation(err, "invalid search") {
		t.Fatalf("malformed size query err = %v, want a validation error", err)
	}
}

// A folder's size is the total of every file below it, at any depth. The listing and the query
// read the same total.
func TestFolderSizeIsSumOfDescendants(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	owner := int64(1)
	// other.txt is 7 bytes and sits directly under docs. notes.txt (5 bytes) is under docs.sub.deep.
	if _, err := Create(ctx, testModel(t), pool, store, &s.docs, NewNode{
		Name:        "other.txt",
		Filename:    "other.txt",
		File:        strings.NewReader("1234567"),
		Owner:       &owner,
		Permissions: ForFile(),
	}); err != nil {
		t.Fatalf("create other.txt: %v", err)
	}
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	names := func(query string) []string {
		t.Helper()
		nodes, err := ListChildren(ctx, m, pool, store, nil, false, query)
		if err != nil {
			t.Fatalf("ListChildren(%q): %v", query, err)
		}
		var out []string
		for _, n := range nodes {
			out = append(out, n.Name())
		}
		slices.Sort(out)
		return out
	}

	if got := names("size:12"); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("size:12 = %v, want [docs]: docs holds 7 + 5 bytes", got)
	}
	if got := names("size:7"); !slices.Equal(got, []string{"other.txt"}) {
		t.Fatalf("size:7 = %v, want [other.txt]", got)
	}
	if got := names("size:5"); !slices.Equal(got, []string{"deep", "notes.txt", "sub"}) {
		t.Fatalf("size:5 = %v, want [deep notes.txt sub]", got)
	}

	d := deps{app: app, model: m, pool: pool, store: store}
	if got := d.nodeSizeText(ctx, s.docs); got != "12 B" {
		t.Fatalf("listed size of docs = %q, want 12 B", got)
	}
}

// A file's size is cached on its row when it is written, and read from the Filestore only when no
// size is cached. A rename that replaces the bytes caches the new size.
func TestSizeIsCachedOnTheRow(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	cachedOf := func(id int64) *int64 {
		t.Helper()
		var size *int64
		if err := pool.QueryRow(ctx, `SELECT size_bytes FROM filesystem.filesystem_nodes WHERE id = $1`, id).Scan(&size); err != nil {
			t.Fatal(err)
		}
		return size
	}
	if got := cachedOf(s.notes.ID); got == nil || *got != 5 {
		t.Fatalf("notes cached size = %v, want 5 from the write", got)
	}
	if got := cachedOf(s.docs.ID); got != nil {
		t.Fatalf("folder cached size = %d, want none", *got)
	}

	renamed, err := Rename(ctx, m, pool, store, s.notes, "notes.txt", strings.NewReader("1234567890"), "notes.txt")
	if err != nil {
		t.Fatalf("rename with new bytes: %v", err)
	}
	if got := cachedOf(renamed.ID); got == nil || *got != 10 {
		t.Fatalf("replaced cached size = %v, want 10", got)
	}

	// A row with no cached size is read from the Filestore once, and that read is cached.
	if _, err := pool.Exec(ctx, `UPDATE filesystem.filesystem_nodes SET size_bytes = NULL WHERE id = $1`, renamed.ID); err != nil {
		t.Fatal(err)
	}
	d := deps{app: app, model: m, pool: pool, store: store}
	uncached, _, err := GetNode(ctx, m, pool, renamed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.nodeSizeText(ctx, uncached); got != "10 B" {
		t.Fatalf("uncached size = %q, want 10 B read from the Filestore", got)
	}
	if got := cachedOf(renamed.ID); got == nil || *got != 10 {
		t.Fatalf("size read from the Filestore was not cached: %v", got)
	}

	// Once cached, the size comes from the row, so the blob is not read again.
	if err := store.Delete(ctx, renamed.FilePath); err != nil {
		t.Fatal(err)
	}
	cached, _, err := GetNode(ctx, m, pool, renamed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.nodeSizeText(ctx, cached); got != "10 B" {
		t.Fatalf("cached size after the blob is gone = %q, want 10 B", got)
	}
}

// A file whose key the store cannot resolve, such as a GCS object name on a local store, is a
// missing file. It does not fail the listing or searches, and its text read reports it as missing.
func TestUnresolvableBlobKeyIsMissingNotAnError(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE filesystem.filesystem_nodes SET file_path = 'lariv/abc.css', size_bytes = NULL WHERE id = $1`, s.notes.ID); err != nil {
		t.Fatal(err)
	}
	broken, _, err := GetNode(ctx, m, pool, s.notes.ID)
	if err != nil {
		t.Fatal(err)
	}
	d := deps{app: app, model: m, pool: pool, store: store}
	if got := d.nodeSizeText(ctx, broken); got != "-" {
		t.Fatalf("size text of a missing file = %q, want -", got)
	}
	if _, err := ListChildren(ctx, m, pool, store, nil, false, "size:>0"); err != nil {
		t.Fatalf("a missing file failed the search: %v", err)
	}
	if _, err := d.loadSizes(ctx); err != nil {
		t.Fatalf("a missing file failed the size index: %v", err)
	}
	text, isText, missing, err := d.readFile(ctx, broken)
	if err != nil || !isText || !missing || text != "" {
		t.Fatalf("readFile = %q, %v, %v, %v; want empty text reported missing", text, isText, missing, err)
	}
}

// Fetching a file's bytes refreshes its cached size to the size of the bytes it reads. A stale cached
// value is corrected by a direct fetch, a text read, and a zip of the file's folder.
func TestFetchRefreshesCachedSize(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	cachedOf := func() int64 {
		t.Helper()
		var size int64
		if err := pool.QueryRow(ctx, `SELECT size_bytes FROM filesystem.filesystem_nodes WHERE id = $1`, s.notes.ID).Scan(&size); err != nil {
			t.Fatal(err)
		}
		return size
	}
	stale := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE filesystem.filesystem_nodes SET size_bytes = 99 WHERE id = $1`, s.notes.ID); err != nil {
			t.Fatal(err)
		}
	}

	stale()
	body, size, err := fetchFile(ctx, m, pool, store, s.notes)
	if err != nil {
		t.Fatalf("fetchFile: %v", err)
	}
	body.Close()
	if size != 5 || cachedOf() != 5 {
		t.Fatalf("fetch: returned %d, cached %d; want 5 and 5", size, cachedOf())
	}

	stale()
	d := deps{app: app, model: m, pool: pool, store: store}
	if text, ok, err := d.readText(ctx, s.notes); err != nil || !ok || text != "hello" {
		t.Fatalf("readText = %q, %v, %v", text, ok, err)
	}
	if cachedOf() != 5 {
		t.Fatalf("text read left cached size %d, want 5", cachedOf())
	}

	stale()
	if _, _, err := BuildZip(ctx, m, pool, store, &s.docs); err != nil {
		t.Fatalf("BuildZip: %v", err)
	}
	if cachedOf() != 5 {
		t.Fatalf("zip left cached size %d, want 5", cachedOf())
	}
}

// Rows that predate the size cache have no size. A size search or a folder listing fills those in
// from the Filestore, and the rows keep the sizes they read.
func TestUncachedSizesAreFilledBySearchAndListing(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	app, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE filesystem.filesystem_nodes SET size_bytes = NULL`); err != nil {
		t.Fatal(err)
	}

	found, err := ListChildren(ctx, m, pool, store, nil, false, "size:5")
	if err != nil {
		t.Fatalf("size:5 search: %v", err)
	}
	if len(found) != 4 {
		t.Fatalf("size:5 found %d nodes, want the file and its three folders", len(found))
	}
	var cached int64
	if err := pool.QueryRow(ctx, `SELECT size_bytes FROM filesystem.filesystem_nodes WHERE id = $1`, s.notes.ID).Scan(&cached); err != nil || cached != 5 {
		t.Fatalf("search did not cache notes.txt: size %d, err %v", cached, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE filesystem.filesystem_nodes SET size_bytes = NULL`); err != nil {
		t.Fatal(err)
	}
	d := deps{app: app, model: m, pool: pool, store: store}
	if got := d.nodeSizeText(ctx, s.docs); got != "5 B" {
		t.Fatalf("listed size of docs = %q, want 5 B after the listing fills the cache", got)
	}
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

	desc, err := Descendants(ctx, testModel(t), pool, s.docs)
	if err != nil {
		t.Fatal(err)
	}
	if len(desc) != 3 {
		t.Fatalf("docs has %d descendants, want 3", len(desc))
	}

	chain, err := Ancestors(ctx, testModel(t), pool, s.notes)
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

	if _, err := Move(ctx, testModel(t), pool, s.docs, &s.deep); !isValidation(err, "descendants") {
		t.Fatalf("moving docs under its own descendant: %v", err)
	}
	if _, err := Move(ctx, testModel(t), pool, s.docs, &s.docs); !isValidation(err, "itself") {
		t.Fatalf("moving docs into itself: %v", err)
	}
	moved, err := Move(ctx, testModel(t), pool, s.sub, nil)
	if err != nil {
		t.Fatalf("move sub to the root: %v", err)
	}
	if moved.Path != "sub" {
		t.Fatalf("moved path = %q, want sub", moved.Path)
	}
	notes, ok, err := NodeAtPath(ctx, testModel(t), pool, "sub.deep.notes_2etxt")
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

	if _, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "docs", IsDirectory: true, Permissions: ForDirectory()}); err != ErrConflict {
		t.Fatalf("creating a second root folder named docs: %v", err)
	}
	other, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "other", IsDirectory: true, Permissions: ForDirectory()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(ctx, testModel(t), pool, store, &other, NewNode{Name: "sub", IsDirectory: true, Permissions: ForDirectory()}); err != nil {
		t.Fatalf("same name under another folder should be fine: %v", err)
	}
	if _, err := Move(ctx, testModel(t), pool, s.sub, &other); err != ErrConflict {
		t.Fatalf("moving sub into a folder that already has sub: %v", err)
	}
}

func TestRenameRewritesDescendants(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	s := seedTree(t, pool, store)

	renamed, err := Rename(ctx, testModel(t), pool, store, s.sub, "renamed folder", nil, "")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if renamed.Name() != "renamed folder" {
		t.Fatalf("renamed name = %q", renamed.Name())
	}
	notes, ok, err := NodeAtPath(ctx, testModel(t), pool, "docs.renamed_20folder.deep.notes_2etxt")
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
	if err := DeleteTree(ctx, testModel(t), pool, store, s.docs); err != nil {
		t.Fatalf("DeleteTree: %v", err)
	}
	remaining, err := AllNodes(ctx, testModel(t), pool)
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
	if err := SetAccess(ctx, testModel(t), pool, s.docs, &owner, &role, ForFile(), true); err != nil {
		t.Fatalf("SetAccess: %v", err)
	}
	notes, _, err := GetNode(ctx, testModel(t), pool, s.notes.ID)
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

	name, data, err := BuildZip(ctx, testModel(t), pool, store, &s.docs)
	if err != nil {
		t.Fatalf("BuildZip: %v", err)
	}
	if name != "docs.zip" {
		t.Fatalf("zip name = %q", name)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	entries := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %q: %v", f.Name, err)
		}
		body, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %q: %v", f.Name, err)
		}
		entries[f.Name] = string(body)
	}
	for _, want := range []string{"sub/", "sub/deep/", "sub/deep/notes.txt"} {
		if _, ok := entries[want]; !ok {
			t.Fatalf("zip entries %v missing %q", entries, want)
		}
	}
	if entries["sub/deep/notes.txt"] != "hello" {
		t.Fatalf("notes.txt = %q, want hello", entries["sub/deep/notes.txt"])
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

	found, err := ListChildren(ctx, testModel(t), pool, store, nil, false, "NOTES")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name() != "notes.txt" {
		t.Fatalf("search across the tree found %d nodes", len(found))
	}
}

func TestNameSearchInsideDirectoryIsScopedToSubtree(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	m := testModel(t)
	s := seedTree(t, pool, store)
	owner := int64(1)

	other, err := Create(ctx, m, pool, store, nil, NewNode{Name: "other", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create other: %v", err)
	}
	if _, err := Create(ctx, m, pool, store, &other, NewNode{
		Name:        "notes.txt",
		Filename:    "notes.txt",
		File:        strings.NewReader("other notes"),
		Owner:       &owner,
		Permissions: ForFile(),
	}); err != nil {
		t.Fatalf("create other/notes.txt: %v", err)
	}
	otherSub, err := Create(ctx, m, pool, store, &other, NewNode{Name: "other_sub", IsDirectory: true, Owner: &owner, Permissions: ForDirectory()})
	if err != nil {
		t.Fatalf("create other_sub: %v", err)
	}
	if _, err := Create(ctx, m, pool, store, &otherSub, NewNode{
		Name:        "sub_notes.txt",
		Filename:    "sub_notes.txt",
		File:        strings.NewReader("sub notes"),
		Owner:       &owner,
		Permissions: ForFile(),
	}); err != nil {
		t.Fatalf("create other/other_sub/sub_notes.txt: %v", err)
	}

	pathsOf := func(parent *Node, query string) []string {
		t.Helper()
		nodes, err := ListChildren(ctx, m, pool, store, parent, false, query)
		if err != nil {
			t.Fatalf("ListChildren(%v, %q): %v", parent, query, err)
		}
		var out []string
		for _, n := range nodes {
			out = append(out, n.Path)
		}
		slices.Sort(out)
		return out
	}

	if got := pathsOf(&s.docs, "notes"); !slices.Equal(got, []string{s.notes.Path}) {
		t.Fatalf("search inside docs for notes = %v, want [%s]", got, s.notes.Path)
	}
	if got := pathsOf(&s.docs, "docs"); len(got) != 0 {
		t.Fatalf("search inside docs for docs = %v, want none", got)
	}
	if got := pathsOf(&s.sub, "sub"); len(got) != 0 {
		t.Fatalf("search inside sub for sub = %v, want none", got)
	}
	if got := pathsOf(&s.sub, "notes"); !slices.Equal(got, []string{s.notes.Path}) {
		t.Fatalf("search inside sub for notes = %v, want [%s]", got, s.notes.Path)
	}
	if got := pathsOf(nil, "notes"); len(got) != 3 {
		t.Fatalf("search from root for notes = %v, want 3 matches across trees", got)
	}
}

func TestNameSearchLuceneFieldAndErrors(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	seedTree(t, pool, store)

	found, err := ListChildren(ctx, testModel(t), pool, store, nil, false, "name:notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name() != "notes.txt" {
		t.Fatalf("name field search found %d nodes", len(found))
	}

	if _, err := ListChildren(ctx, testModel(t), pool, store, nil, false, "(("); !isValidation(err, "invalid search") {
		t.Fatalf("malformed query error = %v, want a validation error", err)
	}
}

func TestNameSearchExposedColumns(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	seedTree(t, pool, store)

	cases := []struct {
		query string
		want  int
	}{
		{"is_directory:true", 3},
		{"is_directory:false", 1},
		{"owner_id:1", 4},
		{"permissions:" + strconv.Itoa(int(ForFile())), 1},
		{"path:docs.sub.deep.notes_2etxt~", 1},
		{"created_at:>2000-01-01", 4},
	}
	for _, c := range cases {
		found, err := ListChildren(ctx, testModel(t), pool, store, nil, false, c.query)
		if err != nil {
			t.Fatalf("%s: %v", c.query, err)
		}
		if len(found) != c.want {
			t.Errorf("%s found %d nodes, want %d", c.query, len(found), c.want)
		}
	}

	// Columns outside the view stay unreachable.
	if _, err := ListChildren(ctx, testModel(t), pool, store, nil, false, "file_path:x"); !isValidation(err, "invalid search") {
		t.Fatalf("file_path error = %v, want a validation error", err)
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
