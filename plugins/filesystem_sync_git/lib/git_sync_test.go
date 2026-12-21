package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	git "github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/lariv-in/lariv/core"
	fssync "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestValidateHelpers(t *testing.T) {
	oid := "0123456789abcdef0123456789abcdef01234567"
	if got, err := NormalizeIdentifier(oid); err != nil || got != oid {
		t.Fatalf("NormalizeIdentifier(oid) = %q, %v", got, err)
	}
	if got, err := NormalizeIdentifier("main"); err != nil || got != "main" {
		t.Fatalf("NormalizeIdentifier(main) = %q, %v", got, err)
	}
	if got, err := NormalizeIdentifier("refs/tags/v1"); err != nil || got != "refs/tags/v1" {
		t.Fatalf("NormalizeIdentifier(refs/tags/v1) = %q, %v", got, err)
	}
	for _, bad := range []string{"", "refs/heads/../main", "/tmp/repo", "bad ref", "foo.lock"} {
		if _, err := NormalizeIdentifier(bad); err == nil {
			t.Errorf("expected error for identifier %q", bad)
		}
	}
	for _, bad := range []string{"/abs", "../up", "a\\b"} {
		if _, err := NormalizeSubpath(bad); err == nil {
			t.Errorf("expected error for subpath %q", bad)
		}
	}
	resolved := "abc"
	if ShouldMerge(false, &resolved, resolved) {
		t.Error("expected skip when commit matches and force=false")
	}
	if !ShouldMerge(true, &resolved, resolved) {
		t.Error("expected merge when force=true")
	}
	other := "def"
	if !ShouldMerge(false, &other, resolved) {
		t.Error("expected merge when commit differs")
	}
	if !ShouldMerge(false, nil, resolved) {
		t.Error("expected merge when lastSynced is nil")
	}
}

func makeSampleGitRepo(t *testing.T) (string, plumbing.Hash) {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("readme"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatalf("mkdir src: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "note.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf("Worktree: %v", err)
	}
	if _, err := wt.Add("."); err != nil {
		t.Fatalf("Add: %v", err)
	}
	commit, err := wt.Commit("init", &git.CommitOptions{
		Author: &object.Signature{Name: "Lariv", Email: "lariv@example.com", When: time.Unix(0, 0)},
	})
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := repo.Storer.SetReference(plumbing.NewHashReference("refs/heads/main", commit)); err != nil {
		t.Fatalf("SetReference main: %v", err)
	}
	if _, err := repo.CreateTag("v1", commit, &git.CreateTagOptions{
		Tagger:  &object.Signature{Name: "Lariv", Email: "lariv@example.com", When: time.Unix(0, 0)},
		Message: "v1 release",
	}); err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	return dir, commit
}

func TestFetchEntriesPureGo(t *testing.T) {
	dir, commit := makeSampleGitRepo(t)
	ctx := context.Background()
	wantCommit := commit.String()

	for _, ident := range []string{wantCommit, "main", "refs/heads/main", "v1", "refs/tags/v1"} {
		fetched, err := FetchEntries(ctx, dir, ident, "src")
		if err != nil {
			t.Fatalf("FetchEntries(%q): %v", ident, err)
		}
		if fetched.CommitID != wantCommit {
			t.Fatalf("ident %q: got commit %s, want %s", ident, fetched.CommitID, wantCommit)
		}
		if len(fetched.Entries) != 1 || fetched.Entries[0].Name != "note.txt" || fetched.Entries[0].Kind != fssync.KindFile || string(fetched.Entries[0].Content) != "nested" {
			t.Fatalf("ident %q: unexpected entries %+v", ident, fetched.Entries)
		}
	}

	if _, err := FetchEntries(ctx, dir, "main", "missing"); err == nil {
		t.Error("expected error for missing subpath")
	}
}

func TestGitSyncAuthorizationAndModal(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(&map[string]any{}, "filesystem", "sidebar_items")
	app.SetItem(&map[string]any{}, "filesystem", "detail_actions")
	webcomponents.SeedTopbarButtons(app)
	webcomponents.SeedHeadNodes(app)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := codemirrorlib.RegisterComponents(app); err != nil {
		t.Fatalf("RegisterCodemirror: %v", err)
	}
	if err := usersLib.InstallRoleCatalog(app); err != nil {
		t.Fatalf("InstallRoleCatalog: %v", err)
	}
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	role := usersLib.RoleUnassigned
	super := false
	app.SetItem(func(context.Context) (int64, string, bool, bool) { return 1, role, super, true }, "users", "current_user")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	resolve := func(key string) http.Handler {
		t.Helper()
		rt, err := (*routes)[key](app)
		if err != nil {
			t.Fatalf("resolve %q: %v", key, err)
		}
		return rt.Handler
	}

	rec := httptest.NewRecorder()
	resolve("GET /dashboard/filesystem/git-sync").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard/filesystem/git-sync", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-superuser status = %d, want 403", rec.Code)
	}

	role, super = usersLib.RoleSuperuser, true
	recPartial := httptest.NewRecorder()
	resolve("GET /partials/dashboard/filesystem/git-sync/create").ServeHTTP(recPartial, httptest.NewRequest(http.MethodGet, "/partials/dashboard/filesystem/git-sync/create", nil))
	if recPartial.Code != http.StatusOK || !strings.Contains(recPartial.Body.String(), "<lariv-modal") {
		t.Fatalf("expected 200 modal partial, got %d: %s", recPartial.Code, recPartial.Body.String())
	}
	if strings.Contains(recPartial.Body.String(), "<svg") {
		t.Error("must not contain inline <svg>")
	}
}
