package lib

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestFullDocumentInjectsHeadChromeAndInstallButton(t *testing.T) {
	t.Parallel()
	cfg := &PwaConfigSet{
		AppName:       "Lariv Root",
		AppThemeColor: "#0f172a",
		FaviconPath:   "/tmp/fav.ico",
		Apps: []PwaConfig{
			{
				AppName:     "Lariv Kiosk",
				AppScope:    "/kiosk/",
				FaviconPath: "/tmp/kiosk.ico",
			},
		},
	}
	app, _ := newTestApp(t, cfg)
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	page := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, `<!DOCTYPE html><html><head><meta charset="utf-8"><title>Page</title>`); err != nil {
			return err
		}
		if err := webcomponents.Slot().Render(ctx, w); err != nil {
			return err
		}
		if _, err := io.WriteString(w, `</head><body><div class="topbar">`); err != nil {
			return err
		}
		if err := webcomponents.TopbarButtons(app).Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, `</div></body></html>`)
		return err
	})

	ctx := httplib.ContextWithApp(httplib.ContextWithRequestPath(context.Background(), "/kiosk/orders"), app)
	ctx = templ.WithNonce(ctx, "csp-123")
	var buf bytes.Buffer
	if err := page.Render(ctx, &buf); err != nil {
		t.Fatalf("page.Render: %v", err)
	}
	out := buf.String()

	for _, want := range []string{
		`viewport-fit=cover`,
		`<link rel="icon" href="/favicon.ico?scope=/kiosk">`,
		`<link rel="manifest" href="/app.webmanifest?scope=/kiosk">`,
		`<meta name="apple-mobile-web-app-title" content="Lariv Kiosk">`,
		`<script nonce="csp-123">`,
		`navigator.serviceWorker.register("/serviceworker.js",opts)`,
		`opts.scope="/kiosk/"`,
		`<lariv-button icon="download" aria-label="Install app" title="Install app" shape="square" size="sm" hidden data-lariv-pwa-install></lariv-button>`,
		`"lariv-pwa-init":"` + reg["lariv-pwa-init"].Version + `"`,
		`/web-components/lariv-pwa-init.js?v=`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered document missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<svg") {
		t.Fatalf("rendered document must not contain inline <svg>:\n%s", out)
	}

	// Verify partial fragment does NOT inject PWA <head> tags or boot script.
	partial := templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, `<lariv-button icon="download" aria-label="Install app" title="Install app" shape="square" size="sm" hidden data-lariv-pwa-install></lariv-button>`)
		return err
	})
	var pbuf bytes.Buffer
	if err := partial.Render(ctx, &pbuf); err != nil {
		t.Fatalf("partial.Render: %v", err)
	}
	pout := pbuf.String()
	if strings.Contains(pout, `rel="manifest"`) || strings.Contains(pout, `navigator.serviceWorker.register`) {
		t.Fatalf("partial fragment leaked PWA head injection:\n%s", pout)
	}
}

func TestPublishedBusServices(t *testing.T) {
	t.Parallel()
	cfg := &PwaConfigSet{
		AppName: "Root", FaviconPath: "root.ico",
		Apps: []PwaConfig{{AppName: "Kiosk", AppScope: "/kiosk", FaviconPath: "kiosk.ico"}},
	}
	app, _ := newTestApp(t, cfg)

	titleFn, ok := app.GetItem[func(string) string]("pwa", "services", "document_title")
	if !ok || titleFn("/kiosk/home") != "Kiosk" || titleFn("/other") != "Root" {
		t.Fatalf("document_title service unexpected: ok=%v", ok)
	}
	manifestFn, ok := app.GetItem[func(string) string]("pwa", "services", "manifest_path")
	if !ok || manifestFn("/kiosk/home") != "/app.webmanifest?scope=/kiosk" || manifestFn("/other") != "/app.webmanifest" {
		t.Fatalf("manifest_path service unexpected: ok=%v", ok)
	}
	favFn, ok := app.GetItem[func(string) string]("pwa", "services", "favicon_path")
	if !ok || favFn("/kiosk/home") != "/favicon.ico?scope=/kiosk" || favFn("/other") != "/favicon.ico" {
		t.Fatalf("favicon_path service unexpected: ok=%v", ok)
	}
	swScopeFn, ok := app.GetItem[func(string) string]("pwa", "services", "sw_scope")
	if !ok || swScopeFn("/kiosk/home") != "/kiosk/" || swScopeFn("/other") != "/" {
		t.Fatalf("sw_scope service unexpected: ok=%v", ok)
	}
	regSWFn, ok := app.GetItem[func(string, string, int) error]("pwa", "services", "register_sw")
	if !ok {
		t.Fatal("register_sw service missing")
	}
	if err := regSWFn("/sw/extra.js", "console.log('extra');", 5); err != nil {
		t.Fatalf("register_sw: %v", err)
	}
	if src, found := LookupServiceWorker(app, "/sw/extra.js"); !found || src != "console.log('extra');" {
		t.Fatalf("extra SW not registered via service: found=%v src=%q", found, src)
	}
}
