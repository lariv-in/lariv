package lib

import (
	"strings"
	"testing"
)

func TestRenderSafe(t *testing.T) {
	if got := RenderSafe(""); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}

	input := "# Heading\n\n**bold** ~~strike~~ 2^10^\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1))"
	got := RenderSafe(input)
	if !strings.Contains(got, `<h1 id="heading">Heading</h1>`) {
		t.Fatalf("expected heading with auto id, got %q", got)
	}
	if !strings.Contains(got, "<strong>bold</strong>") || !strings.Contains(got, "<del>strike</del>") || !strings.Contains(got, "<sup>10</sup>") {
		t.Fatalf("expected markdown formatting, got %q", got)
	}
	if strings.Contains(got, "<script") || (strings.Contains(got, "alert(1)") && strings.Contains(got, "javascript:")) {
		t.Fatalf("expected XSS payloads to be stripped, got %q", got)
	}
}

func TestRenderSafeFootnotes(t *testing.T) {
	input := `Here is a sentence with a footnote[^1] and another[^note].

[^1]: First footnote content.
[^note]: Named footnote with formatting and a [link](https://example.com).`
	got := RenderSafe(input)
	t.Logf("FOOTNOTES HTML:\n%s", got)
	if !strings.Contains(got, `<sup class="footnote-ref"`) {
		t.Fatalf("expected footnote-ref, got %q", got)
	}
}
