package lib

import "testing"

func TestCodeLanguage(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"style.css":      "css",
		"index.html":     "html",
		"index.HTM":      "html",
		"app.js":         "js",
		"module.MJS":     "js",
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
