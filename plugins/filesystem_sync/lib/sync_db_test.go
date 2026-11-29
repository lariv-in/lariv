package lib

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const testDSNEnv = "FILESYSTEM_TEST_DSN"

type localTestStore struct {
	dir string
}

func (s *localTestStore) Save(_ context.Context, r io.Reader, ext string) (string, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", err
	}
	key := "store-" + uuid.NewString() + ext
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(s.dir, key), data, 0o644); err != nil {
		return "", err
	}
	return key, nil
}

func (s *localTestStore) Open(_ context.Context, key string) (io.ReadCloser, int64, error) {
	f, err := os.Open(filepath.Join(s.dir, key))
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	return f, info.Size(), nil
}

func (s *localTestStore) Size(_ context.Context, key string) (int64, error) {
	info, err := os.Stat(filepath.Join(s.dir, key))
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (s *localTestStore) Delete(_ context.Context, key string) error {
	if key == "" {
		return nil
	}
	if err := os.Remove(filepath.Join(s.dir, key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func testModel() *pgdb.Model {
	return &pgdb.Model{
		Schema: "filesystem",
		Table:  "filesystem_nodes",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at", HasDef: true},
			&pgdb.Field[time.Time]{Column: "updated_at", HasDef: true},
			&pgdb.Field[string]{Column: "path", Expression: "path::text", Required: true},
			&pgdb.Field[bool]{Column: "is_directory", Required: true},
			&pgdb.Field[string]{Column: "file_path", HasDef: true},
			&pgdb.Field[*int64]{Column: "size_bytes"},
			&pgdb.Field[*int64]{Column: "owner_id"},
			&pgdb.Field[*string]{Column: "role"},
			&pgdb.Field[int32]{Column: "permissions", Required: true},
		},
	}
}

func setupSyncDB(t *testing.T) (*core.App, *pgxpool.Pool, *localTestStore, *int) {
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

	stmts := []string{
		`DROP SCHEMA IF EXISTS website CASCADE`,
		`DROP SCHEMA IF EXISTS filesystem CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`CREATE EXTENSION IF NOT EXISTS ltree WITH SCHEMA public`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO users.users (name) VALUES ('Ada')`,
		`CREATE SCHEMA filesystem`,
		`CREATE TABLE filesystem.filesystem_nodes (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			path public.ltree NOT NULL,
			is_directory boolean NOT NULL,
			file_path text NOT NULL DEFAULT '',
			size_bytes bigint,
			owner_id bigint REFERENCES users.users(id) ON DELETE SET NULL,
			role text,
			permissions integer NOT NULL
		)`,
		`CREATE UNIQUE INDEX filesystem_nodes_path_key ON filesystem.filesystem_nodes (path)`,
		`CREATE INDEX filesystem_nodes_path_gist ON filesystem.filesystem_nodes USING gist (path)`,
		`CREATE SCHEMA website`,
		`CREATE TABLE website.db_routes (
			id bigserial PRIMARY KEY,
			page_id bigint NOT NULL REFERENCES filesystem.filesystem_nodes(id) ON DELETE RESTRICT
		)`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}

	store := &localTestStore{dir: t.TempDir()}
	app := &core.App{}
	app.SetItem(pool, "db", "pg")
	app.SetItem(testModel(), "models", "filesystem", "node")
	app.SetItem(fsLib.GetStoreFunc(func() (fsLib.Filestore, error) { return store, nil }), "filesystem", "services", "get_store")
	notifyCount := 0
	app.SetItem(fsLib.NotifyChangeFunc(func(context.Context, fsLib.NodeChangeEvent) { notifyCount++ }), "filesystem", "services", "notify_change")
	app.SetItem(fsLib.EncodeLabelFunc(testEncode), "filesystem", "services", "encode_label")
	app.SetItem(fsLib.DecodeLabelFunc(func(l string) (string, error) { return l, nil }), "filesystem", "services", "decode_label")
	app.SetItem(fsLib.SanitizeNameFunc(testSanitize), "filesystem", "services", "sanitize_name")
	app.SetItem(fsLib.AuthorizeCreateInFunc(func(context.Context, int64, usersLib.Actor) (bool, error) { return true, nil }), "filesystem", "services", "authorize_create_in")
	app.SetItem(fsLib.AuthorizeChangeFunc(func(fsLib.Node, usersLib.Actor) bool { return true }), "filesystem", "services", "authorize_change")
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	return app, pool, store, &notifyCount
}

func TestSyncDirectoryKeepsIDsAndRespectsRestrictFK(t *testing.T) {
	app, pool, store, notifyCount := setupSyncDB(t)
	ctx := context.Background()

	var parentID int64
	if err := pool.QueryRow(ctx, `INSERT INTO filesystem.filesystem_nodes (path, is_directory, permissions) VALUES ('docs'::public.ltree, true, $1) RETURNING id`, int32(defaultDirPerms)).Scan(&parentID); err != nil {
		t.Fatal(err)
	}

	syncFn, _ := app.GetItem[SyncDirectoryFunc]("filesystem_sync", "services", "sync_directory")
	owner := int64(1)
	_, err := syncFn(ctx, []Entry{
		{Name: "keep.txt", Kind: KindFile, Content: []byte("v1")},
		{Name: "same.txt", Kind: KindFile, Content: []byte("stay")},
		{Name: "gone.txt", Kind: KindFile, Content: []byte("bye")},
		{Name: "sub", Kind: KindDirectory, Children: []Entry{
			{Name: "inner.txt", Kind: KindFile, Content: []byte("inner")},
		}},
	}, Options{ParentID: parentID, OwnerID: &owner})
	if err != nil {
		t.Fatalf("initial sync: %v", err)
	}

	var keepID, sameID, subID int64
	var sameBlob string
	if err := pool.QueryRow(ctx, `SELECT id FROM filesystem.filesystem_nodes WHERE path = 'docs.keep_2etxt'::public.ltree`).Scan(&keepID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id, file_path FROM filesystem.filesystem_nodes WHERE path = 'docs.same_2etxt'::public.ltree`).Scan(&sameID, &sameBlob); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM filesystem.filesystem_nodes WHERE path = 'docs.sub'::public.ltree`).Scan(&subID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO website.db_routes (page_id) VALUES ($1)`, keepID); err != nil {
		t.Fatal(err)
	}

	sum, err := syncFn(ctx, []Entry{
		{Name: "keep.txt", Kind: KindFile, Content: []byte("v2")},
		{Name: "same.txt", Kind: KindFile, Content: []byte("stay")},
		{Name: "fresh.txt", Kind: KindFile, Content: []byte("new")},
		{Name: "sub", Kind: KindDirectory, Children: []Entry{
			{Name: "inner.txt", Kind: KindFile, Content: []byte("inner")},
		}},
	}, Options{ParentID: parentID, OwnerID: &owner})
	if err != nil {
		t.Fatalf("merge sync failed: %v", err)
	}
	if sum.FilesUpdated != 1 || sum.FilesUnchanged != 2 || sum.FilesCreated != 1 || sum.DirsKept != 1 || sum.NodesDeleted != 1 {
		t.Fatalf("unexpected summary: %+v", sum)
	}

	var keepIDAfter, sameIDAfter, subIDAfter int64
	var keepBlobAfter, sameBlobAfter string
	if err := pool.QueryRow(ctx, `SELECT id, file_path FROM filesystem.filesystem_nodes WHERE path = 'docs.keep_2etxt'::public.ltree`).Scan(&keepIDAfter, &keepBlobAfter); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id, file_path FROM filesystem.filesystem_nodes WHERE path = 'docs.same_2etxt'::public.ltree`).Scan(&sameIDAfter, &sameBlobAfter); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM filesystem.filesystem_nodes WHERE path = 'docs.sub'::public.ltree`).Scan(&subIDAfter); err != nil {
		t.Fatal(err)
	}
	if keepIDAfter != keepID {
		t.Fatalf("keep.txt ID changed from %d to %d", keepID, keepIDAfter)
	}
	if sameIDAfter != sameID || sameBlobAfter != sameBlob {
		t.Fatalf("unchanged same.txt changed: id %d->%d blob %q->%q", sameID, sameIDAfter, sameBlob, sameBlobAfter)
	}
	if subIDAfter != subID {
		t.Fatalf("sub dir ID changed from %d to %d", subID, subIDAfter)
	}
	rc, _, err := store.Open(ctx, keepBlobAfter)
	if err != nil {
		t.Fatal(err)
	}
	gotBytes, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(gotBytes) != "v2" {
		t.Fatalf("keep.txt content = %q, want v2", gotBytes)
	}
	if *notifyCount != 2 {
		t.Fatalf("notifyCount = %d, want 2", *notifyCount)
	}

	// Deleting keep.txt (referenced by website.db_routes ON DELETE RESTRICT) must fail with SQLSTATE 23001
	// and roll back without orphan blobs.
	_, err = syncFn(ctx, []Entry{
		{Name: "extra.txt", Kind: KindFile, Content: []byte("rollback")},
	}, Options{ParentID: parentID, OwnerID: &owner})
	if err == nil {
		t.Fatal("expected FK RESTRICT error when deleting referenced keep.txt")
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23001" {
		t.Fatalf("expected SQLSTATE 23001, got %v", err)
	}
	if !strings.Contains(err.Error(), "db_routes") {
		t.Fatalf("expected error to mention db_routes, got %v", err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM filesystem.filesystem_nodes WHERE path = 'docs.extra_2etxt'::public.ltree`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rollback left extra.txt row: count=%d err=%v", count, err)
	}
}
