package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/spf13/cobra"
)

func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httpserverlib.Route]{}, "routes")
	app.SetItem(&map[string]httpserverlib.HTMLFrag{}, "html_frags")
	app.SetItem(&map[string]any{}, "users", "login_links")
	webcomponentslib.SeedHeadNodes(app)
	return app
}

func mountStub(t *testing.T, app *core.App, owner, name, method, path string, h http.HandlerFunc) {
	t.Helper()
	if _, err := httpserverlib.Mount(app, owner, name, method, path, func(*core.App) (http.Handler, error) {
		return h, nil
	}); err != nil {
		t.Fatalf("mount %s.%s: %v", owner, name, err)
	}
}

func TestGetPluginMetadataAndDependencies(t *testing.T) {
	t.Parallel()
	plugin := GetPlugin()
	if plugin.Name != "lariv.demo_common" {
		t.Fatalf("plugin name = %q, want lariv.demo_common", plugin.Name)
	}
	if err := core.ValidatePluginFingerprints(httpserverlib.GetPlugin(), webcomponentslib.GetPlugin(), userslib.GetPlugin(), plugin); err != nil {
		t.Fatalf("ValidatePluginFingerprints: %v", err)
	}
	if err := core.ValidatePhaseFingerprints(plugin.Register...); err != nil {
		t.Fatalf("ValidatePhaseFingerprints: %v", err)
	}
	if len(plugin.Register) != 1 {
		t.Fatalf("len(Register) = %d, want 1", len(plugin.Register))
	}
	if len(plugin.Dependencies) != 3 {
		t.Fatalf("len(Dependencies) = %d, want 3", len(plugin.Dependencies))
	}
}

func TestInstallRequiresDependencies(t *testing.T) {
	t.Parallel()

	app := &core.App{}
	app.SetItem(&map[string]httpserverlib.HTMLFrag{}, "html_frags")
	webcomponentslib.SeedHeadNodes(app)
	if err := Install(app); err == nil {
		t.Fatal("expected error when users.login_links is missing")
	}

	app = &core.App{}
	app.SetItem(&map[string]any{}, "users", "login_links")
	webcomponentslib.SeedHeadNodes(app)
	if err := Install(app); err == nil {
		t.Fatal("expected error when html_frags is missing")
	}

	app = &core.App{}
	app.SetItem(&map[string]httpserverlib.HTMLFrag{}, "html_frags")
	app.SetItem(&map[string]any{}, "users", "login_links")
	if err := Install(app); err == nil {
		t.Fatal("expected error when head_nodes is missing")
	}
}

func TestInstallRegistersLoginPrefillAndRendersScript(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	if err := (RegisterPhase{}).Begin(app); err != nil {
		t.Fatalf("RegisterPhase.Begin: %v", err)
	}

	links, ok := app.GetItem[*map[string]any]("users", "login_links")
	if !ok || links == nil {
		t.Fatal("users.login_links missing")
	}
	if got := (*links)[FragLoginPrefill]; got != FragLoginPrefill {
		t.Fatalf("users.login_links[%q] = %v, want %q", FragLoginPrefill, got, FragLoginPrefill)
	}

	reg, err := httpserverlib.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	frag, ok := reg[FragLoginPrefill]
	if !ok || frag == nil {
		t.Fatalf("fragment %q not registered", FragLoginPrefill)
	}

	var plain bytes.Buffer
	if err := frag.Render(app, context.Background()).Render(context.Background(), &plain); err != nil {
		t.Fatalf("render plain: %v", err)
	}
	out := plain.String()
	for _, want := range []string{
		"<script>",
		"</script>",
		"URLSearchParams(window.location.search)",
		`["email","password"]`,
		`closest("lariv-form")`,
		`setAttribute("value",val)`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered script missing %q: %s", want, out)
		}
	}

	nonceCtx := templ.WithNonce(context.Background(), `abc"123`)
	var withNonce bytes.Buffer
	if err := frag.Render(app, nonceCtx).Render(nonceCtx, &withNonce); err != nil {
		t.Fatalf("render with nonce: %v", err)
	}
	if !strings.HasPrefix(withNonce.String(), `<script nonce="abc&#34;123">`) {
		t.Fatalf("expected escaped nonce attribute, got %s", withNonce.String())
	}

	if err := (RegisterPhase{}).End(app); err != nil {
		t.Fatalf("RegisterPhase.End: %v", err)
	}
}

func TestLoginQueryHeadNodeRendersScriptWithRelocatedLoginPath(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	mountStub(t, app, "users", "login", http.MethodGet, "/users/login", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := httpserverlib.RelocateOwner(app, "users", "/dashboard"); err != nil {
		t.Fatalf("RelocateOwner: %v", err)
	}

	got, err := webcomponentslib.RenderHeadNodes(app, context.Background())
	if err != nil {
		t.Fatalf("RenderHeadNodes: %v", err)
	}
	for _, want := range []string{
		`<script>`,
		`const loginPath="/dashboard/users/login";`,
		`addEventListener("click"`,
		`window.location.pathname===loginPath`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("head node missing %q: %s", want, got)
		}
	}

	nonceCtx := templ.WithNonce(context.Background(), "head-nonce")
	withNonce, err := webcomponentslib.RenderHeadNodes(app, nonceCtx)
	if err != nil {
		t.Fatalf("RenderHeadNodes with nonce: %v", err)
	}
	if !strings.HasPrefix(withNonce, `<script nonce="head-nonce">`) {
		t.Fatalf("expected nonce on head script, got %s", withNonce)
	}
}

