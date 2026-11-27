package lib

import (
	"strings"
	"testing"
)

func TestInjectDotLottieScript(t *testing.T) {
	htmlStr := `<body><dotlottie-wc src="/static/a.json"></dotlottie-wc></body>`
	out := InjectDotLottieScript(htmlStr)
	if !strings.Contains(out, DotLottieCDNURL) {
		t.Errorf("missing DotLottieCDNURL in %s", out)
	}
	if !strings.Contains(out, DotLottieScriptAttr) {
		t.Errorf("missing DotLottieScriptAttr in %s", out)
	}
	if !strings.HasSuffix(out, "</body>") {
		t.Errorf("expected trailing </body> in %s", out)
	}
	if strings.Index(out, "dotlottie-wc.js") >= strings.LastIndex(out, "</body>") {
		t.Errorf("script should appear before </body> in %s", out)
	}

	twice := InjectDotLottieScript(out)
	if strings.Count(twice, DotLottieCDNURL) != 1 {
		t.Errorf("expected idempotent DotLottie injection, got %d copies", strings.Count(twice, DotLottieCDNURL))
	}
}

func TestFixNavbarLogos(t *testing.T) {
	htmlStr := `<nav data-gjs-type="p_website.navbar" data-logo-src="https://example.com/logo.svg" data-logo-alt="Logo" class="gjs-navbar navbar">
<a href="/"><img alt="Logo" class="gjs-navbar-logo h-8" src="data:image/svg+xml;base64,PHN2Zy"></a>
</nav>`
	fixed := FixNavbarLogos(htmlStr)
	if !strings.Contains(fixed, `src="https://example.com/logo.svg"`) {
		t.Errorf("logo src not replaced: %s", fixed)
	}
	if strings.Contains(fixed, "data:image/svg+xml") {
		t.Errorf("placeholder svg still present: %s", fixed)
	}

	noLogo := `<nav data-logo-src="" class="gjs-navbar"><img class="gjs-navbar-logo" src="data:image/svg+xml"></nav>`
	if got := FixNavbarLogos(noLogo); !strings.Contains(got, "data:image/svg+xml") {
		t.Errorf("empty data-logo-src should keep img unchanged: %s", got)
	}

	linksHTML := `<nav data-gjs-type="p_website.navbar" data-nav-links="[{&quot;title&quot;:&quot;CNC&quot;,&quot;path&quot;:&quot;#cnc&quot;},{&quot;title&quot;:&quot;Contact&quot;,&quot;path&quot;:&quot;#contact&quot;}]" class="gjs-navbar">
<ul class="gjs-navbar-links nav-menu"><li><a href="#old">Old</a></li></ul>
</nav>`
	fixedLinks := FixNavbarLogos(linksHTML)
	if !strings.Contains(fixedLinks, `href="#cnc"`) || !strings.Contains(fixedLinks, `>CNC</a>`) || !strings.Contains(fixedLinks, `href="#contact"`) || strings.Contains(fixedLinks, "#old") {
		t.Errorf("nav links sync failed: %s", fixedLinks)
	}
}

func TestInjectThemeAssetsReplacesExistingTheme(t *testing.T) {
	doc := `<!DOCTYPE html><html><head><title>Test</title></head><body><p>Hi</p></body></html>`
	t1 := &Theme{
		Label:       "One",
		CSS:         "body { color: red; }",
		JS:          "console.log(1);",
		Stylesheets: []string{"https://example.com/one.css"},
		Scripts:     []string{"https://example.com/one.js"},
	}
	out1 := InjectThemeAssets(doc, "t1", t1)
	if !strings.Contains(out1, `data-lariv-theme="t1"`) || !strings.Contains(out1, "color: red") {
		t.Fatalf("first theme missing: %s", out1)
	}

	t2 := &Theme{
		Label: "Two",
		CSS:   "body { color: blue; }",
	}
	out2 := InjectThemeAssets(out1, "t2", t2)
	if strings.Contains(out2, "t1") || strings.Contains(out2, "color: red") || strings.Contains(out2, "one.css") || strings.Contains(out2, "console.log(1)") {
		t.Fatalf("old theme assets were not stripped: %s", out2)
	}
	if !strings.Contains(out2, `data-lariv-theme="t2"`) || !strings.Contains(out2, "color: blue") {
		t.Fatalf("new theme missing: %s", out2)
	}
}
