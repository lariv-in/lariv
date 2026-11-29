package lib

import (
	"context"
	"errors"

	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The customer plugin reads and publishes these keys on core.App. Other plugins never
// import its functions. They use the keys, route names, and html fragment names below.
//
// Consumed:
//
//	db.pg                                     *pgxpool.Pool, set by lariv.pgdb.
//	routes                                    map of route name to getter, set by lariv.http_server.
//	html_frags                                fragment registry, set by lariv.http_server.
//	migrations                                *migration.Registry, set by lariv.migration.
//	users.guards.auth                         RequireAuth. Unauthenticated requests are redirected.
//	users.current_user                        effective user ID, role, and superuser flag.
//	companies.services.company_display_label  companies.CompanyDisplayLabelFunc: look up company name by ID.
//	companies.services.get_company            companies.GetCompanyFunc: verify company existence.
//	contacts.services.get_contact             contacts.GetContactFunc: verify contact existence and read name.
//
// Published:
//
//	routes                                "GET /dashboard/customers/pick" and all routes in routes.go.
//	html_frags                            "lariv.customer.document", "lariv.customer.body".
//	migrations["customer"]                the schema migration (via the migration registry).
//	models.lariv.customer                 *pgdb.Model for customer.customers.
//	customer.services.create_customer     CreateCustomerFunc: find or create a customer for a company or contact.
//	customer.services.update_customer     UpdateCustomerFunc: point an existing customer at a company or contact.
//	customer.services.delete_customer     DeleteCustomerFunc: delete a customer by ID.
//	customer.services.get_customer        GetCustomerFunc: load a customer by ID with its party display name.
//	customer.services.search_customers    SearchCustomersFunc: search customers by party display name.
//	customer.services.require_existing    RequireExistingCustomerFunc: verify a customer ID exists.
//	customer.services.display_name        CustomerDisplayNameFunc: resolve the display name for a customer ID.
//	customer.services.detail_href         CustomerDetailHrefFunc: resolve the party detail URL for a customer.
const busNamespace = "customer"

// currentUserFunc is the unnamed type users publishes as users.current_user.
type currentUserFunc = func(context.Context) (int64, string, bool, bool)

func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

func companyDisplayLabel(app *core.App, ctx context.Context, id int64) string {
	if id <= 0 {
		return ""
	}
	fn, ok := app.GetItem[companies.CompanyDisplayLabelFunc]("companies", "services", "company_display_label")
	if !ok || fn == nil {
		return ""
	}
	label, err := fn(ctx, id)
	if err != nil {
		return ""
	}
	return label
}

func contactDisplayLabel(app *core.App, ctx context.Context, id int64) string {
	if id <= 0 {
		return ""
	}
	fn, ok := app.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact")
	if !ok || fn == nil {
		return ""
	}
	c, err := fn(ctx, id)
	if err != nil {
		return ""
	}
	return c.Name
}

func verifyCompanyExists(app *core.App, ctx context.Context, companyID int64) error {
	if companyID <= 0 {
		return nil
	}
	fn, ok := app.GetItem[companies.GetCompanyFunc]("companies", "services", "get_company")
	if !ok || fn == nil {
		return errors.New("companies.services.get_company not available")
	}
	if _, err := fn(ctx, companyID); err != nil {
		return ValidationError{Message: "company not found"}
	}
	return nil
}

func verifyContactExists(app *core.App, ctx context.Context, individualID int64) error {
	if individualID <= 0 {
		return nil
	}
	fn, ok := app.GetItem[contacts.GetContactFunc]("contacts", "services", "get_contact")
	if !ok || fn == nil {
		return errors.New("contacts.services.get_contact not available")
	}
	if _, err := fn(ctx, individualID); err != nil {
		return ValidationError{Message: "contact not found"}
	}
	return nil
}
