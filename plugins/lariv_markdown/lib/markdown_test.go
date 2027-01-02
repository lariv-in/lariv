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

func TestRenderSafeMathDelimiters(t *testing.T) {
	input := strings.Join([]string{
		`Inline dollar: $E = mc^2$ and $a_1 + b_2$ and $x < y$.`,
		``,
		`Inline paren: \(\frac{a}{b}\) and \(\alpha + \beta\).`,
		``,
		`$$`,
		`\int_0^\infty e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}`,
		`$$`,
		``,
		`\[\sum_{i=1}^{n} i = \frac{n(n+1)}{2}\]`,
		``,
		`\begin{align}`,
		`a &= b \\`,
		`c &= d`,
		`\end{align}`,
		``,
		`Mid-paragraph display $$x^2 + y^2 = z^2$$ done.`,
		``,
		`In table: | $x^2$ | $y^2$ |`,
	}, "\n")

	got := RenderSafe(input)
	for _, want := range []string{
		`<span class="math inline">\(E = mc^2\)</span>`,
		`<span class="math inline">\(a_1 + b_2\)</span>`,
		`<span class="math inline">\(x &lt; y\)</span>`,
		`<span class="math inline">\(\frac{a}{b}\)</span>`,
		`<span class="math inline">\(\alpha + \beta\)</span>`,
		`<span class="math display">\[` + "\n" + `\int_0^\infty e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}` + "\n" + `\]</span>`,
		`<span class="math display">\[\sum_{i=1}^{n} i = \frac{n(n+1)}{2}\]</span>`,
		`<span class="math display">\[\begin{align}` + "\n" + `a &amp;= b \\` + "\n" + `c &amp;= d` + "\n" + `\end{align}\]</span>`,
		`<span class="math display">\[x^2 + y^2 = z^2\]</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in output, got:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<em>") {
		t.Fatalf("underscores inside math should not become <em>, got:\n%s", got)
	}
}

func TestRenderSafeMathCurrencyAndCodeAndXSS(t *testing.T) {
	input := strings.Join([]string{
		`Prices: $5 and $10, range $5-$10, escaped \$5 and \$10.`,
		``,
		"Code span: `$E = mc^2$` and `\\(x^2\\)`.",
		``,
		"```latex",
		`$$\frac{1}{2}$$`,
		"```",
		``,
		`<p style="text-align: center">Centered $x^2$ formula</p>`,
		``,
		`XSS in math: $<script>alert(1)</script>$`,
		``,
		`Raw math tag: <math><mi>x</mi></math>`,
		``,
		`Placeholder collision: LARIVMATH0END and $a + b$`,
	}, "\n")

	got := RenderSafe(input)
	for _, want := range []string{
		`$5 and $10`,
		`$5-$10`,
		`<code>$E = mc^2$</code>`,
		`<code>\(x^2\)</code>`,
		`<code class="language-latex">$$\frac{1}{2}$$`,
		`<p style="text-align: center">Centered <span class="math inline">\(x^2\)</span> formula</p>`,
		`<span class="math inline">\(&lt;script&gt;alert(1)&lt;/script&gt;\)</span>`,
		`LARIVMATH0END`,
		`<span class="math inline">\(a + b\)</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in output, got:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<script") {
		t.Fatalf("expected no unescaped <script> tag, got:\n%s", got)
	}
	if strings.Contains(got, "<math") {
		t.Fatalf("expected raw <math> tag to be dropped, got:\n%s", got)
	}
}