func TestWrapRoutesForLoginRedirectPreservesQueryParams(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	mountStub(t, app, "users", "login", http.MethodGet, "/users/login", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/other")
		w.WriteHeader(http.StatusSeeOther)
	})
	mountStub(t, app, "app", "dashboard", http.MethodGet, "/dashboard", func(w http.ResponseWriter, _ *http.Request) {
		http.Redirect(w, &http.Request{URL: &url.URL{Path: "/dashboard"}}, "/users/login", http.StatusSeeOther)
	})
	mountStub(t, app, "app", "existing_param", http.MethodGet, "/existing", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/users/login?email=explicit%40example.com#form")
		w.WriteHeader(http.StatusSeeOther)
	})
	mountStub(t, app, "app", "other_redirect", http.MethodGet, "/other", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/somewhere")
		w.WriteHeader(http.StatusSeeOther)
	})
	mountStub(t, app, "app", "external_redirect", http.MethodGet, "/external", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://evil.example/users/login")
		w.WriteHeader(http.StatusSeeOther)
	})
	mountStub(t, app, "app", "proto_relative", http.MethodGet, "/proto", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "//users/login")
		w.WriteHeader(http.StatusSeeOther)
	})
	mountStub(t, app, "app", "ok_page", http.MethodGet, "/ok", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	if err := WrapRoutesForLoginRedirect(app); err != nil {
		t.Fatalf("WrapRoutesForLoginRedirect: %v", err)
	}

	routes, _ := app.GetItem[*map[string]core.AppGetter[httpserverlib.Route]]("routes")
	mux := http.NewServeMux()
	for _, getter := range *routes {
		route, err := getter(app)
		if err != nil {
			t.Fatalf("resolve route: %v", err)
		}
		mux.Handle(route.String(), route.Handler)
	}

	tests := []struct {
		name         string
		target       string
		wantCode     int
		wantLocation string
	}{
		{
			name:         "preserves all query params on redirect to login",
			target:       "/dashboard?email=admin%40example.com&password=secret&tag=a&tag=b",
			wantCode:     http.StatusSeeOther,
			wantLocation: "/users/login?email=admin%40example.com&password=secret&tag=a&tag=b",
		},
		{
			name:         "preserves explicit target query params and fragment",
			target:       "/existing?email=ignored%40example.com&password=secret&tag=a&tag=b",
			wantCode:     http.StatusSeeOther,
			wantLocation: "/users/login?email=explicit%40example.com&password=secret&tag=a&tag=b#form",
		},
		{
			name:         "leaves redirects to non-login pages untouched",
			target:       "/other?email=admin%40example.com",
			wantCode:     http.StatusSeeOther,
			wantLocation: "/somewhere",
		},
		{
			name:         "leaves login page redirects untouched",
			target:       "/users/login?email=admin%40example.com",
			wantCode:     http.StatusSeeOther,
			wantLocation: "/other",
		},
		{
			name:         "leaves external redirects untouched",
			target:       "/external?password=secret",
			wantCode:     http.StatusSeeOther,
			wantLocation: "https://evil.example/users/login",
		},
		{
			name:         "leaves protocol-relative redirects untouched",
			target:       "/proto?password=secret",
			wantCode:     http.StatusSeeOther,
			wantLocation: "//users/login",
		},
		{
			name:     "passes through 200 responses untouched",
			target:   "/ok?email=admin%40example.com",
			wantCode: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}
			if got := rec.Header().Get("Location"); got != tc.wantLocation {
				t.Fatalf("Location = %q, want %q", got, tc.wantLocation)
			}
		})
	}
}

func TestInstallWrapsServeCommandAndRespectsRelocation(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	var called bool
	serveCmd := &cobra.Command{
		Use: "serve",
		RunE: func(_ *cobra.Command, _ []string) error {
			called = true
			return nil
		},
	}
	cmds := map[string]*cobra.Command{"serve": serveCmd}
	app.SetItem(&cmds, "commands")

	mountStub(t, app, "users", "login", http.MethodGet, "/users/login", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mountStub(t, app, "app", "home", http.MethodGet, "/{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/dashboard/users/login")
		w.WriteHeader(http.StatusSeeOther)
	})

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	// Relocate after demo_common.Install, matching arbitrary plugin ordering.
	if err := httpserverlib.RelocateOwner(app, "users", "/dashboard"); err != nil {
		t.Fatalf("RelocateOwner: %v", err)
	}

	if err := serveCmd.RunE(serveCmd, nil); err != nil {
		t.Fatalf("serveCmd.RunE: %v", err)
	}
	if !called {
		t.Fatal("original serve RunE was not called")
	}

	routes, _ := app.GetItem[*map[string]core.AppGetter[httpserverlib.Route]]("routes")
	route, err := (*routes)["GET /{$}"](app)
	if err != nil {
		t.Fatalf("resolve GET /{$}: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/?email=demo%40example.com&password=pw", nil)
	route.Handler.ServeHTTP(rec, req)
	if got, want := rec.Header().Get("Location"), "/dashboard/users/login?email=demo%40example.com&password=pw"; got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}
}

func TestInstallRejectsDuplicateRegistration(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	if err := Install(app); err != nil {
		t.Fatalf("first Install: %v", err)
	}
	if err := Install(app); err == nil {
		t.Fatal("expected error on duplicate Install")
	}
}
