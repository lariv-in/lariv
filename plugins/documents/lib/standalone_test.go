package lib

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestBundleStandaloneHTMLExternalResources(t *testing.T) {
	pngBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x00}
	woff2Bytes := []byte("wOF2fakefontbytes")
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><symbol id="check"><path d="M0 0"/></symbol></svg>`)
	faviconBytes := []byte{0x00, 0x00, 0x01, 0x00}
	var imgHits atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/css/main.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write([]byte(`
			/* ignored comment url("/does-not-exist.png") @import "/nope.css"; */
			@import "print.css" print;
			@font-face { font-family: "Test"; src: url("../fonts/test.woff2") format("woff2"); }
			body { background-image: url('/images/logo.png'); }
			.clip { clip-path: url(#myClip); }
		`))
	})
	mux.HandleFunc("/css/print.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(`@page { margin: 0; } .only-print { color: black; }`))
	})
	mux.HandleFunc("/fonts/test.woff2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(woff2Bytes)
	})
	mux.HandleFunc("/images/logo.png", func(w http.ResponseWriter, r *http.Request) {
		imgHits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	})
	mux.HandleFunc("/icons/sprite.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write(svgBytes)
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		_, _ = w.Write(faviconBytes)
	})
	mux.HandleFunc("/js/app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write([]byte(`var s = "</script>"; console.log("ok", s);`))
	})
	mux.HandleFunc("/embed/sub.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><img src="/images/logo.png"></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	input := `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <link rel="preconnect" href="` + srv.URL + `">
  <link rel="dns-prefetch" href="` + srv.URL + `">
  <link rel="preload" href="` + srv.URL + `/fonts/test.woff2" as="font" crossorigin>
  <link rel="icon" href="` + srv.URL + `/favicon.ico">
  <link rel="stylesheet" href="` + srv.URL + `/css/main.css" media="all" integrity="sha384-fake" crossorigin="anonymous">
  <script src="` + srv.URL + `/js/app.js" integrity="sha384-fake" crossorigin="anonymous"></script>
</head>
<body>
  <a href="https://example.com/docs">Keep hyperlink</a>
  <div style="background: url('` + srv.URL + `/images/logo.png') no-repeat"></div>
  <img src="` + srv.URL + `/images/logo.png" srcset="` + srv.URL + `/images/logo.png 1x, ` + srv.URL + `/images/logo.png 2x" crossorigin="anonymous">
  <svg width="20" height="20">
    <image href="` + srv.URL + `/images/logo.png"></image>
    <use href="#local"></use>
    <use xlink:href="` + srv.URL + `/icons/sprite.svg#check"></use>
  </svg>
  <iframe src="` + srv.URL + `/embed/sub.html"></iframe>
</body>
</html>`

	out, err := BundleStandaloneHTML(context.Background(), nil, nil, input)
	if err != nil {
		t.Fatalf("BundleStandaloneHTML: %v", err)
	}

	// Must not contain any remaining references to the test server.
	if strings.Contains(out, srv.URL) {
		t.Fatalf("standalone output still references server URL %s:\n%s", srv.URL, out)
	}

	wantPNG := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	wantWoff2 := "data:font/woff2;base64," + base64.StdEncoding.EncodeToString(woff2Bytes)
	wantSVG := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svgBytes) + "#check"
	wantFavicon := "data:image/x-icon;base64," + base64.StdEncoding.EncodeToString(faviconBytes)

	for _, want := range []string{
		wantPNG,
		wantWoff2,
		wantSVG,
		wantFavicon,
		"@media print",
		".only-print { color: black; }",
		`url(#myClip)`,
		`href="#local"`,
		`href="https://example.com/docs"`,
		`var s = "<\/script>";`,
		`srcdoc=`,
		wantPNG + " 1x, " + wantPNG + " 2x",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("standalone output missing %q:\n%s", want, out)
		}
	}

	// Resource hints, integrity/crossorigin, and external script/iframe src must be removed.
	for _, forbid := range []string{
		`rel="preconnect"`,
		`rel="dns-prefetch"`,
		`rel="preload"`,
		`integrity="sha384-fake"`,
		`crossorigin="anonymous"`,
		`<script src=`,
		`<iframe src=`,
	} {
		if strings.Contains(out, forbid) {
			t.Errorf("standalone output should not contain %q:\n%s", forbid, out)
		}
	}

	// Logo was referenced 5+ times (CSS, inline style, img src, srcset x2, svg image, iframe);
	// cache must ensure only 1 HTTP fetch occurred.
	if hits := imgHits.Load(); hits != 1 {
		t.Errorf("expected 1 cached fetch for logo.png, got %d", hits)
	}
}

