package lib

import (
	"strings"
	"testing"
)

func TestRewriteLinks(t *testing.T) {
	in := `<p><a href="./install.md">Install</a> <a href="other.md#top">Other</a> <a href="../README.md">Home</a> <a href="https://example.com/a.md">Ext</a> <a href="#local">Anchor</a></p>`
	got := RewriteLinks(in, "guide/sub.md")
	for _, want := range []string{
		`href="install.html"`,
		`href="other.html#top"`,
		`href="../index.html"`,
		`href="https://example.com/a.md"`,
		`href="#local"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("RewriteLinks missing %q in %s", want, got)
		}
	}
}

func TestExtractPlainText(t *testing.T) {
	got := ExtractPlainText(`<h1>Hello</h1><p>World <script>evil()</script><strong>friends</strong></p>`)
	if got != "Hello World friends" {
		t.Fatalf("got %q, want %q", got, "Hello World friends")
	}
}
