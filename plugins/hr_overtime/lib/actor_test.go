package lib

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/lariv-in/lariv/core"
)

func TestActorInfoDistinguishesSuperuserFromSessionOK(t *testing.T) {
	app := &core.App{}
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 42, "employee", false, true
	}, "users", "current_user")

	id, isSuper := actorInfo(app, httptest.NewRequest("GET", "/", nil))
	if id != 42 || isSuper {
		t.Fatalf("non-superuser: got id=%d isSuper=%v, want id=42 isSuper=false", id, isSuper)
	}

	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 1, "superuser", true, true
	}, "users", "current_user")

	id, isSuper = actorInfo(app, httptest.NewRequest("GET", "/", nil))
	if id != 1 || !isSuper {
		t.Fatalf("superuser: got id=%d isSuper=%v, want id=1 isSuper=true", id, isSuper)
	}
}
