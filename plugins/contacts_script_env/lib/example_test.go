package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	contactsenv "github.com/lariv-in/lariv/plugins/contacts_script_env/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	companyID := int64(4)
	app.SetItem(contacts.CreateContactFunc(func(_ context.Context, input contacts.ContactWrite) (contacts.Contact, error) {
		return contacts.Contact{ID: 9, Name: input.Name, CompanyID: input.CompanyID, IsPrimary: input.IsPrimary}, nil
	}), "contacts", "services", "create_contact")
	app.SetItem(contacts.GetContactFunc(func(_ context.Context, id int64) (contacts.Contact, error) {
		return contacts.Contact{ID: id, CompanyID: &companyID, Name: "Ada", IsPrimary: true}, nil
	}), "contacts", "services", "get_contact")
	app.SetItem(contacts.SearchContactsFunc(func(_ context.Context, query string, limit int) ([]contacts.Contact, error) {
		return []contacts.Contact{{ID: 9, CompanyID: &companyID, Name: query, IsPrimary: true}}, nil
	}), "contacts", "services", "search_contacts")
	app.SetItem(contacts.DeleteContactFunc(func(_ context.Context, id int64) error {
		return nil
	}), "contacts", "services", "delete_contact")

	_ = contactsenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local id = lariv.create_contact({ name = "Ada", company_id = 4, is_primary = true })
		 local c = lariv.get_contact({ id = id })
		 local s = lariv.search_contacts({ query = "Ada", limit = 10 })
		 return c.name .. ":" .. c.company_id .. ":" .. tostring(c.is_primary) .. ":" .. #s.results`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("contact:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "delete_contact" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(9)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// contact: Ada:4:true:1 err: <nil>
	// hitl: map[deleted:true id:9] err: <nil>
}
