package lib

import (
	"strings"
	"testing"
)

func TestParseIncludeLine(t *testing.T) {
	cases := []struct {
		line     string
		wantPath string
		wantOK   bool
	}{
		{`{{ template "website/header.html" . }}`, "website/header.html", true},
		{`{{template "website/footer.html"}}`, "website/footer.html", true},
		{`{{- template "partials/nav.html" . -}}`, "partials/nav.html", true},
		{`{% include "website/header.html" %}`, "website/header.html", true},
		{`{% include 'website/footer.html' %}`, "website/footer.html", true},
		{`<h1>Hello</h1>`, "", false},
	}
	for _, tc := range cases {
		got, ok := ParseIncludeLine(tc.line)
		if ok != tc.wantOK || got != tc.wantPath {
			t.Errorf("ParseIncludeLine(%q) = (%q, %v), want (%q, %v)", tc.line, got, ok, tc.wantPath, tc.wantOK)
		}
	}
}

func TestExtractAndComposePageTemplateRoundTrip(t *testing.T) {
	composed := ComposePageTemplate("website/header.html", "<h1>Body</h1>", "website/footer.html")
	if !strings.Contains(composed, `{{ template "website/header.html" . }}`) {
		t.Fatalf("expected Go template header directive in %q", composed)
	}
	extracted := ExtractPageContent(composed)
	if extracted.LeadingInclude != "website/header.html" {
		t.Fatalf("leading include = %q, want website/header.html", extracted.LeadingInclude)
	}
	if extracted.TrailingInclude != "website/footer.html" {
		t.Fatalf("trailing include = %q, want website/footer.html", extracted.TrailingInclude)
	}
	if strings.TrimSpace(extracted.Content) != "<h1>Body</h1>" {
		t.Fatalf("content = %q, want <h1>Body</h1>", extracted.Content)
	}
}

func TestExtractPageContentLegacyIncludes(t *testing.T) {
	src := "{% include \"website/header.html\" %}\n\n<h1>Hello</h1>\n\n{% include \"website/footer.html\" %}\n"
	extracted := ExtractPageContent(src)
	if extracted.LeadingInclude != "website/header.html" || extracted.TrailingInclude != "website/footer.html" {
		t.Fatalf("unexpected includes: %+v", extracted)
	}
	if strings.TrimSpace(extracted.Content) != "<h1>Hello</h1>" {
		t.Fatalf("unexpected middle content: %q", extracted.Content)
	}
}

func TestBuilderHeaderAndFooterFragments(t *testing.T) {
	hdr := "<!DOCTYPE html><html><head><style>x{}</style></head><body><nav>N</nav></body></html>"
	frag := BuilderHeaderFragment(hdr)
	if !strings.Contains(frag.HeadHTML, "<style>x{}</style>") || !strings.Contains(frag.BodyHTML, "<nav>N</nav>") {
		t.Fatalf("unexpected header fragment: %+v", frag)
	}
	ftr := "<footer>Foot</footer>\n</body>\n</html>\n"
	if got := BuilderFooterFragment(ftr); got != "<footer>Foot</footer>" {
		t.Fatalf("BuilderFooterFragment = %q", got)
	}
}

func TestSplitContentStylesAndMergeCSS(t *testing.T) {
	src := `<style data-lariv-theme="p_website.default">body{margin:0}</style>
<style>
#machines .photo { max-height: 9rem; }
</style>
<section id="machines"><h2>Machines</h2></section>`
	htmlOnly, authorCSS := SplitContentStyles(src)
	if strings.Contains(htmlOnly, "<style") {
		t.Fatalf("expected <style> stripped from htmlOnly: %s", htmlOnly)
	}
	if strings.Contains(authorCSS, "margin:0") {
		t.Fatalf("expected data-lariv-theme style excluded from authorCSS: %s", authorCSS)
	}
	if !strings.Contains(authorCSS, "#machines .photo") {
		t.Fatalf("expected author CSS preserved: %s", authorCSS)
	}

	once := MergeContentCSS(htmlOnly, "h1 { color: red; }")
	twice := MergeContentCSS(once, "h1 { color: blue; }")
	if strings.Count(twice, "<style") != 1 || !strings.Contains(twice, "color: blue") || strings.Contains(twice, "color: red") {
		t.Fatalf("MergeContentCSS should replace style without stacking: %s", twice)
	}
}

func TestIsEditableHTMLName(t *testing.T) {
	for _, name := range []string{"index.html", "ABOUT.HTM", "home.tmpl"} {
		if !IsEditableHTMLName(name) {
			t.Errorf("expected %q to be editable", name)
		}
	}
	for _, name := range []string{"logo.png", "styles.css", "book.pdf"} {
		if IsEditableHTMLName(name) {
			t.Errorf("expected %q not to be editable", name)
		}
	}
}
