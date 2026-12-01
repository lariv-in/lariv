package lib

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalFilestoreRoundTrip(t *testing.T) {
	store, err := NewLocalFilestore(filepath.Join(t.TempDir(), "blobs"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key, err := store.Save(ctx, strings.NewReader("hello"), ".txt")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !strings.HasPrefix(key, "store-") || !strings.HasSuffix(key, ".txt") || key != filepath.Base(key) {
		t.Fatalf("key %q should be a bare name with the extension", key)
	}
	size, err := store.Size(ctx, key)
	if err != nil || size != 5 {
		t.Fatalf("Size = %d, %v", size, err)
	}
	body, opened, err := store.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	data, _ := io.ReadAll(body)
	_ = body.Close()
	if string(data) != "hello" || opened != 5 {
		t.Fatalf("Open read %q (%d bytes)", data, opened)
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("deleting a missing blob should not fail: %v", err)
	}
	if _, _, err := store.Open(ctx, key); !errors.Is(err, ErrMissingBlob) {
		t.Fatalf("Open after delete = %v, want ErrMissingBlob", err)
	}
}

func TestLocalFilestoreRejectsTraversalKeys(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocalFilestore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, key := range []string{"../escape", "a/b", "..", "."} {
		if _, _, err := store.Open(ctx, key); err == nil {
			t.Errorf("Open(%q) should fail", key)
		}
		if err := store.Delete(ctx, key); err == nil {
			t.Errorf("Delete(%q) should fail", key)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape")); err == nil {
		t.Fatal("a traversal key wrote outside the directory")
	}
}

func TestLocalFilestoreTreatsForeignKeysAsMissing(t *testing.T) {
	store, err := NewLocalFilestore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, key := range []string{"lariv/abc.css", "a/b"} {
		if _, _, err := store.Open(ctx, key); !errors.Is(err, ErrMissingBlob) {
			t.Errorf("Open(%q) = %v, want ErrMissingBlob", key, err)
		}
		if _, err := store.Size(ctx, key); !errors.Is(err, ErrMissingBlob) {
			t.Errorf("Size(%q) = %v, want ErrMissingBlob", key, err)
		}
	}
}

func TestSafeExtDropsSeparators(t *testing.T) {
	if safeExt("/etc") != "" || safeExt(`\x`) != "" || safeExt(".pdf") != ".pdf" {
		t.Fatal("safeExt should drop separators and keep plain extensions")
	}
}

func TestNormalizeGCSPrefix(t *testing.T) {
	cases := map[string]string{"": "lariv/", "lariv": "lariv/", "/x/": "x/", "  a/b  ": "a/b/"}
	for input, want := range cases {
		if got := normalizeGCSPrefix(input); got != want {
			t.Errorf("normalizeGCSPrefix(%q) = %q, want %q", input, got, want)
		}
	}
}

// TestStoreBuildsFromConfigDecodedAfterInstall guards the phase-order bug: the config plugin
// decodes config.toml into the pointer that Install registered, after Install has run, and
// the store must come up from that config on first use.
func TestStoreBuildsFromConfigDecodedAfterInstall(t *testing.T) {
	app := newTestApp(t)
	cfg, ok := app.GetItem[*FilesystemConfig]("config", "filesystem")
	if !ok {
		t.Fatal("config not registered")
	}
	cfg.LocalDir = filepath.Join(t.TempDir(), "late")
	store, err := StoreFromBus(app)
	if err != nil {
		t.Fatalf("StoreFromBus: %v", err)
	}
	local, ok := store.(*LocalFilestore)
	if !ok || local.dir != cfg.LocalDir {
		t.Fatalf("store = %#v, want a local store at %q", store, cfg.LocalDir)
	}
}

func TestStoreFromBusReportsBadConfig(t *testing.T) {
	app := newTestApp(t)
	cfg, _ := app.GetItem[*FilesystemConfig]("config", "filesystem")
	cfg.StorageBackend = StorageGCS
	if _, err := StoreFromBus(app); err == nil {
		t.Fatal("gcs without a bucket should be reported to the request")
	}
}

func TestNewFilestoreRejectsUnknownBackend(t *testing.T) {
	if _, err := NewFilestore(context.Background(), FilesystemConfig{StorageBackend: "s3"}); err == nil {
		t.Fatal("an unknown backend should fail")
	}
	if _, err := NewFilestore(context.Background(), FilesystemConfig{StorageBackend: StorageGCS}); err == nil {
		t.Fatal("gcs without a bucket should fail")
	}
}