func TestBundleStandaloneHTMLSameOriginInProcess(t *testing.T) {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")

	logo := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	var gotCookie string
	if _, err := httplib.Mount(app, "test", "logo", http.MethodGet, "/assets/logo.png", func(*core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotCookie = r.Header.Get("Cookie")
			if gotCookie != "session=abc" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(logo)
		}), nil
	}); err != nil {
		t.Fatalf("Mount logo: %v", err)
	}
	if _, err := httplib.Mount(app, "test", "style", http.MethodGet, "/assets/app.css", func(*core.App) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/css")
			_, _ = w.Write([]byte(`.brand { background: url("/assets/logo.png"); }`))
		}), nil
	}); err != nil {
		t.Fatalf("Mount style: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "https://docs.local/dashboard/documents/1/export/html?standalone=1", nil)
	req.Header.Set("Cookie", "session=abc")

	htmlIn := `<!DOCTYPE html><html><head><link rel="stylesheet" href="/assets/app.css"></head><body><img src="https://docs.local/assets/logo.png"></body></html>`
	out, err := BundleStandaloneHTML(context.Background(), app, req, htmlIn)
	if err != nil {
		t.Fatalf("BundleStandaloneHTML: %v", err)
	}
	if gotCookie != "session=abc" {
		t.Fatalf("expected Cookie forwarded in-process, got %q", gotCookie)
	}
	wantURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(logo)
	if !strings.Contains(out, wantURI) {
		t.Fatalf("missing inlined logo data URI:\n%s", out)
	}
	if strings.Contains(out, "/assets/") {
		t.Fatalf("output still contains relative /assets/ URL:\n%s", out)
	}
}

func TestBundleStandaloneHTMLBaseHrefAndDefaultTemplate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/docs/pic.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte{0x89, 0x50, 0x4e, 0x47})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	// Base href resolution.
	out, err := BundleStandaloneHTML(context.Background(), nil, nil,
		`<html><head><base href="`+srv.URL+`/docs/"></head><body><img src="pic.png"></body></html>`)
	if err != nil {
		t.Fatalf("BundleStandaloneHTML with base: %v", err)
	}
	if !strings.Contains(out, "data:image/png;base64,iVBORw==") {
		t.Fatalf("expected base-resolved image data URI, got:\n%s", out)
	}

	// Default document template already has zero external requests and bundles cleanly.
	rendered, err := RenderDocumentHTML(context.Background(), nil, Document{
		DocumentNumber: "DOC-001",
		Content:        "# Standalone Test",
	}, "")
	if err != nil {
		t.Fatalf("RenderDocumentHTML: %v", err)
	}
	bundled, err := BundleStandaloneHTML(context.Background(), nil, nil, rendered)
	if err != nil {
		t.Fatalf("BundleStandaloneHTML default template: %v", err)
	}
	if !strings.Contains(bundled, "Standalone Test") || !strings.Contains(bundled, "DOC-001") {
		t.Fatalf("bundled default template missing content:\n%s", bundled)
	}
}

func TestBundleStandaloneHTMLCircularImportAndError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/a.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(`@import "/b.css"; .a { color: red; }`))
	})
	mux.HandleFunc("/b.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(`@import "/a.css"; .b { color: blue; }`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	out, err := BundleStandaloneHTML(context.Background(), nil, nil,
		`<html><head><link rel="stylesheet" href="`+srv.URL+`/a.css"></head></html>`)
	if err != nil {
		t.Fatalf("circular @import should terminate cleanly, got error: %v", err)
	}
	if !strings.Contains(out, ".a { color: red; }") || !strings.Contains(out, ".b { color: blue; }") {
		t.Fatalf("expected both stylesheets inlined:\n%s", out)
	}

	// Missing asset should fail loudly rather than leaving an external request behind.
	_, err = BundleStandaloneHTML(context.Background(), nil, nil,
		`<html><body><img src="`+srv.URL+`/missing.png"></body></html>`)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected HTTP 404 error for missing image, got: %v", err)
	}
}

func TestDetailViewIncludesStandaloneExportButton(t *testing.T) {
	app := newTestApp(t)
	view := buildDetailView(app, nil, context.Background(), usersLib.Actor{UserID: 1, Superuser: true}, Document{ID: 5, DocumentNumber: "DOC-005"}, nil, nil, nil, "5", "DOC-005", "", "", "", "", "", "")
	if view.ExportStandaloneHTMLHref != "/dashboard/documents/5/export/html?standalone=1" {
		t.Fatalf("ExportStandaloneHTMLHref = %q, want /dashboard/documents/5/export/html?standalone=1", view.ExportStandaloneHTMLHref)
	}
	if view.ExportHTMLFilename != "DOC-005.html" {
		t.Fatalf("ExportHTMLFilename = %q, want DOC-005.html", view.ExportHTMLFilename)
	}
}

func TestBundleStandaloneHTMLStyleAndScriptEscaping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(`.x::before { content: "</STYLE>"; }`))
	}))
	defer srv.Close()

	out, err := BundleStandaloneHTML(context.Background(), nil, nil,
		`<html><head><link rel="stylesheet" href="`+srv.URL+`/s.css"></head></html>`)
	if err != nil {
		t.Fatalf("BundleStandaloneHTML: %v", err)
	}
	if strings.Contains(out, `content: "</STYLE>"`) {
		t.Fatalf("raw closing style tag should be escaped:\n%s", out)
	}
	if !strings.Contains(out, `\3c/style`) {
		t.Fatalf("expected escaped closing style tag:\n%s", out)
	}
}

func TestBundleStandaloneHTMLMediaAndObjectTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("mp3"))
		case "/p.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("jpg"))
		case "/d.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF"))
		case "/e.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte("<svg/>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	out, err := BundleStandaloneHTML(context.Background(), nil, nil, `
<html><body background="`+srv.URL+`/p.jpg">
  <audio src="`+srv.URL+`/a.mp3"></audio>
  <video poster="`+srv.URL+`/p.jpg"><source src="`+srv.URL+`/a.mp3"></video>
  <object data="`+srv.URL+`/d.pdf"></object>
  <embed src="`+srv.URL+`/e.svg">
  <input type="image" src="`+srv.URL+`/p.jpg">
</body></html>`)
	if err != nil {
		t.Fatalf("BundleStandaloneHTML: %v", err)
	}
	if strings.Contains(out, srv.URL) {
		t.Fatalf("output still references server URL:\n%s", out)
	}
	for _, want := range []string{
		"data:audio/mpeg;base64,",
		"data:image/jpeg;base64,",
		"data:application/pdf;base64,",
		"data:image/svg+xml;base64,",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
