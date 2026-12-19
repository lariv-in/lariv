package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	contactslib "github.com/lariv-in/lariv/plugins/contacts/lib"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func ExamplePhoneLinks() {
	tel, wa := contactslib.PhoneLinks("9876543210")
	fmt.Println("tel:", tel)
	fmt.Println("whatsapp:", wa)

	emptyTel, emptyWA := contactslib.PhoneLinks("   ")
	fmt.Printf("blank: (%q, %q)\n", emptyTel, emptyWA)

	badTel, badWA := contactslib.PhoneLinks("not-a-phone")
	fmt.Printf("invalid: (%q, %q)\n", badTel, badWA)
	// Output:
	// tel: tel:+919876543210
	// whatsapp: https://wa.me/919876543210
	// blank: ("", "")
	// invalid: ("", "")
}

func ExampleMailtoHref() {
	fmt.Println(contactslib.MailtoHref("  ada@example.com  "))
	fmt.Printf("blank: %q\n", contactslib.MailtoHref(""))
	fmt.Printf("invalid: %q\n", contactslib.MailtoHref("not-an-email"))
	// Output:
	// mailto:ada@example.com
	// blank: ""
	// invalid: ""
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")

	if err := contactslib.Install(app); err != nil {
		fmt.Println("error:", err)
		return
	}
	model, err := contactslib.Model(app)
	if err != nil {
		fmt.Println("model error:", err)
		return
	}
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.contacts")
	fmt.Printf("model: %s.%s (search: %s)\n", model.Schema, model.Table, model.DefaultSearchField)
	fmt.Printf("tile: %s (%s) -> %s\n", tile.VerboseName, tile.Icon, tile.Route)
	fmt.Printf("routes: %d, fragments: %d\n", len(routes), len(frags))
	// Output:
	// model: contacts.contacts (search: name)
	// tile: Contacts (address-book) -> GET /dashboard/contacts
	// routes: 25, fragments: 3
}
