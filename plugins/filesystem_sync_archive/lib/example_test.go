package lib_test

import (
	"fmt"
	"sort"

	"github.com/lariv-in/lariv/core"
	archivelib "github.com/lariv-in/lariv/plugins/filesystem_sync_archive/lib"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_archive/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleRegisterComponents() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	_ = archivelib.ProvidePhase{}.Begin(app)
	reg, _ := webcomponents.FromApp(app)
	_, hasProgress := reg["lariv-zip-progress"]
	fmt.Println("lariv-zip-progress registered:", hasProgress)

	_ = archivelib.ProvidePhase{}.End(app)

	// Output:
	// lariv-zip-progress registered: true
}

func ExampleInstall() {
	app := &core.App{}
	_ = httplib.ProvideRoutesPhase{}.Begin(app)
	_ = httplib.ProvideHTMLFragsPhase{}.Begin(app)
	app.SetItem(&map[string]any{}, "filesystem", "sidebar_items")

	_ = archivelib.Install(app)

	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := httplib.FromApp(app)
	sidebar, _ := app.GetItem[*map[string]any]("filesystem", "sidebar_items")

	fragNames := []string{fragments.FragDocument, fragments.FragNav, fragments.FragBody}
	sort.Strings(fragNames)
	fmt.Printf("routes=%d frags=%d sidebar=%d\n", len(*routes), len(frags), len(*sidebar))
	for _, name := range fragNames {
		fmt.Println("frag:", name)
	}

	// Output:
	// routes=11 frags=3 sidebar=1
	// frag: lariv.filesystem_sync_archive.body
	// frag: lariv.filesystem_sync_archive.document
	// frag: lariv.filesystem_sync_archive.nav
}
