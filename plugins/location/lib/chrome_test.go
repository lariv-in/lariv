package lib

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestSignedInTopbarRendersPermissionButton(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, func(context.Context) (int64, string, bool, bool) {
		return 7, "admin", false, true
	})
	out := renderTopbar(t, app)
	if !strings.Contains(out, `<lariv-button icon="map-pin" aria-label="Enable location" title="Enable location" shape="square" size="sm" hidden data-lariv-location-button></lariv-button>`) {
		t.Fatalf("signed-in topbar missing permission button:\n%s", out)
	}
	if strings.Contains(out, "<button") {
		t.Fatalf("permission control must be a lariv component, not a button tag:\n%s", out)
	}
	if !strings.Contains(out, `lariv-runtime.js?v=`) || !strings.Contains(out, `"lariv-location-init"`) {
		t.Fatalf("document missing runtime script or component version:\n%s", out)
	}
	if !strings.Contains(out, `/web-components/lariv-location-init.js?v=`) {
		t.Fatalf("signed-in topbar missing location init script:\n%s", out)
	}
}

func TestGuestTopbarOmitsPermissionButton(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, func(context.Context) (int64, string, bool, bool) {
		return 0, "", false, false
	})
	out := renderTopbar(t, app)
	if strings.Contains(out, "data-lariv-location-button") {
		t.Fatalf("guest topbar included the permission button:\n%s", out)
	}
}

func TestPermissionButtonRequestsFineAndCoarseLocation(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, func(context.Context) (int64, string, bool, bool) {
		return 1, "admin", false, true
	})
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	source := reg[locationInitTag].Source
	for _, want := range []string{
		`[data-lariv-location-button]`,
		"enableHighAccuracy: false",
		"enableHighAccuracy: true",
		"navigator.geolocation.getCurrentPosition",
		"lariv:location-permission",
		"coarse",
		"fine",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("script source missing %q", want)
		}
	}
}

func newTestApp(t *testing.T, currentUser func(context.Context) (int64, string, bool, bool)) *core.App {
	t.Helper()
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	webcomponents.SeedHeadNodes(app)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	app.SetItem(currentUser, "users", "current_user")
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func renderTopbar(t *testing.T, app *core.App) string {
	t.Helper()
	page := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, `<!DOCTYPE html><html><head><meta charset="utf-8"><title>Page</title>`); err != nil {
			return err
		}
		if err := webcomponents.Slot().Render(ctx, w); err != nil {
			return err
		}
		if _, err := io.WriteString(w, `</head><body>`); err != nil {
			return err
		}
		if err := webcomponents.TopbarButtons(app).Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, `</body></html>`)
		return err
	})
	ctx := httplib.ContextWithApp(context.Background(), app)
	var buf bytes.Buffer
	if err := page.Render(ctx, &buf); err != nil {
		t.Fatalf("page.Render: %v", err)
	}
	return buf.String()
}
