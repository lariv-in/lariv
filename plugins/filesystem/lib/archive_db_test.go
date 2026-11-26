package lib

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// childrenByPath returns the descendants of parent keyed by their path relative to parent.
func childrenByPath(t *testing.T, pool *pgxpool.Pool, parent Node) map[string]Node {
	t.Helper()
	nodes, err := Descendants(context.Background(), testModel(t), pool, parent)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		rel, err := pathSuffix(n.Path, parent.Depth())
		if err != nil {
			t.Fatal(err)
		}
		out[rel] = n
	}
	return out
}

func TestArchiveImportAppliesOwnerModesAndTelemetry(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	parent, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "target", IsDirectory: true, Permissions: ForDirectory()})
	if err != nil {
		t.Fatal(err)
	}
	archive := zipBytes(t, []zipItem{
		{name: "docs/"}, // non-unix folder, so the default applies
		{name: "docs/a.txt", mode: 0o640, body: "hello"},
		{name: "docs/run.sh", mode: 0o755, body: "echo"},
		{name: "docs/loose.txt", body: "x"}, // non-unix file, so the default applies
	})

	owner := int64(2) // Grace, from setupDB
	var events []archiveProgress
	result, err := ReplaceChildrenFromArchive(ctx, testModel(t), pool, store, &parent, "docs.zip", archive, &owner, nil,
		func(ev archiveProgress) { events = append(events, ev) })
	if err != nil {
		t.Fatalf("import: %v", err)
	}

	if result.Format == "" {
		t.Fatal("result should name the detected format")
	}
	if result.Telemetry.ExtractedFiles != 3 {
		t.Fatalf("telemetry files = %d, want 3", result.Telemetry.ExtractedFiles)
	}

	kids := childrenByPath(t, pool, parent)
	want := map[string]Permissions{
		"docs":           ForDirectory(),
		"docs/a.txt":     UserRead | UserWrite | RoleRead,
		"docs/run.sh":    UserRead | UserWrite | UserExecute | RoleRead | RoleExecute | OtherRead | OtherExec,
		"docs/loose.txt": ForFile(),
	}
	if len(kids) != len(want) {
		t.Fatalf("children = %d, want %d: %v", len(kids), len(want), kids)
	}
	for rel, perms := range want {
		node, ok := kids[rel]
		if !ok {
			t.Fatalf("missing %s", rel)
		}
		if node.Permissions != perms {
			t.Errorf("%s perms = %b, want %b", rel, node.Permissions, perms)
		}
		if node.OwnerID == nil || *node.OwnerID != owner {
			t.Errorf("%s owner = %v, want %d", rel, node.OwnerID, owner)
		}
	}

	if len(events) == 0 {
		t.Fatal("no progress events were published")
	}
	last := events[len(events)-1]
	if last.Phase != phaseDone || last.Telemetry == nil {
		t.Fatalf("last event = %+v, want done with telemetry", last)
	}
	if events[0].Phase != phaseExtracting {
		t.Fatalf("first event = %+v, want extracting", events[0])
	}
}

func TestBareCompressedUploadKeepsItsName(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	_, store := newDBApp(t, pool)
	parent, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "target", IsDirectory: true, Permissions: ForDirectory()})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := io.WriteString(gz, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := ReplaceChildrenFromArchive(ctx, testModel(t), pool, store, &parent, "notes.txt.gz", buf.Bytes(), nil, nil, nil); err != nil {
		t.Fatalf("import: %v", err)
	}
	kids := childrenByPath(t, pool, parent)
	node, ok := kids["notes.txt"]
	if !ok || len(kids) != 1 {
		t.Fatalf("children = %v, want one notes.txt", kids)
	}
	body, _, err := store.Open(ctx, node.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Fatalf("content = %q, want hello", data)
	}
}

func TestFailedImportLeavesNoBlobsOrRows(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewLocalFilestore(dir)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := Create(ctx, testModel(t), pool, store, nil, NewNode{Name: "target", IsDirectory: true, Permissions: ForDirectory()})
	if err != nil {
		t.Fatal(err)
	}
	// The first copy of a.txt is stored before the duplicate fails the import.
	archive := zipBytes(t, []zipItem{
		{name: "a.txt", body: "one"},
		{name: "a.txt", body: "two"},
	})
	if _, err := ReplaceChildrenFromArchive(ctx, testModel(t), pool, store, &folder, "dup.zip", archive, nil, nil, nil); err == nil {
		t.Fatal("duplicate names should fail the import")
	}
	if kids := childrenByPath(t, pool, folder); len(kids) != 0 {
		t.Fatalf("failed import left rows: %v", kids)
	}
	var files []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("failed import left blobs behind: %v", files)
	}
}
