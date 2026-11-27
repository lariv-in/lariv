package lib

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

func TestAfterHooksMissing(t *testing.T) {
	app := &core.App{}
	hooks, err := AfterHooks(app)
	if err != nil {
		t.Fatalf("AfterHooks: %v", err)
	}
	if len(hooks) != 0 {
		t.Fatalf("got %d hooks, want 0", len(hooks))
	}
}

func TestAddAfterValidation(t *testing.T) {
	app := &core.App{}
	noop := func(context.Context, *pgxpool.Pool) error { return nil }
	if err := AddAfter(app, "", noop); err == nil {
		t.Fatal("expected error for empty key")
	}
	if err := AddAfter(app, "logging", nil); err == nil {
		t.Fatal("expected error for nil hook")
	}
}

func TestAfterHooksOrderingAndOverwrite(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]any{}, BusNamespace, AfterHooksKey)

	var order []string
	if err := AddAfter(app, "z", func(context.Context, *pgxpool.Pool) error {
		order = append(order, "z1")
		return nil
	}); err != nil {
		t.Fatalf("register z: %v", err)
	}
	if err := AddAfter(app, "a", func(context.Context, *pgxpool.Pool) error {
		order = append(order, "a")
		return nil
	}); err != nil {
		t.Fatalf("register a: %v", err)
	}
	if err := AddAfter(app, "z", func(context.Context, *pgxpool.Pool) error {
		order = append(order, "z2")
		return nil
	}); err != nil {
		t.Fatalf("overwrite z: %v", err)
	}

	hooks, err := AfterHooks(app)
	if err != nil {
		t.Fatalf("AfterHooks: %v", err)
	}
	if len(hooks) != 2 {
		t.Fatalf("got %d hooks, want 2", len(hooks))
	}
	for _, hook := range hooks {
		if err := hook(context.Background(), nil); err != nil {
			t.Fatalf("hook call: %v", err)
		}
	}
	if len(order) != 2 || order[0] != "a" || order[1] != "z2" {
		t.Fatalf("got order %v, want [a z2]", order)
	}
}

func TestAfterHooksInvalidType(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]any{"bad": 123}, BusNamespace, AfterHooksKey)
	if _, err := AfterHooks(app); err == nil {
		t.Fatal("expected error for invalid hook type")
	}
}
