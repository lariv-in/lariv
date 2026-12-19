package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	websitelib "github.com/lariv-in/lariv/plugins/website/lib"
)

func ExampleNormalizeRoutePath() {
	fmt.Println("root:", websitelib.NormalizeRoutePath("///"))
	fmt.Println("about:", websitelib.NormalizeRoutePath("docs/getting-started/"))
	fmt.Println("ltree:", websitelib.PathToLtree("/docs/getting-started"))
	fmt.Println("valid static:", websitelib.ValidLtreePath("/docs/getting-started"))
	fmt.Println("valid wildcard:", websitelib.ValidLtreePath("/blog/*"))
	fmt.Println("match wildcard:", websitelib.MatchWildcard("/blog/*{slug}", "/blog/2026/launch"))

	// Output:
	// root: /
	// about: /docs/getting-started
	// ltree: docs.getting_started
	// valid static: true
	// valid wildcard: false
	// match wildcard: true
}

func ExampleWebsiteConfig_ResolvedAssetsDir() {
	cfg := websitelib.WebsiteConfig{NewPageRootDir: "/site/pages/"}
	fmt.Println("default assets:", cfg.ResolvedAssetsDir())
	fmt.Println("page segs:", cfg.NewPageRootSegments())
	fmt.Println("asset segs:", cfg.AssetsDirSegments())

	cfg.AssetsDir = "public/uploads"
	fmt.Println("explicit assets:", cfg.ResolvedAssetsDir())

	// Output:
	// default assets: site/pages/assets
	// page segs: [site pages]
	// asset segs: [site pages assets]
	// explicit assets: public/uploads
}

func ExampleRouteCache_Match() {
	cache := websitelib.NewRouteCache(&core.App{})
	cache.SeedTestRoutes(
		&websitelib.CachedRoute{Route: websitelib.DBRoute{ID: 1, Path: "/", IsActive: true}},
		&websitelib.CachedRoute{Route: websitelib.DBRoute{ID: 2, Path: "/blog/hello-world", IsActive: true}},
		&websitelib.CachedRoute{Route: websitelib.DBRoute{ID: 3, Path: "/blog/*", IsActive: true}},
	)

	ctx := context.Background()
	exact, ok1 := cache.Match(ctx, "/blog/hello-world/")
	wild, ok2 := cache.Match(ctx, "/blog/other-post")
	_, ok3 := cache.Match(ctx, "/contact")

	fmt.Println("exact:", ok1, exact.Route.ID, exact.Route.Path)
	fmt.Println("wild:", ok2, wild.Route.ID, wild.Route.Path)
	fmt.Println("miss:", ok3)

	// Output:
	// exact: true 2 /blog/hello-world
	// wild: true 3 /blog/*
	// miss: false
}

func ExampleExtractPageContent() {
	src := "{% include \"partials/header.html\" %}\n<main><h1>Hello</h1></main>\n{{ template \"partials/footer.html\" . }}"
	extracted := websitelib.ExtractPageContent(src)
	fmt.Println("leading:", extracted.LeadingInclude)
	fmt.Println("trailing:", extracted.TrailingInclude)
	fmt.Println("content:", extracted.Content)

	recomposed := websitelib.ComposePageTemplate(extracted.LeadingInclude, "<main><h1>Updated</h1></main>", extracted.TrailingInclude)
	fmt.Println("recomposed:")
	fmt.Println(recomposed)

	// Output:
	// leading: partials/header.html
	// trailing: partials/footer.html
	// content: <main><h1>Hello</h1></main>
	// recomposed:
	// {{ template "partials/header.html" . }}
	//
	// <main><h1>Updated</h1></main>
	//
	// {{ template "partials/footer.html" . }}
}

func ExampleSplitContentStyles() {
	src := "<style data-lariv-theme=\"base\">.theme{}</style>\n<style>.hero{color:red}</style>\n<section class=\"hero\">Hi</section>"
	htmlPart, cssPart := websitelib.SplitContentStyles(src)
	fmt.Println("html:", htmlPart)
	fmt.Println("css:", cssPart)
	fmt.Println("merged:")
	fmt.Println(websitelib.MergeContentCSS(htmlPart, cssPart))

	// Output:
	// html: <section class="hero">Hi</section>
	// css: .hero{color:red}
	// merged:
	// <style>
	// .hero{color:red}
	// </style>
	// <section class="hero">Hi</section>
}

func ExampleBuilderHeaderFragment() {
	header := `<!DOCTYPE html><html><head><link rel="stylesheet" href="/site.css"></head><body><nav>Home</nav></body></html>`
	footer := `<footer>Copyright</footer></body></html>`

	frag := websitelib.BuilderHeaderFragment(header)
	fmt.Println("head:", frag.HeadHTML)
	fmt.Println("body:", frag.BodyHTML)
	fmt.Println("footer:", websitelib.BuilderFooterFragment(footer))

	// Output:
	// head: <link rel="stylesheet" href="/site.css">
	// body: <nav>Home</nav>
	// footer: <footer>Copyright</footer>
}
