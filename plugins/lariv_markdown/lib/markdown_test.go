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
	if strings.Contains(got, "<script") || strings.Contains(got, "alert(1)") || strings.Contains(got, "javascript:") {
		t.Fatalf("expected XSS payloads to be stripped, got %q", got)
	}
}

func TestRenderSafeHTMLAndTextAlign(t *testing.T) {
	input := `<p style="text-align: center">Centered **bold** text</p>

<h2 style="text-align: right">Right Heading</h2>

<div class="callout" onclick="alert(1)" style="background: url(javascript:alert(1)); text-align: justify">Safe <strong>HTML</strong></div>

<a href="javascript:alert(1)">bad</a> <a href="https://example.com">good</a>`

	got := RenderSafe(input)
	for _, want := range []string{
		`<p style="text-align: center">Centered <strong>bold</strong> text</p>`,
		`<h2 style="text-align: right">Right Heading</h2>`,
		`<div class="callout" style="text-align: justify">Safe <strong>HTML</strong></div>`,
		`<a href="https://example.com">good</a>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in output, got:\n%s", want, got)
		}
	}
	for _, forbid := range []string{"onclick", "javascript:", "alert(1)", "background:"} {
		if strings.Contains(got, forbid) {
			t.Fatalf("expected %q to be stripped, got:\n%s", forbid, got)
		}
	}
}

func TestRenderSafeSoftVsHardLineBreaks(t *testing.T) {
	soft := RenderSafe("line one\nline two")
	if strings.Contains(soft, "<br") {
		t.Fatalf("expected soft-wrapped lines not to produce <br>, got:\n%s", soft)
	}
	hard := RenderSafe("line one\\\nline two")
	if !strings.Contains(hard, "<br") {
		t.Fatalf("expected backslash line break to produce <br>, got:\n%s", hard)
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
