package lib_test

import (
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

func ExampleSeedDefaults() {
	app := &core.App{}
	_ = (grapejs.ProvideGrapeJSPhase{}).Begin(app)

	fmt.Println("blocks:", len(grapejs.Blocks(app)))
	fmt.Println("components:", len(grapejs.Components(app)))
	fmt.Println("traits:", len(grapejs.Traits(app)))
	fmt.Println("themes:", len(grapejs.Themes(app)))

	grapejs.RegisterTheme(app, "custom.brand", grapejs.Theme{
		Label: "Brand",
		CSS:   "body { color: navy; }",
	})
	t, ok := grapejs.ThemeByID(app, "custom.brand")
	fmt.Println("custom theme:", ok, t.Label)
	// Output:
	// blocks: 37
	// components: 42
	// traits: 2
	// themes: 9
	// custom theme: true Brand
}

func ExampleFinalizePublishedHTML() {
	theme := &grapejs.Theme{
		Label: "Minimal",
		CSS:   "body { margin: 0; }",
	}
	body := `<section><dotlottie-wc src="/anim.lottie"></dotlottie-wc></section>`
	doc := grapejs.FinalizePublishedHTML(body, "h1 { font-size: 2rem; }", "minimal", theme)

	fmt.Println("has doctype:", strings.HasPrefix(doc, "<!DOCTYPE html>"))
	fmt.Println("has page css:", strings.Contains(doc, "h1 { font-size: 2rem; }"))
	fmt.Println("has theme attr:", strings.Contains(doc, `data-lariv-theme="minimal"`))
	fmt.Println("has dotlottie script:", strings.Contains(doc, grapejs.DotLottieScriptAttr))
	// Output:
	// has doctype: true
	// has page css: true
	// has theme attr: true
	// has dotlottie script: true
}

func ExampleFixNavbarLogos() {
	raw := `<nav data-logo-src="/static/logo.svg" data-logo-alt="Acme" data-nav-links="[{&quot;title&quot;:&quot;Home&quot;,&quot;path&quot;:&quot;/&quot;}]">` +
		`<img class="gjs-navbar-logo" src="placeholder.svg">` +
		`<ul class="gjs-navbar-links"><li>old</li></ul>` +
		`</nav>`
	fixed := grapejs.FixNavbarLogos(raw)

	fmt.Println("logo updated:", strings.Contains(fixed, `src="/static/logo.svg"`))
	fmt.Println("alt updated:", strings.Contains(fixed, `alt="Acme"`))
	fmt.Println("link synced:", strings.Contains(fixed, `<a class="nav-link" href="/">Home</a>`))
	fmt.Println("old removed:", !strings.Contains(fixed, "<li>old</li>"))
	// Output:
	// logo updated: true
	// alt updated: true
	// link synced: true
	// old removed: true
}
