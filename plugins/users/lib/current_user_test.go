package lib

import (
	"context"
	"testing"
)

func TestCurrentUserPublishedOnBus(t *testing.T) {
	app := newTestApp(t)
	fn, ok := app.GetItem[func(context.Context) (int64, string, bool, bool)]("users", "current_user")
	if !ok || fn == nil {
		t.Fatal("current_user not published")
	}

	id, role, superuser, ok := fn(context.Background())
	if ok || id != 0 || role != "" || superuser {
		t.Fatalf("without a session: got id=%d role=%q superuser=%v ok=%v", id, role, superuser, ok)
	}

	ctx := withSession(context.Background(), Session{Effective: User{ID: 7, Role: RoleAdmin}})
	id, role, superuser, ok = fn(ctx)
	if !ok || id != 7 || role != RoleAdmin || superuser {
		t.Fatalf("admin session: got id=%d role=%q superuser=%v ok=%v", id, role, superuser, ok)
	}

	ctx = withSession(context.Background(), Session{Effective: User{ID: 1, Role: RoleSuperuser}})
	_, _, superuser, ok = fn(ctx)
	if !ok || !superuser {
		t.Fatalf("superuser session: superuser=%v ok=%v", superuser, ok)
	}
}
