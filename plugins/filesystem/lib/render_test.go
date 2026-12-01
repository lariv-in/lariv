package lib

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestPagePathStripsNavAndPartialPrefixes(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"/dashboard/filesystem":                   "/dashboard/filesystem",
		"/dashboard/filesystem/":                  "/dashboard/filesystem",
		"/dashboard/filesystem/7":                 "/dashboard/filesystem/7",
		"/nav/dashboard/filesystem":               "/dashboard/filesystem",
		"/nav/dashboard/filesystem/7":             "/dashboard/filesystem/7",
		"/nav/dashboard/filesystem/7/permissions": "/dashboard/filesystem/7/permissions",
		"/partials/dashboard/filesystem":          "/dashboard/filesystem",
		"/dashboard/filesystem?page=2":            "/dashboard/filesystem",
		"/navigation":                             "/navigation",
	}
	for path, want := range cases {
		if got := pagePath(path); got != want {
			t.Errorf("pagePath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestCodeLanguage(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"style.css":      "css",
		"index.html":     "html",
		"index.HTM":      "html",
		"app.js":         "js",
		"module.MJS":     "js",
		"README.md":      "markdown",
		"notes.markdown": "markdown",
		"icon.svg":       "svg",
		"report.typ":     "typst",
		"notes.txt":      "",
		"Makefile":       "",
		"archive.tar.gz": "",
		"no-extension":   "",
		"dot.js.bak":     "",
		".hidden.css":    "css",
	}
	for name, want := range cases {
		if got := codeLanguage(name); got != want {
			t.Errorf("codeLanguage(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestPickerFragmentsHaveAllWebComponentsRegistered(t *testing.T) {
	app := newTestApp(t)
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	if _, ok := reg["lariv-fs-picker"]; !ok {
		t.Fatal("lariv-fs-picker is not registered in web_components")
	}

	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", webcomponents.Handler(reg))
	srcPath, err := webcomponents.ScriptPath(app, reg["lariv-fs-picker"])
	if err != nil {
		t.Fatalf("ScriptPath: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, srcPath, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", srcPath, rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "./lariv-runtime.js?v=") {
		t.Fatalf("lariv-fs-picker runtime import was not version-pinned: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "./lariv-icon.js?v=") {
		t.Fatalf("lariv-fs-picker icon import was not version-pinned: %s", rec.Body.String())
	}

	renderChecked := func(name string, main templ.Component) {
		t.Helper()
		var buf bytes.Buffer
		doc := webcomponents.Document(app, reg, fragments.Body(fragments.Page{Modal: true, Main: main}))
		if err := doc.Render(context.Background(), &buf); err != nil {
			t.Fatalf("%s render failed: %v", name, err)
		}
		if !strings.Contains(buf.String(), "lariv-fs-picker.js?v=") {
			t.Fatalf("%s missing lariv-fs-picker script tag: %s", name, buf.String())
		}
	}

	renderChecked("picker", fragments.PickerForm(fragments.PickerView{
		ForID:              "destination",
		Title:              "Choose a folder",
		Action:             "/dashboard/filesystem/move-select",
		UpHref:             "/dashboard/filesystem/move-select?for=destination",
		Error:              "bad query",
		Crumbs:             []fragments.Crumb{{Label: "Filesystem", Href: "/dashboard/filesystem/move-select"}, {Label: "docs"}},
		CanSelectCurrent:   true,
		CurrentID:          "1",
		CurrentDisplay:     "docs",
		SelectCurrentLabel: "Use docs",
		CanCreate:          true,
		CreateHref:         "/dashboard/filesystem/create?picker=1",
		Rows: []fragments.PickRow{{
			ID: 1, IDText: "1", Name: "docs", Href: "/dashboard/filesystem/move-select/in/1", Kind: "Directory", Size: "0 B", Owner: "Ada", Modified: "2026-01-01 00:00", IsDirectory: true,
			Display:    "docs",
			Selectable: true,
		}},
		Page:     1,
		Pages:    2,
		NextHref: "/dashboard/filesystem/move-select?page=2",
	}))
	renderChecked("picker refresh", fragments.PickerRefresh())
}

func TestMessageForAndReportError(t *testing.T) {
	if got := messageFor(nil); got != "" {
		t.Fatalf("messageFor(nil) = %q, want empty", got)
	}
	internalErr := errors.New("disk full on /var/blobs")
	if got := messageFor(internalErr); got != internalErr.Error() {
		t.Fatalf("messageFor(internalErr) = %q, want %q", got, internalErr.Error())
	}

	var logBuf bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(prevOut) })

	if got := reportError("archive upload test.zip", internalErr); got != internalErr.Error() {
		t.Fatalf("reportError(internalErr) = %q, want %q", got, internalErr.Error())
	}
	if !strings.Contains(logBuf.String(), "filesystem: archive upload test.zip: disk full on /var/blobs") {
		t.Fatalf("expected internal error to be logged, got %q", logBuf.String())
	}

	logBuf.Reset()
	valErr := validationf("name is required")
	if got := reportError("create", valErr); got != "name is required" {
		t.Fatalf("reportError(validationErr) = %q, want %q", got, "name is required")
	}
	if logBuf.Len() != 0 {
		t.Fatalf("validation errors should not be logged as internal errors, got %q", logBuf.String())
	}
}
