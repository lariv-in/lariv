package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
	tplib "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

func ExampleParsePageSize() {
	for _, raw := range []string{"", "12", "25", "50", "100", "13", "abc"} {
		fmt.Printf("%q -> %d\n", raw, tplib.ParsePageSize(raw))
	}
	// Output:
	// "" -> 12
	// "12" -> 12
	// "25" -> 25
	// "50" -> 50
	// "100" -> 100
	// "13" -> 12
	// "abc" -> 12
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migrationlib.Registry{}, "migrations")

	if err := tplib.Install(app); err != nil {
		fmt.Println("error:", err)
		return
	}
	model, err := tplib.Model(app)
	fmt.Println("model:", model.Schema+"."+model.Table, "err:", err)
	fmt.Println("mounted routes:", len(routes))
	fmt.Println("registered fragments:", len(frags))
	// Output:
	// model: transacting_party.transacting_parties err: <nil>
	// mounted routes: 9
	// registered fragments: 3
}

func ExampleGetPlugin() {
	p := tplib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("deps:", len(p.Dependencies))
	// Output:
	// name: lariv.transacting_party
	// version: v0.0.1
	// fingerprint: 7c277483-50aa-40cd-86ec-12a56c829a91
	// deps: 9
}
