package lib

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func TestBuildFullBook(t *testing.T) {
	fsys := fstest.MapFS{
		"book.toml": &fstest.MapFile{
			Data: []byte("[book]\ntitle = \"Guide\"\ndescription = \"Lariv Docs\"\n[output.html]\nadditional-css = [\"extra.css\"]\n"),
		},
		"extra.css": &fstest.MapFile{
			Data: []byte("body { color: navy; }\n"),
		},
		"src/SUMMARY.md": &fstest.MapFile{
			Data: []byte("# Summary\n\n- [Intro](intro.md)\n  - [Install](guide/install.md)\n- [Draft]()\n"),
		},
		"src/intro.md": &fstest.MapFile{
			Data: []byte("# Intro\n\nHello from pure Go mdBook. See [Install](guide/install.md).\n\n<script>alert(1)</script>\n"),
		},
		"src/guide/install.md": &fstest.MapFile{
			Data: []byte("# Install\n\nBack to [Intro](../intro.md#intro).\n"),
		},
		"src/images/logo.txt": &fstest.MapFile{
			Data: []byte("asset-bytes"),
		},
	}

	res, err := Build(fsys, Options{SiteURL: "/book/"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	byPath := make(map[string]string, len(res.Files))
	for _, f := range res.Files {
		byPath[f.Path] = string(f.Data)
	}
	for _, required := range []string{
		"index.html",
		"intro.html",
		"guide/install.html",
		"404.html",
		"css/book.css",
		"js/book.js",
		"extra.css",
		"images/logo.txt",
		"searchindex.json",
	} {
		if _, ok := byPath[required]; !ok {
			t.Errorf("missing output file %q", required)
		}
	}

	intro := byPath["intro.html"]
	if !strings.Contains(intro, "Hello from pure Go mdBook.") {
		t.Errorf("intro.html missing chapter body")
	}
	if !strings.Contains(intro, `href="guide/install.html"`) {
		t.Errorf("intro.html did not rewrite relative md link")
	}
	if strings.Contains(intro, "<script>alert(1)</script>") {
		t.Errorf("intro.html did not sanitize script tag")
	}
	if !strings.Contains(intro, `href="extra.css"`) {
		t.Errorf("intro.html missing additional-css link")
	}
	if !strings.Contains(intro, `data-site-url="/book/"`) {
		t.Errorf("intro.html missing site-url")
	}

	install := byPath["guide/install.html"]
	if !strings.Contains(install, `href="../css/book.css"`) {
		t.Errorf("nested page missing relative css prefix")
	}
	if !strings.Contains(install, `href="../intro.html#intro"`) {
		t.Errorf("nested page did not rewrite parent md link")
	}

	var docs []searchDoc
	if err := json.Unmarshal([]byte(byPath["searchindex.json"]), &docs); err != nil {
		t.Fatalf("unmarshal searchindex.json: %v", err)
	}
	if len(docs) != 2 {
		t.Fatalf("got %d search docs, want 2", len(docs))
	}
	if byPath["images/logo.txt"] != "asset-bytes" {
		t.Errorf("static asset mismatch: %q", byPath["images/logo.txt"])
	}
}

func TestBuildMissingSummary(t *testing.T) {
	fsys := fstest.MapFS{
		"book.toml": &fstest.MapFile{Data: []byte("[book]\ntitle = \"Empty\"\nsrc = \"docs\"\n")},
	}
	_, err := Build(fsys, Options{})
	var missing *MissingSummaryError
	if !errors.As(err, &missing) {
		t.Fatalf("got err %v, want *MissingSummaryError", err)
	}
	if missing.Relative != "docs/SUMMARY.md" {
		t.Fatalf("got relative %q, want docs/SUMMARY.md", missing.Relative)
	}
}

func TestParseConfigRejectsTraversal(t *testing.T) {
	if _, err := ParseConfig([]byte("[book]\nsrc = \"../evil\"\n")); err == nil {
		t.Fatal("expected error for book.src traversal")
	}
	if _, err := ParseConfig([]byte("[build]\nbuild-dir = \"/tmp/out\"\n")); err == nil {
		t.Fatal("expected error for absolute build-dir")
	}
}
