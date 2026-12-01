package lib

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestEnsureDirectoryServiceIsPublished(t *testing.T) {
	app := newTestApp(t)
	if fn, ok := app.GetItem[EnsureDirectoryFunc]("filesystem", "services", "ensure_directory"); !ok || fn == nil {
		t.Fatal("filesystem.services.ensure_directory missing or wrong type")
	}
}

// ensure_directory creates a nested path once, reuses it on later calls, gives only new folders
// the owner and role, and refuses empty paths and paths that run through a file.
func TestEnsureDirectoryServiceCreatesNestedIdempotently(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	app, store := newDBApp(t, pool)
	ensure, ok := app.GetItem[EnsureDirectoryFunc]("filesystem", "services", "ensure_directory")
	if !ok || ensure == nil {
		t.Fatal("ensure_directory service missing")
	}
	var changed []int64
	app.SetItem(OnNodeChangeFunc(func(_ context.Context, ev NodeChangeEvent) {
		changed = append(changed, ev.NodeID)
	}), "filesystem", "on_change", "test")

	owner := int64(1)
	role := "admin"
	first, err := ensure(ctx, []string{"sites", "alpha", "docs"}, &owner, &role)
	if err != nil {
		t.Fatalf("nested ensure: %v", err)
	}
	if first.SlashPath != "/sites/alpha/docs" || !first.IsDirectory || first.Name != "docs" {
		t.Fatalf("nested ensure = %+v", first)
	}
	if len(changed) != 3 {
		t.Fatalf("on_change fired for %v, want 3 created folders", changed)
	}

	again, err := ensure(ctx, []string{"sites", "alpha", "docs"}, nil, nil)
	if err != nil {
		t.Fatalf("repeat ensure: %v", err)
	}
	if again.ID != first.ID {
		t.Fatalf("repeat ensure id = %d, want %d", again.ID, first.ID)
	}
	if len(changed) != 3 {
		t.Fatalf("repeat ensure fired on_change again: %v", changed)
	}

	shallow, err := ensure(ctx, []string{"", "sites", "alpha"}, nil, nil)
	if err != nil {
		t.Fatalf("shallow ensure: %v", err)
	}
	if shallow.SlashPath != "/sites/alpha" || shallow.ID == first.ID {
		t.Fatalf("shallow ensure = %+v", shallow)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM filesystem.filesystem_nodes WHERE is_directory`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("%d directories after repeats, want 3", count)
	}

	m := testModel(t)
	node, ok2, err := GetNode(ctx, m, pool, first.ID)
	if err != nil || !ok2 {
		t.Fatalf("GetNode: %v %v", ok2, err)
	}
	if node.OwnerID == nil || *node.OwnerID != owner || node.Role == nil || *node.Role != role {
		t.Fatalf("new folder owner/role = %v/%v, want %d/%s", node.OwnerID, node.Role, owner, role)
	}

	if _, err := ensure(ctx, nil, nil, nil); !isValidation(err, "segment") {
		t.Fatalf("empty ensure err = %v, want validation error", err)
	}
	if _, err := ensure(ctx, []string{" ", ""}, nil, nil); !isValidation(err, "segment") {
		t.Fatalf("blank ensure err = %v, want validation error", err)
	}

	sitesNode, _, _ := GetNode(ctx, m, pool, shallow.ID)
	if _, err := Create(ctx, m, pool, store, &sitesNode, NewNode{Name: "report.txt", Filename: "report.txt", File: strings.NewReader("x"), Permissions: ForFile()}); err != nil {
		t.Fatalf("create file: %v", err)
	}
	if _, err := ensure(ctx, []string{"sites", "alpha", "report.txt", "inner"}, nil, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("ensure through file err = %v, want ErrConflict", err)
	}
}
