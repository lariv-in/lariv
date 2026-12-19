package lib_test

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	idcards "github.com/lariv-in/lariv/plugins/hr_id_cards/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleGetPlugin() {
	p := idcards.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("provide:", p.Provide[0].Name)
	fmt.Println("register:", p.Register[0].Name)
	// Output:
	// name: lariv.hr_id_cards
	// version: v0.0.1
	// fingerprint: 4c9b2e8e-6f4a-4e2c-9a1e-8c7b6d5e4f3a
	// dependencies: 11
	// provide: lariv.hr_id_cards.provide
	// register: lariv.hr_id_cards.register
}

func ExampleSeedBus() {
	app := &core.App{}
	idcards.SetDefaultCardTemplate(app, "Hello {{ typst .Name }}")
	idcards.AddDefaultCardAsset(app, "logo.png", []byte("png"))

	fmt.Println("template:", idcards.DefaultCardTemplate(app))
	assets := idcards.DefaultCardAssets(app)
	fmt.Println("asset len:", len(assets["logo.png"]))
	// Output:
	// template: Hello {{ typst .Name }}
	// asset len: 3
}

func ExampleIDCardContext() {
	email := "asha@example.com"
	joined := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	emp := hr.Employee{
		ID:            3,
		UserID:        8,
		EmployeeCode:  "202600008",
		User:          userslib.User{ID: 8, Name: "Asha <Rao>", Phone: pgdb.PhoneNumber("9000000000"), Email: &email},
		DateOfJoining: &joined,
	}

	data := idcards.IDCardContext(emp, "Vikram", "Engineer", "")
	src, _, err := idcards.RenderIDCard(context.Background(), nil, "", data)
	fmt.Println("err:", err)
	fmt.Println("has escaped name:", strings.Contains(src, `Asha \<Rao\>`))
	fmt.Println("has joined date:", strings.Contains(src, `row("Joined", "15/01/2026")`))
	fmt.Println("has photo placeholder:", strings.Contains(src, "PHOTO"))
	// Output:
	// err: <nil>
	// has escaped name: true
	// has joined date: true
	// has photo placeholder: true
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&migration.Registry{}, "migrations")
	components := map[string]webcomponents.Component{}
	app.SetItem(&components, "web_components")
	hr.SeedExtensions(app)

	err := idcards.Install(app)
	pubPath, _ := httplib.Path(app, "hr_id_cards", "public_key")
	singlePath, _ := httplib.Path(app, "hr_id_cards", "single_modal", "7")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(routes))
	fmt.Println("components:", len(components))
	fmt.Println("public key:", pubPath)
	fmt.Println("single modal:", singlePath)
	// Output:
	// err: <nil>
	// routes: 17
	// components: 2
	// public key: /hr/id-cards/public-key
	// single modal: /dashboard/hr/employees/7/id-card
}
