package lib

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
)

func TestPrepareConnHooksMissing(t *testing.T) {
	app := &core.App{}
	hooks, err := PrepareConnHooks(app)
	if err != nil {
		t.Fatalf("PrepareConnHooks: %v", err)
	}
	if len(hooks) != 0 {
		t.Fatalf("got %d hooks, want 0", len(hooks))
	}
}

func TestRegisterPrepareConnValidation(t *testing.T) {
	app := &core.App{}
	noop := func(context.Context, *pgx.Conn) (bool, error) { return true, nil }
	if err := RegisterPrepareConn(app, "", noop); err == nil {
		t.Fatal("expected error for empty key")
	}
	if err := RegisterPrepareConn(app, "logging", nil); err == nil {
		t.Fatal("expected error for nil hook")
	}
}

func TestPrepareConnHooksOrderingAndOverwrite(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]any{}, BusNamespace, PrepareConnKey)

	var order []string
	if err := RegisterPrepareConn(app, "b", func(context.Context, *pgx.Conn) (bool, error) {
		order = append(order, "b1")
		return true, nil
	}); err != nil {
		t.Fatalf("register b: %v", err)
	}
	if err := RegisterPrepareConn(app, "a", func(context.Context, *pgx.Conn) (bool, error) {
		order = append(order, "a")
		return true, nil
	}); err != nil {
		t.Fatalf("register a: %v", err)
	}
	if err := RegisterPrepareConn(app, "b", func(context.Context, *pgx.Conn) (bool, error) {
		order = append(order, "b2")
		return true, nil
	}); err != nil {
		t.Fatalf("overwrite b: %v", err)
	}

	hooks, err := PrepareConnHooks(app)
	if err != nil {
		t.Fatalf("PrepareConnHooks: %v", err)
	}
	if len(hooks) != 2 {
		t.Fatalf("got %d hooks, want 2", len(hooks))
	}
	for _, hook := range hooks {
		if _, err := hook(context.Background(), nil); err != nil {
			t.Fatalf("hook call: %v", err)
		}
	}
	if len(order) != 2 || order[0] != "a" || order[1] != "b2" {
		t.Fatalf("got order %v, want [a b2]", order)
	}
}

func TestPrepareConnHooksInvalidType(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]any{"bad": "not a func"}, BusNamespace, PrepareConnKey)
	if _, err := PrepareConnHooks(app); err == nil {
		t.Fatal("expected error for invalid hook type")
	}
}
