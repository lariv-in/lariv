package lib

import (
	"bytes"
	"context"
	"html/template"
	"net/url"
	"strings"
	"testing"
	"time"

	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestStubAndRequestTemplateFuncsHaveMatchingKeys(t *testing.T) {
	stubs := templateStubFuncs(nil)
	req := requestTemplateFuncs(context.Background(), nil, nil, "/blog/post-1", url.Values{}, nil)
	for k := range stubs {
		if _, ok := req[k]; !ok {
			t.Errorf("requestTemplateFuncs missing stub key %q", k)
		}
	}
	for k := range req {
		if _, ok := stubs[k]; !ok {
			t.Errorf("templateStubFuncs missing request key %q", k)
		}
	}
}

func TestTemplateFuncsExecution(t *testing.T) {
	app, fs := newTestApp(t)
	logo := fs.putFile("/assets/logo.png", "PNG")
	app.SetItem("Acme Site", "app", "document_title")
	app.SetItem("/site.webmanifest", "app", "manifest_path")
	app.SetItem("/favicon.ico", "app", "favicon_path")

	tmplSrc := `{{ path }}|{{ slug }}|{{ param "tab" }}|{{ first .Items }}|{{ title }}|{{ pwa_head }}|{{ media_url "/assets/logo.png" }}|{{ format_date .Now }}|{{ format_datetime .Now }}|{{ markdown "**hi**" }}|{{ csrf_token }}`
	base, err := template.New("page").Funcs(templateStubFuncs(nil)).Parse(tmplSrc)
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}
	cloned, err := base.Clone()
	if err != nil {
		t.Fatalf("clone template: %v", err)
	}

	q := url.Values{"tab": []string{"pricing"}}
	ctx := context.WithValue(context.Background(), usersLib.CtxTZ, "UTC")
	funcs := requestTemplateFuncs(ctx, app, nil, "/docs/guide/", q, nil)
	cloned = cloned.Funcs(funcs)

	var buf bytes.Buffer
	data := map[string]any{
		"Items": []string{"alpha", "beta"},
		"Now":   time.Date(2026, 3, 15, 9, 30, 5, 0, time.UTC),
	}
	if err := cloned.Execute(&buf, data); err != nil {
		t.Fatalf("execute template: %v", err)
	}
	out := buf.String()

	for _, want := range []string{
		"/docs/guide/",
		"|guide|",
		"|pricing|",
		"|alpha|",
		"|Acme Site|",
		`<link rel="manifest" href="/site.webmanifest">`,
		`<link rel="icon" href="/favicon.ico">`,
		`/media/` + itoa64(logo.ID),
		"|2026-03-15|",
		"|2026-03-15 09:30:05|",
		"<strong>hi</strong>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered output %q missing %q", out, want)
		}
	}
}

func TestTemplateFuncsUsesPWAServicesWhenPresent(t *testing.T) {
	app, _ := newTestApp(t)
	app.SetItem(func(reqPath string) string {
		if strings.HasPrefix(reqPath, "/kiosk") {
			return "Kiosk App"
		}
		return "Root App"
	}, "pwa", "services", "document_title")
	app.SetItem(func(reqPath string) string {
		if strings.HasPrefix(reqPath, "/kiosk") {
			return "/app.webmanifest?scope=/kiosk"
		}
		return "/app.webmanifest"
	}, "pwa", "services", "manifest_path")
	app.SetItem(func(reqPath string) string {
		if strings.HasPrefix(reqPath, "/kiosk") {
			return "/favicon.ico?scope=/kiosk"
		}
		return "/favicon.ico"
	}, "pwa", "services", "favicon_path")
	app.SetItem(func(reqPath string) string {
		return `<meta name="apple-mobile-web-app-title" content="Kiosk">`
	}, "pwa", "services", "apple_head")
	app.SetItem(func(reqPath string) string {
		return `<link rel="manifest" href="/app.webmanifest?scope=/kiosk"><meta name="apple-mobile-web-app-title" content="Kiosk">`
	}, "pwa", "services", "pwa_head")

	tmplSrc := `{{ title }}|{{ app_manifest_path }}|{{ favicon_path }}|{{ apple_pwa_head }}|{{ pwa_head }}`
	base, err := template.New("page").Funcs(templateStubFuncs(nil)).Parse(tmplSrc)
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}
	cloned, err := base.Clone()
	if err != nil {
		t.Fatalf("clone template: %v", err)
	}
	cloned = cloned.Funcs(requestTemplateFuncs(context.Background(), app, nil, "/kiosk/orders", url.Values{}, nil))

	var buf bytes.Buffer
	if err := cloned.Execute(&buf, map[string]any{}); err != nil {
		t.Fatalf("execute template: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"Kiosk App|/app.webmanifest?scope=/kiosk|/favicon.ico?scope=/kiosk|",
		`<meta name="apple-mobile-web-app-title" content="Kiosk">`,
		`<link rel="manifest" href="/app.webmanifest?scope=/kiosk">`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered output %q missing %q", out, want)
		}
	}
}

func TestRewriteLegacyIncludes(t *testing.T) {
	src := "{% include \"website/header.html\" %}\n<p>Body</p>\n{% include 'website/footer.html' %}"
	got := rewriteLegacyIncludes(src)
	if !strings.Contains(got, `{{ template "website/header.html" . }}`) {
		t.Fatalf("expected rewritten header include in %q", got)
	}
	if !strings.Contains(got, `{{ template "website/footer.html" . }}`) {
		t.Fatalf("expected rewritten footer include in %q", got)
	}
}

func itoa64(n int64) string {
	return formatInt(n)
}

func formatInt(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
