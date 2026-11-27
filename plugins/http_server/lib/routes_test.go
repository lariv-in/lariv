package lib

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lariv-in/lariv/core"
)

func TestMountAndReplace(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[Route]{}
	app.SetItem(&routes, "routes")

	h1 := func(*core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("first"))
		}), nil
	}
	h2 := func(*core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("second"))
		}), nil
	}

	key, err := Mount(app, "dashboard", "home", http.MethodGet, "/{$}", h1)
	if err != nil {
		t.Fatalf("Mount failed: %v", err)
	}
	if _, err := Mount(app, "other", "home", http.MethodGet, "/{$}", h2); err == nil {
		t.Fatal("expected duplicate Mount to fail")
	}

	repKey, err := Replace(app, "website", "home", http.MethodGet, "/{$}", h2)
	if err != nil {
		t.Fatalf("Replace failed: %v", err)
	}
	if repKey != key {
		t.Fatalf("Replace key = %q, want %q", repKey, key)
	}

	gotPath, err := Path(app, "website", "home")
	if err != nil {
		t.Fatalf("Path(website, home) failed: %v", err)
	}
	if gotPath != "/{$}" {
		t.Fatalf("Path = %q, want /{$}", gotPath)
	}

	getter := routes[key]
	route, err := getter(app)
	if err != nil {
		t.Fatalf("route getter failed: %v", err)
	}
	rec := httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Body.String() != "second" {
		t.Fatalf("handler wrote %q, want %q", rec.Body.String(), "second")
	}
}

func TestRelocateOwnerPreservesPartialPrefix(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[Route]{}
	app.SetItem(&routes, "routes")

	h := func(*core.App) (http.Handler, error) {
		return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), nil
	}
	if _, err := Mount(app, "users", "list", http.MethodGet, "/users", h); err != nil {
		t.Fatalf("Mount list: %v", err)
	}
	if _, err := Mount(app, "users", "list_partial", http.MethodGet, PartialPath("/users"), h); err != nil {
		t.Fatalf("Mount list_partial: %v", err)
	}
	if _, err := Mount(app, "users", "list_nav", http.MethodGet, NavPath("/users"), h); err != nil {
		t.Fatalf("Mount list_nav: %v", err)
	}
	if err := RelocateOwner(app, "users", "/dashboard"); err != nil {
		t.Fatalf("RelocateOwner: %v", err)
	}

	gotDoc, err := Path(app, "users", "list")
	if err != nil || gotDoc != "/dashboard/users" {
		t.Fatalf("Path(users, list) = (%q, %v), want /dashboard/users", gotDoc, err)
	}
	gotPartial, err := Path(app, "users", "list_partial")
	if err != nil || gotPartial != "/partials/dashboard/users" {
		t.Fatalf("Path(users, list_partial) = (%q, %v), want /partials/dashboard/users", gotPartial, err)
	}
	gotNav, err := Path(app, "users", "list_nav")
	if err != nil || gotNav != "/nav/dashboard/users" {
		t.Fatalf("Path(users, list_nav) = (%q, %v), want /nav/dashboard/users", gotNav, err)
	}
}
